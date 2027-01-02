// Package config loads the bot configuration from a YAML file and the
// environment. The token only comes from the environment or a file, never
// from the YAML file, and it is never printed.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Secret holds a value that must never end up in a log line.
type Secret string

// String implements fmt.Stringer.
func (Secret) String() string { return "[redacted]" }

// GoString implements fmt.GoStringer.
func (Secret) GoString() string { return "[redacted]" }

// LogValue implements slog.LogValuer.
func (Secret) LogValue() slog.Value { return slog.StringValue("[redacted]") }

// Reveal returns the secret value; only use it to authenticate.
func (s Secret) Reveal() string { return string(s) }

// Config is the validated configuration.
type Config struct {
	Token  Secret
	Guilds []uint64
	Log    Log
	// DataDir holds the SQLite database.
	DataDir string
	// BackupDir is where daily backups go; BackupKeep is how many are kept.
	BackupDir  string
	BackupKeep int
	// LogRetention is how long change log entries are kept; 0 keeps them all.
	LogRetention time.Duration
}

// Log configures logging.
type Log struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

type file struct {
	// Guilds are the IDs of the servers avis may act in.
	Guilds []string `yaml:"guilds"`
	Log    Log      `yaml:"log"`
	// DataDir is the directory for the database (default: $STATE_DIRECTORY, else "data").
	DataDir string `yaml:"data_dir"`
	Backup  struct {
		Dir  string `yaml:"dir"`
		Keep int    `yaml:"keep"`
	} `yaml:"backup"`
	LogRetentionDays *int `yaml:"log_retention_days"`
}

// Load reads the YAML file at path (it may be missing when AVIS_GUILDS is
// set) and applies the environment. getenv is os.Getenv in production.
func Load(path string, getenv func(string) string) (*Config, error) {
	var f file
	data, err := os.ReadFile(path) // #nosec G304 -- path is operator configuration
	switch {
	case err == nil:
		if err := yaml.Unmarshal(data, &f); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	case errors.Is(err, os.ErrNotExist):
	default:
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	if env := getenv("AVIS_GUILDS"); env != "" {
		f.Guilds = strings.Split(env, ",")
	}
	if v := getenv("AVIS_LOG_LEVEL"); v != "" {
		f.Log.Level = v
	}
	if v := getenv("AVIS_LOG_FORMAT"); v != "" {
		f.Log.Format = v
	}

	if v := getenv("AVIS_DATA_DIR"); v != "" {
		f.DataDir = v
	}
	cfg := &Config{Log: f.Log, DataDir: f.DataDir, BackupDir: f.Backup.Dir, BackupKeep: f.Backup.Keep}
	if cfg.DataDir == "" {
		// systemd sets STATE_DIRECTORY for units with StateDirectory=.
		cfg.DataDir = strings.Split(getenv("STATE_DIRECTORY"), ":")[0]
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "data"
	}
	if cfg.BackupDir == "" {
		cfg.BackupDir = filepath.Join(cfg.DataDir, "backups")
	}
	if cfg.BackupKeep == 0 {
		cfg.BackupKeep = 7
	}
	if cfg.BackupKeep < 0 {
		return nil, errors.New("backup.keep must be at least 1")
	}
	days := 90
	if f.LogRetentionDays != nil {
		days = *f.LogRetentionDays
	}
	if days < 0 {
		return nil, errors.New("log_retention_days must be 0 (keep everything) or more")
	}
	cfg.LogRetention = time.Duration(days) * 24 * time.Hour
	if cfg.Log.Level == "" {
		cfg.Log.Level = "info"
	}
	if cfg.Log.Format == "" {
		cfg.Log.Format = "text"
	}
	if cfg.Token, err = loadToken(getenv); err != nil {
		return nil, err
	}
	for _, raw := range f.Guilds {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			return nil, fmt.Errorf("invalid guild ID %q", raw)
		}
		cfg.Guilds = append(cfg.Guilds, id)
	}
	if len(cfg.Guilds) == 0 {
		return nil, errors.New("no guilds configured: set guilds in the config file or AVIS_GUILDS")
	}
	return cfg, nil
}

// loadToken reads AVIS_BOT_TOKEN_FILE (a systemd credential) or AVIS_BOT_TOKEN.
func loadToken(getenv func(string) string) (Secret, error) {
	direct, path := getenv("AVIS_BOT_TOKEN"), getenv("AVIS_BOT_TOKEN_FILE")
	switch {
	case direct != "" && path != "":
		return "", errors.New("set either AVIS_BOT_TOKEN or AVIS_BOT_TOKEN_FILE, not both")
	case path != "":
		b, err := os.ReadFile(path) // #nosec G304 -- path is operator configuration
		if err != nil {
			return "", fmt.Errorf("read token file: %w", err)
		}
		direct = strings.TrimSpace(string(b))
	}
	if direct == "" {
		return "", errors.New("no bot token: set AVIS_BOT_TOKEN or AVIS_BOT_TOKEN_FILE")
	}
	return Secret(direct), nil
}

// Logger builds the logger described by the configuration.
func (c *Config) Logger(w *os.File) *slog.Logger {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(c.Log.Level)); err != nil {
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lvl}
	if c.Log.Format == "json" {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}
