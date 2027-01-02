package store

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const backupPrefix = "avis-"

var backupFile = regexp.MustCompile(`^avis-\d{8}T\d{6}Z\.db$`)

// Backup writes a consistent copy of the database into dir using SQLite's own
// VACUUM INTO (safe while avis is running) and then removes the oldest backups
// so that at most keep remain. The new file is written under a temporary name
// and renamed, so a failed backup never replaces a good one.
func (s *Store) Backup(ctx context.Context, dir string, keep int) (string, error) {
	if keep < 1 {
		return "", fmt.Errorf("keep must be at least 1")
	}
	if err := ensureDir(dir); err != nil {
		return "", err
	}
	name := backupPrefix + s.now().UTC().Format("20060102T150405Z") + ".db"
	final := filepath.Join(dir, name)
	tmp := final + ".tmp"
	_ = os.Remove(tmp)
	// VACUUM INTO takes a parameter for the file name.
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", tmp); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("back up database: %w", err)
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("finish backup: %w", err)
	}
	if err := pruneBackups(dir, keep); err != nil {
		return final, fmt.Errorf("backup written, cleaning old backups failed: %w", err)
	}
	return final, nil
}

func pruneBackups(dir string, keep int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && backupFile.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names) // the timestamp sorts chronologically
	for len(names) > keep {
		if err := os.Remove(filepath.Join(dir, names[0])); err != nil {
			return err
		}
		names = names[1:]
	}
	return nil
}

// RunBackups makes a backup now if the newest one is older than every, and
// then again every time that period has passed, until ctx ends. onResult gets
// every result; it may be nil.
func (s *Store) RunBackups(ctx context.Context, dir string, every time.Duration, keep int, onResult func(path string, err error)) {
	due := func() time.Duration {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return 0
		}
		var newest time.Time
		for _, e := range entries {
			if !backupFile.MatchString(e.Name()) {
				continue
			}
			t, err := time.Parse("20060102T150405Z", strings.TrimSuffix(strings.TrimPrefix(e.Name(), backupPrefix), ".db"))
			if err == nil && t.After(newest) {
				newest = t
			}
		}
		if wait := newest.Add(every).Sub(s.now()); wait > 0 {
			return wait
		}
		return 0
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(due()):
		}
		path, err := s.Backup(ctx, dir, keep)
		if onResult != nil {
			onResult(path, err)
		}
		if err != nil {
			// Do not retry in a tight loop when, for example, the disk is full.
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Hour):
			}
		}
	}
}

// Export writes the content of the database as JSON, one object per table.
// The meta table (approval) is included; nothing secret is stored in SQLite.
func (s *Store) Export(ctx context.Context, w io.Writer) error {
	tables := []string{"meta", "managed_objects", "protected_role_members", "guild_settings", "audit_log"}
	out := map[string][]map[string]any{}
	for _, t := range tables {
		rows, err := s.db.QueryContext(ctx, "SELECT * FROM "+t) // #nosec G202 -- fixed table names
		if err != nil {
			return fmt.Errorf("export %s: %w", t, err)
		}
		cols, err := rows.Columns()
		if err != nil {
			_ = rows.Close()
			return err
		}
		list := []map[string]any{}
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				_ = rows.Close()
				return err
			}
			row := make(map[string]any, len(cols))
			for i, c := range cols {
				if b, ok := vals[i].([]byte); ok {
					vals[i] = string(b)
				}
				row[c] = vals[i]
			}
			list = append(list, row)
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return err
		}
		out[t] = list
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
