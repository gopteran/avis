// Command avis is the Discord bot that manages the Gopteran server.
package main

import (
	"context"
	"fmt"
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
)

func main() {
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

	// Slash commands need no privileged intents: only the Guilds intent.
	client, err := disgo.New(cfg.Token.Reveal(),
		bot.WithGatewayConfigOpts(gateway.WithIntents(gateway.IntentGuilds)),
	)
	if err != nil {
		return fmt.Errorf("create client: %w", err)
	}
	svc := admin.New(discordbot.NewGuilds(client.Rest), cfg.Guilds, log)
	client.AddEventListeners(discordbot.Router(svc, log))

	ids := make([]snowflake.ID, len(cfg.Guilds))
	for i, g := range cfg.Guilds {
		ids[i] = snowflake.ID(g)
	}
	// Make sure no global commands linger: commands exist only in configured guilds.
	if _, err := client.Rest.SetGlobalCommands(client.ApplicationID, []discord.ApplicationCommandCreate{}); err != nil {
		return fmt.Errorf("clear global commands: %w", err)
	}
	if err := handler.SyncCommands(client, discordbot.Commands(), ids); err != nil {
		return fmt.Errorf("register commands: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := client.OpenGateway(ctx); err != nil {
		return fmt.Errorf("open gateway: %w", err)
	}
	log.Info("avis started", "guilds", len(cfg.Guilds))
	<-ctx.Done()

	closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client.Close(closeCtx)
	return nil
}
