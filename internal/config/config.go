// Package config loads the bot configuration from a YAML file and the
// environment. The token only comes from the environment or a file, never
// from the YAML file, and it is never printed.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"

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

	cfg := &Config{Log: f.Log}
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
