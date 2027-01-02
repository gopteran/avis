package config

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	cfgPath := write(t, dir, "config.yaml", "guilds: ['111', '222']\nlog:\n  level: debug\n")
	tokPath := write(t, dir, "token", "file-token\n")

	cfg, err := Load(cfgPath, env(map[string]string{"AVIS_BOT_TOKEN_FILE": tokPath}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token.Reveal() != "file-token" || len(cfg.Guilds) != 2 || cfg.Guilds[1] != 222 || cfg.Log.Level != "debug" {
		t.Fatalf("unexpected config %+v", cfg)
	}

	// environment overrides the file
	cfg, err = Load(cfgPath, env(map[string]string{"AVIS_BOT_TOKEN": "t", "AVIS_GUILDS": "5, 6"}))
	if err != nil || len(cfg.Guilds) != 2 || cfg.Guilds[0] != 5 {
		t.Fatalf("got %+v, %v", cfg, err)
	}

	// a missing file is fine when the environment names the guilds
	if _, err = Load(filepath.Join(dir, "missing.yaml"), env(map[string]string{"AVIS_BOT_TOKEN": "t", "AVIS_GUILDS": "5"})); err != nil {
		t.Fatal(err)
	}
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	cfgPath := write(t, dir, "config.yaml", "guilds: ['1']\n")
	tokPath := write(t, dir, "token", "x")
	bad := write(t, dir, "bad.yaml", "guilds: [")
	for name, tc := range map[string]struct {
		path string
		env  map[string]string
	}{
		"no token":        {cfgPath, nil},
		"both tokens":     {cfgPath, map[string]string{"AVIS_BOT_TOKEN": "a", "AVIS_BOT_TOKEN_FILE": tokPath}},
		"missing file":    {cfgPath, map[string]string{"AVIS_BOT_TOKEN_FILE": filepath.Join(dir, "nope")}},
		"no guilds":       {filepath.Join(dir, "none.yaml"), map[string]string{"AVIS_BOT_TOKEN": "a"}},
		"bad guild id":    {cfgPath, map[string]string{"AVIS_BOT_TOKEN": "a", "AVIS_GUILDS": "abc"}},
		"zero guild id":   {cfgPath, map[string]string{"AVIS_BOT_TOKEN": "a", "AVIS_GUILDS": "0"}},
		"broken yaml":     {bad, map[string]string{"AVIS_BOT_TOKEN": "a"}},
		"token path used": {cfgPath, map[string]string{"AVIS_BOT_TOKEN_FILE": dir}},
	} {
		if _, err := Load(tc.path, env(tc.env)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestSecretIsNeverPrinted(t *testing.T) {
	s := Secret("super-secret")
	var buf bytes.Buffer
	l := slog.New(slog.NewTextHandler(&buf, nil))
	l.Info("x", "token", s)
	out := fmt.Sprintf("%v %+v %s %#v", s, s, s, s) + buf.String()
	if strings.Contains(out, "super-secret") {
		t.Fatalf("secret leaked: %s", out)
	}
}

func TestDataDirAndBackupDefaults(t *testing.T) {
	base := map[string]string{"AVIS_BOT_TOKEN": "t", "AVIS_GUILDS": "1"}
	missing := filepath.Join(t.TempDir(), "none.yaml")

	c, err := Load(missing, env(base))
	if err != nil {
		t.Fatal(err)
	}
	if c.DataDir != "data" || c.BackupDir != filepath.Join("data", "backups") || c.BackupKeep != 7 {
		t.Fatalf("defaults = %+v", c)
	}
	if c.LogRetention != 90*24*time.Hour {
		t.Fatalf("retention = %v", c.LogRetention)
	}

	base["STATE_DIRECTORY"] = "/var/lib/avis"
	c, _ = Load(missing, env(base))
	if c.DataDir != "/var/lib/avis" {
		t.Fatalf("STATE_DIRECTORY ignored: %q", c.DataDir)
	}
	base["AVIS_DATA_DIR"] = "/srv/x"
	c, _ = Load(missing, env(base))
	if c.DataDir != "/srv/x" {
		t.Fatalf("AVIS_DATA_DIR must win: %q", c.DataDir)
	}
}

func TestRetentionZeroKeepsEverythingAndNegativeFails(t *testing.T) {
	base := env(map[string]string{"AVIS_BOT_TOKEN": "t", "AVIS_GUILDS": "1"})
	dir := t.TempDir()
	c, err := Load(write(t, dir, "a.yaml", "log_retention_days: 0\n"), base)
	if err != nil || c.LogRetention != 0 {
		t.Fatalf("zero: %v %v", c, err)
	}
	if _, err := Load(write(t, dir, "b.yaml", "log_retention_days: -1\n"), base); err == nil {
		t.Fatal("negative retention accepted")
	}
	if _, err := Load(write(t, dir, "c.yaml", "backup:\n  keep: -2\n"), base); err == nil {
		t.Fatal("negative keep accepted")
	}
}
