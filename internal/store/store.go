// Package store keeps avis's state in one SQLite file: the Discord IDs it
// manages, settings, the change log and copies of the server. The driver is
// pure Go (no cgo). The database runs in WAL mode and is migrated with the
// numbered files in migrations/.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// FileName is the database file inside the data directory.
const FileName = "avis.db"

// Meta keys.
const (
	metaApprovedAt = "approved_at"
	metaApprovedBy = "approved_by"
)

// Store is an open database.
type Store struct {
	db   *sql.DB
	path string
	now  func() time.Time
}

// Open opens (and creates, when needed) the database in dir and applies all
// migrations that have not run yet. A database that is newer than this binary
// is refused.
func Open(ctx context.Context, dir string) (*Store, error) {
	return openDB(ctx, dir, true)
}

// OpenExisting opens the database in dir like Open, but never creates the
// directory or the file: only the service may do that. The operator commands
// (approve, backup, export) use it, so that running them in the wrong
// directory or as the wrong user fails instead of silently making a second
// database the service never sees.
func OpenExisting(ctx context.Context, dir string) (*Store, error) {
	return openDB(ctx, dir, false)
}

func openDB(ctx context.Context, dir string, create bool) (*Store, error) {
	path := filepath.Join(dir, FileName)
	if create {
		if err := ensureDir(dir); err != nil {
			return nil, err
		}
	} else if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("no database %s in data directory %q: avis does not create it here (only the service does). "+
			"Point data_dir or AVIS_DATA_DIR at the service's data directory; see the README", FileName, dir)
	}
	// Pragmas in the DSN apply to every connection of the pool.
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)" +
		"&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	s := &Store{db: db, path: path, now: time.Now}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Path is the database file.
func (s *Store) Path() string { return s.path }

type migration struct {
	version int
	name    string
	sql     string
}

var migrationName = regexp.MustCompile(`^(\d{4})_[a-z0-9_]+\.sql$`)

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries {
		m := migrationName.FindStringSubmatch(e.Name())
		if m == nil {
			return nil, fmt.Errorf("migration %q: name must be NNNN_name.sql", e.Name())
		}
		v, _ := strconv.Atoi(m[1])
		b, err := migrationFS.ReadFile("migrations/" + e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: e.Name(), sql: string(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	for i, m := range out {
		if m.version != i+1 {
			return nil, fmt.Errorf("migration %s: versions must be consecutive from 1", m.name)
		}
	}
	return out, nil
}

// migrate applies the missing migrations, each in its own transaction. The
// schema version lives in PRAGMA user_version.
func (s *Store) migrate(ctx context.Context) error {
	migs, err := loadMigrations()
	if err != nil {
		return err
	}
	var cur int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&cur); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if cur > len(migs) {
		return fmt.Errorf("database schema is version %d, this avis only knows %d: upgrade avis", cur, len(migs))
	}
	for _, m := range migs[cur:] {
		if err := s.apply(ctx, m); err != nil {
			return fmt.Errorf("migration %s: %w", m.name, err)
		}
	}
	return nil
}

func (s *Store) apply(ctx context.Context, m migration) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return err
	}
	// PRAGMA does not take parameters; version is an int we parsed ourselves.
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(m.version)); err != nil {
		return err
	}
	return tx.Commit()
}

// Approval is the owner's consent to let avis act on the server.
type Approval struct {
	At time.Time
	By string
}

// Approved returns the approval, or ok=false when the owner has not approved
// yet. A new or empty database is never approved: avis then changes nothing on
// the server.
func (s *Store) Approved(ctx context.Context) (a Approval, ok bool, err error) {
	at, ok, err := s.meta(ctx, metaApprovedAt)
	if err != nil || !ok {
		return Approval{}, false, err
	}
	n, err := strconv.ParseInt(at, 10, 64)
	if err != nil {
		return Approval{}, false, fmt.Errorf("stored approval time %q: %w", at, err)
	}
	by, _, err := s.meta(ctx, metaApprovedBy)
	if err != nil {
		return Approval{}, false, err
	}
	return Approval{At: time.Unix(n, 0).UTC(), By: by}, true, nil
}

// Approve records that the owner agreed; by is free text (for example the
// operating system user that ran `avis approve`).
func (s *Store) Approve(ctx context.Context, by string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	const q = "INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value"
	if _, err := tx.ExecContext(ctx, q, metaApprovedAt, strconv.FormatInt(s.now().Unix(), 10)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, q, metaApprovedBy, by); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) meta(ctx context.Context, key string) (string, bool, error) {
	var v string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")
