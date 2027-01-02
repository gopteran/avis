package store

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestOpenIsWALAndMigrated(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	var mode string
	if err := s.db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode = %q, %v", mode, err)
	}
	var v int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil || v < 1 {
		t.Fatalf("user_version = %d, %v", v, err)
	}
}

func TestReopenKeepsDataAndRefusesNewerSchema(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(ctx, 1, "private", "yes"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "PRAGMA user_version = 999"); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if _, err := Open(ctx, dir); err == nil {
		t.Fatal("a database from a newer avis must be refused")
	}
}

func TestMigrationsAreConsecutive(t *testing.T) {
	if _, err := loadMigrations(); err != nil {
		t.Fatal(err)
	}
}

func TestNewDatabaseIsNotApproved(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if _, ok, err := s.Approved(ctx); err != nil || ok {
		t.Fatalf("new database approved = %v, %v", ok, err)
	}
	if err := s.Approve(ctx, "owner"); err != nil {
		t.Fatal(err)
	}
	a, ok, err := s.Approved(ctx)
	if err != nil || !ok || a.By != "owner" || a.At.IsZero() {
		t.Fatalf("approval = %+v, %v, %v", a, ok, err)
	}
}

func TestManagedAndProtectedMembers(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if err := s.SetManaged(ctx, Managed{GuildID: 1, Kind: KindRole, ID: 10, Name: "old"}); err != nil {
		t.Fatal(err)
	}
	// Renaming keeps the same row: the ID is the identity.
	if err := s.SetManaged(ctx, Managed{GuildID: 1, Kind: KindRole, ID: 10, Name: "new", Source: SourceGit}); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListManaged(ctx, 1, KindRole)
	if err != nil || len(list) != 1 || list[0].Name != "new" || list[0].Source != SourceGit {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if _, err := s.GetManaged(ctx, 1, KindRole, 11); err != ErrNotFound {
		t.Fatalf("unknown: %v", err)
	}
	if err := s.DeleteManaged(ctx, 1, KindRole, 10); err != nil {
		t.Fatal(err)
	}
	if list, _ = s.ListManaged(ctx, 1, KindRole); len(list) != 0 {
		t.Fatalf("not deleted: %+v", list)
	}
	if ok, _ := s.MemberAllowed(ctx, 1, 10, 5); ok {
		t.Fatal("allowed without grant")
	}
	_ = s.AllowMember(ctx, 1, 10, 5)
	_ = s.AllowMember(ctx, 1, 10, 5) // twice is fine
	if ok, _ := s.MemberAllowed(ctx, 1, 10, 5); !ok {
		t.Fatal("grant lost")
	}
	_ = s.DisallowMember(ctx, 1, 10, 5)
	if ok, _ := s.MemberAllowed(ctx, 1, 10, 5); ok {
		t.Fatal("grant not removed")
	}
}

func TestSettings(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	if v, _ := s.Setting(ctx, 1, "private", "no"); v != "no" {
		t.Fatalf("default = %q", v)
	}
	_ = s.SetSetting(ctx, 1, "private", "yes")
	_ = s.SetSetting(ctx, 1, "private", "maybe")
	if v, _ := s.Setting(ctx, 1, "private", "no"); v != "maybe" {
		t.Fatalf("value = %q", v)
	}
	if v, _ := s.Setting(ctx, 2, "private", "no"); v != "no" {
		t.Fatalf("other guild = %q", v)
	}
}

func TestLogDedupAndPrune(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }

	old := Entry{GuildID: 1, At: now.Add(-48 * time.Hour), Action: "role_update", TargetKind: "role", TargetID: 3, DiscordEntryID: 100}
	cur := Entry{GuildID: 1, At: now, ActorID: 7, Action: "channel_create", Reason: "by command"}
	for _, e := range []Entry{old, cur} {
		if added, err := s.AddLog(ctx, e); err != nil || !added {
			t.Fatalf("add: %v %v", added, err)
		}
	}
	if added, err := s.AddLog(ctx, old); err != nil || added {
		t.Fatalf("replayed Discord entry stored again: %v %v", added, err)
	}
	// Entries avis wrote itself have no Discord ID and are never deduplicated.
	if added, _ := s.AddLog(ctx, cur); !added {
		t.Fatal("own entries must not be deduplicated")
	}
	got, err := s.RecentLog(ctx, 1, 10)
	if err != nil || len(got) != 3 || got[2].DiscordEntryID != 100 {
		t.Fatalf("log = %+v, %v", got, err)
	}
	if n, _ := s.PruneLog(ctx, 0); n != 0 {
		t.Fatal("retention 0 keeps everything")
	}
	if n, err := s.PruneLog(ctx, 24*time.Hour); err != nil || n != 1 {
		t.Fatalf("pruned %d, %v", n, err)
	}
}

func TestBackupRotatesAndOpens(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	_ = s.SetSetting(ctx, 1, "k", "v")
	dir := filepath.Join(t.TempDir(), "backups")
	base := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	var last string
	for i := range 4 {
		s.now = func() time.Time { return base.Add(time.Duration(i) * 24 * time.Hour) }
		var err error
		if last, err = s.Backup(ctx, dir, 2); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Fatalf("kept %d files, want 2", len(entries))
	}
	restore := t.TempDir()
	data, _ := os.ReadFile(last)
	if err := os.WriteFile(filepath.Join(restore, FileName), data, 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Open(ctx, restore)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if v, _ := r.Setting(ctx, 1, "k", ""); v != "v" {
		t.Fatalf("backup lost data: %q", v)
	}
}

func TestBackupKeepsUnrelatedFiles(t *testing.T) {
	s := open(t)
	dir := t.TempDir()
	other := filepath.Join(dir, "notes.txt")
	_ = os.WriteFile(other, []byte("x"), 0o600)
	if _, err := s.Backup(context.Background(), dir, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("unrelated file removed")
	}
	if _, err := s.Backup(context.Background(), dir, 0); err == nil {
		t.Fatal("keep 0 must fail")
	}
}

func TestExport(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	_ = s.SetSetting(ctx, 1, "private", "yes")
	_, _ = s.AddLog(ctx, Entry{GuildID: 1, Action: "x"})
	var buf bytes.Buffer
	if err := s.Export(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	var out map[string][]map[string]any
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out["guild_settings"]) != 1 || len(out["audit_log"]) != 1 || out["meta"] == nil {
		t.Fatalf("export = %s", buf.String())
	}
}

func TestOpenExistingNeverCreates(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "empty")
	if _, err := OpenExisting(ctx, dir); err == nil || !strings.Contains(err.Error(), dir) {
		t.Fatalf("want error naming %s, got %v", dir, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("directory was created: %v", err)
	}
	// An existing but empty directory: still no file.
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenExisting(ctx, dir); err == nil {
		t.Fatal("want error")
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Fatalf("files created: %v", ents)
	}
	// Once the service has created it, it opens.
	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	s, err = OpenExisting(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
}
