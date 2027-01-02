// Command avis is the Discord bot that manages the Gopteran server.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/snowflake/v2"

	"github.com/gopteran/avis/internal/admin"
	"github.com/gopteran/avis/internal/config"
	"github.com/gopteran/avis/internal/discordbot"
	"github.com/gopteran/avis/internal/sdnotify"
	"github.com/gopteran/avis/internal/store"
	"github.com/gopteran/avis/internal/version"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version":
			fmt.Println(version.String())
			return
		case "requirements":
			// Printed by release tooling; the updater compares it with the installed version.
			data, err := discordbot.Needs.JSON()
			if err != nil {
				fmt.Fprintln(os.Stderr, "avis:", err)
				os.Exit(1)
			}
			fmt.Println(string(data))
			return
		case "export", "approve", "backup":
			if err := runAdmin(os.Args[1]); err != nil {
				fmt.Fprintln(os.Stderr, "avis:", err)
				os.Exit(1)
			}
			return
		default:
			fmt.Fprintf(os.Stderr, "avis: unknown command %q (usage: avis [version|requirements|export|approve|backup])\n", os.Args[1])
			os.Exit(2)
		}
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "avis:", err)
		os.Exit(1)
	}
}

func run() error {
	path := os.Getenv("AVIS_CONFIG")
	if path == "" {
		path = "configs/config.yaml"
	}
	cfg, err := config.Load(path, os.Getenv)
	if err != nil {
		return err
	}
	log := cfg.Logger(os.Stderr)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	db, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if _, ok, err := db.Approved(ctx); err != nil {
		return err
	} else if !ok {
		log.Warn("database has no approval from the owner: avis changes nothing on the server; run `avis approve` to allow it")
	}
	go db.RunBackups(ctx, cfg.BackupDir, 24*time.Hour, cfg.BackupKeep, func(path string, err error) {
		if err != nil {
			log.Error("backup failed", "err", err)
			return
		}
		log.Info("backup written", "file", path)
		if n, err := db.PruneLog(ctx, cfg.LogRetention); err != nil {
			log.Error("prune change log", "err", err)
		} else if n > 0 {
			log.Info("old change log entries removed", "count", n)
		}
	})

	// Slash commands need no privileged intents: only the Guilds intent.
	client, err := disgo.New(cfg.Token.Reveal(),
		bot.WithGatewayConfigOpts(gateway.WithIntents(discordbot.Intents)),
	)
	if err != nil {
		return fmt.Errorf("create client: %w", err)
	}
	svc := admin.New(discordbot.NewGuilds(client.Rest), cfg.Guilds, log)
	svc.SetRecorder(func(ctx context.Context, e store.Entry) error { _, err := db.AddLog(ctx, e); return err })
	svc.SetGate(func(ctx context.Context) error {
		if _, ok, err := db.Approved(ctx); err != nil {
			return err
		} else if !ok {
			return &admin.UserError{Msg: "avis is not approved by the owner yet, so it changes nothing. The owner runs `avis approve` on the host."}
		}
		return nil
	})
	client.AddEventListeners(discordbot.Router(svc, log))

	ids := make([]snowflake.ID, len(cfg.Guilds))
	for i, g := range cfg.Guilds {
		ids[i] = snowflake.ID(g)
	}

	log.Info("starting", "version", version.Version, "guilds", len(cfg.Guilds))

	// A short Discord outage at start must not turn into a series of service
	// restarts, so the start-up calls are retried here for a while.
	err = retry(ctx, startupWindow, log, func() error {
		// Make sure no global commands linger: commands exist only in configured guilds.
		if _, err := client.Rest.SetGlobalCommands(client.ApplicationID, []discord.ApplicationCommandCreate{}); err != nil {
			return fmt.Errorf("clear global commands: %w", err)
		}
		if err := handler.SyncCommands(client, discordbot.Commands(), ids); err != nil {
			return fmt.Errorf("register commands: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	err = retry(ctx, startupWindow, log, func() error {
		if err := client.OpenGateway(ctx); err != nil {
			return fmt.Errorf("open gateway: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}

	n := sdnotify.New(os.Getenv)
	go sdnotify.Supervise(ctx, n, func() bool { return client.Gateway.Status() == gateway.StatusReady },
		sdnotify.WatchdogInterval(os.Getenv), reconnectGrace, time.Second, log)

	<-ctx.Done()
	log.Info("stopping")
	_ = n.Send("STOPPING=1")
	closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client.Close(closeCtx)
	return nil
}

const (
	// startupWindow is how long start-up calls are retried; TimeoutStartSec in the unit is larger.
	startupWindow = 3 * time.Minute
	// reconnectGrace is how long a lost Discord connection may last before the
	// watchdog stops being fed (and systemd restarts avis).
	reconnectGrace = 5 * time.Minute
)

// retry calls f until it succeeds, ctx ends or window has passed, with a
// growing pause between attempts.
func retry(ctx context.Context, window time.Duration, log *slog.Logger, f func() error) error {
	deadline := time.Now().Add(window)
	pause := 2 * time.Second
	for {
		err := f()
		if err == nil || ctx.Err() != nil {
			return err
		}
		if time.Now().Add(pause).After(deadline) {
			return err
		}
		log.Warn("start-up call failed, retrying", "err", err, "in", pause)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
		pause = min(pause*2, 30*time.Second)
	}
}

// runAdmin runs the commands an operator uses on the host: they work on the
// database file directly and need no Discord token.
func runAdmin(cmd string) error {
	path := os.Getenv("AVIS_CONFIG")
	if path == "" {
		path = "configs/config.yaml"
	}
	// The token and guilds are not needed here; give Load what it insists on.
	getenv := func(k string) string {
		switch {
		case k == "AVIS_BOT_TOKEN" && os.Getenv("AVIS_BOT_TOKEN") == "" && os.Getenv("AVIS_BOT_TOKEN_FILE") == "":
			return "unused"
		case k == "AVIS_GUILDS" && os.Getenv("AVIS_GUILDS") == "":
			return "1"
		}
		return os.Getenv(k)
	}
	cfg, err := config.Load(path, getenv)
	if err != nil {
		return err
	}
	ctx := context.Background()
	db, err := store.OpenExisting(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	switch cmd {
	case "export":
		return db.Export(ctx, os.Stdout)
	case "backup":
		p, err := db.Backup(ctx, cfg.BackupDir, cfg.BackupKeep)
		if err == nil {
			fmt.Println(p)
		}
		return err
	default: // approve
		who := "operator"
		if u := os.Getenv("USER"); u != "" {
			who = u
		}
		if err := db.Approve(ctx, who); err != nil {
			return err
		}
		fmt.Println("approved: avis may now act on the configured servers")
		return nil
	}
}
