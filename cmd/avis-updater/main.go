// Command avis-updater installs released versions of avis. It runs from a
// systemd timer as a separate program because avis itself cannot (and must
// not be able to) replace its own file.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/gopteran/avis/internal/updater"
	"github.com/gopteran/avis/internal/version"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		if errors.Is(err, updater.ErrNoNetwork) {
			// Not an update failure: nothing changed, the timer tries again.
			log.Warn("skipping this check", "err", err)
			return
		}
		log.Error("avis-updater failed", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	forced := flag.String("version", "", "install exactly this version (e.g. v0.1.0), also to go back; ignores the settings below")
	showVersion := flag.Bool("V", false, "print the updater version")
	flag.Parse()
	if *showVersion {
		fmt.Println(version.String())
		return nil
	}

	enabled := true
	if v := os.Getenv("AVIS_UPDATE_ENABLED"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("AVIS_UPDATE_ENABLED: %w", err)
		}
		enabled = b
	}
	minAge, err := time.ParseDuration(env("AVIS_UPDATE_MIN_AGE", "24h"))
	if err != nil || minAge < 0 {
		return fmt.Errorf("AVIS_UPDATE_MIN_AGE: want a duration such as 24h: %v", err)
	}
	if runtime.GOOS != "linux" || (runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64") {
		return fmt.Errorf("unsupported platform %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	repo := env("AVIS_UPDATE_REPO", "gopteran/avis")
	cache := env("CACHE_DIRECTORY", "/var/cache/avis-updater")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	u := &updater.Updater{
		Cfg: updater.Config{
			Enabled:        enabled,
			Pin:            os.Getenv("AVIS_UPDATE_VERSION"),
			MinAge:         minAge,
			Arch:           runtime.GOARCH,
			InstallDir:     env("AVIS_INSTALL_DIR", "/opt/avis"),
			StateDir:       env("STATE_DIRECTORY", "/var/lib/avis-updater"),
			Settle:         30 * time.Second,
			RestartTimeout: 5 * time.Minute,
		},
		Src: &updater.GitHub{Repo: repo},
		Att: &updater.Sigstore{Repo: repo, Workflow: "release.yml", CachePath: cache},
		Svc: updater.Systemd{Unit: env("AVIS_SERVICE", "avis.service")},
		Log: log,
	}
	return u.Run(ctx, *forced)
}
