package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"
)

func ensureDir(dir string) error {
	if dir == "" {
		return fmt.Errorf("no data directory set")
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	return nil
}

// Kind is the kind of Discord object avis manages.
type Kind string

// The kinds of managed objects.
const (
	KindRole    Kind = "role"
	KindChannel Kind = "channel"
	KindMessage Kind = "message"
)

// Source says where the definition of a managed object comes from.
type Source string

// The sources of a managed object.
const (
	SourceCommand Source = "command"
	SourceGit     Source = "git"
)

// Managed is a Discord object avis manages, identified by its ID.
type Managed struct {
	GuildID   uint64
	Kind      Kind
	ID        uint64
	Name      string
	Source    Source
	CreatedAt time.Time
}

// SetManaged records (or updates the name and source of) a managed object.
func (s *Store) SetManaged(ctx context.Context, m Managed) error {
	if m.Source == "" {
		m.Source = SourceCommand
	}
	const q = `INSERT INTO managed_objects (guild_id, kind, discord_id, name, source, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(guild_id, kind, discord_id) DO UPDATE SET name = excluded.name, source = excluded.source`
	_, err := s.db.ExecContext(ctx, q, m.GuildID, m.Kind, m.ID, m.Name, m.Source, s.now().Unix())
	return err
}

// GetManaged returns one managed object, or ErrNotFound.
func (s *Store) GetManaged(ctx context.Context, guildID uint64, kind Kind, id uint64) (Managed, error) {
	const q = `SELECT name, source, created_at FROM managed_objects WHERE guild_id = ? AND kind = ? AND discord_id = ?`
	m := Managed{GuildID: guildID, Kind: kind, ID: id}
	var ts int64
	err := s.db.QueryRowContext(ctx, q, guildID, kind, id).Scan(&m.Name, &m.Source, &ts)
	if err == sql.ErrNoRows {
		return Managed{}, ErrNotFound
	}
	if err != nil {
		return Managed{}, err
	}
	m.CreatedAt = time.Unix(ts, 0).UTC()
	return m, nil
}

// ListManaged lists the managed objects of one kind in a guild, by ID.
func (s *Store) ListManaged(ctx context.Context, guildID uint64, kind Kind) ([]Managed, error) {
	const q = `SELECT discord_id, name, source, created_at FROM managed_objects
WHERE guild_id = ? AND kind = ? ORDER BY discord_id`
	rows, err := s.db.QueryContext(ctx, q, guildID, kind)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Managed
	for rows.Next() {
		m := Managed{GuildID: guildID, Kind: kind}
		var ts int64
		if err := rows.Scan(&m.ID, &m.Name, &m.Source, &ts); err != nil {
			return nil, err
		}
		m.CreatedAt = time.Unix(ts, 0).UTC()
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteManaged forgets a managed object. Deleting an unknown one is not an error.
func (s *Store) DeleteManaged(ctx context.Context, guildID uint64, kind Kind, id uint64) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM managed_objects WHERE guild_id = ? AND kind = ? AND discord_id = ?`, guildID, kind, id)
	return err
}

// AllowMember lets a user hold a protected role.
func (s *Store) AllowMember(ctx context.Context, guildID, roleID, userID uint64) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO protected_role_members (guild_id, role_id, user_id) VALUES (?, ?, ?)`,
		guildID, roleID, userID)
	return err
}

// DisallowMember removes the permission again.
func (s *Store) DisallowMember(ctx context.Context, guildID, roleID, userID uint64) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM protected_role_members WHERE guild_id = ? AND role_id = ? AND user_id = ?`,
		guildID, roleID, userID)
	return err
}

// MemberAllowed reports whether the user may hold the protected role.
func (s *Store) MemberAllowed(ctx context.Context, guildID, roleID, userID uint64) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM protected_role_members WHERE guild_id = ? AND role_id = ? AND user_id = ?`,
		guildID, roleID, userID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// SetSetting stores a per-server setting.
func (s *Store) SetSetting(ctx context.Context, guildID uint64, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO guild_settings (guild_id, key, value) VALUES (?, ?, ?)
ON CONFLICT(guild_id, key) DO UPDATE SET value = excluded.value`, guildID, key, value)
	return err
}

// Setting returns a per-server setting, or def when it is not set.
func (s *Store) Setting(ctx context.Context, guildID uint64, key, def string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM guild_settings WHERE guild_id = ? AND key = ?`,
		guildID, key).Scan(&v)
	if err == sql.ErrNoRows {
		return def, nil
	}
	return v, err
}

// Entry is one line of the change log.
type Entry struct {
	ID             int64
	GuildID        uint64
	At             time.Time
	ActorID        uint64
	Action         string
	TargetKind     string
	TargetID       uint64
	Detail         string
	Reason         string
	DiscordEntryID uint64 // the ID of Discord's audit log entry, 0 when avis wrote it itself
}

// AddLog appends an entry. An entry that came from Discord with an ID that is
// already stored is ignored, and added is false then.
func (s *Store) AddLog(ctx context.Context, e Entry) (added bool, err error) {
	if e.At.IsZero() {
		e.At = s.now()
	}
	const q = `INSERT OR IGNORE INTO audit_log
(guild_id, at, actor_id, action, target_kind, target_id, detail, reason, discord_entry_id)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	res, err := s.db.ExecContext(ctx, q, e.GuildID, e.At.Unix(), e.ActorID, e.Action, e.TargetKind,
		e.TargetID, e.Detail, e.Reason, e.DiscordEntryID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// RecentLog returns up to limit entries of a guild, newest first.
func (s *Store) RecentLog(ctx context.Context, guildID uint64, limit int) ([]Entry, error) {
	const q = `SELECT id, at, actor_id, action, target_kind, target_id, detail, reason, discord_entry_id
FROM audit_log WHERE guild_id = ? ORDER BY at DESC, id DESC LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, guildID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Entry
	for rows.Next() {
		e := Entry{GuildID: guildID}
		var ts int64
		if err := rows.Scan(&e.ID, &ts, &e.ActorID, &e.Action, &e.TargetKind, &e.TargetID,
			&e.Detail, &e.Reason, &e.DiscordEntryID); err != nil {
			return nil, err
		}
		e.At = time.Unix(ts, 0).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

// PruneLog deletes log entries older than the retention period and returns how
// many went. A retention of zero or less keeps everything.
func (s *Store) PruneLog(ctx context.Context, retention time.Duration) (int64, error) {
	if retention <= 0 {
		return 0, nil
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM audit_log WHERE at < ?`, s.now().Add(-retention).Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
