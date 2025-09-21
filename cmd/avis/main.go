package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	bot "github.com/bwmarrin/discordgo"
	"github.com/sirupsen/logrus"

	"github.com/gopteran2/avis/internal/channels"
	"github.com/gopteran2/avis/internal/config"
	"github.com/gopteran2/avis/internal/messages"
	"github.com/gopteran2/avis/internal/roles"
	"github.com/gopteran2/avis/internal/users"
)

// setupLogging configures the logging system based on configuration
func setupLogging(cfg config.LoggingConfig) {
	// Set log level
	switch cfg.Level {
	case "debug":
		logrus.SetLevel(logrus.DebugLevel)
	case "info":
		logrus.SetLevel(logrus.InfoLevel)
	case "warn":
		logrus.SetLevel(logrus.WarnLevel)
	case "error":
		logrus.SetLevel(logrus.ErrorLevel)
	default:
		logrus.SetLevel(logrus.InfoLevel)
	}

	// Set log format
	if cfg.Format == "json" {
		logrus.SetFormatter(&logrus.JSONFormatter{})
	} else {
		logrus.SetFormatter(&logrus.TextFormatter{
			FullTimestamp: true,
		})
	}

	// Set log output file if specified
	if cfg.File != "" {
		file, err := os.OpenFile(cfg.File, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err != nil {
			logrus.Warn("Failed to open log file, using stdout:", err)
		} else {
			logrus.SetOutput(file)
		}
	}
}

func main() {
	// Initialize configuration manager
	configManager, err := config.NewConfigManager()
	if err != nil {
		log.Fatal("Error initializing configuration:", err)
	}

	// Enable config watching for development
	configManager.WatchConfig()

	// Set up logging based on configuration
	setupLogging(configManager.GetConfig().Logging)

	logrus.Info("Avis Discord Bot starting...")
	logrus.Infof("Using bot prefix: %s", configManager.GetBotPrefix())

	// Get token from config (which supports env variables)
	token := configManager.GetBotToken()
	if token == "" {
		log.Fatal("Bot token not found. Set AVIS_BOT_TOKEN environment variable or configure bot.token in config.yaml")
	}

	// Create session
	session, err := bot.New("Bot " + token)
	if err != nil {
		log.Fatal("Error creating Discord session:", err)
	}

	// Initialize the message bot
	messageBot := messages.NewMessageBot()

	// Register essential commands
	messageBot.RegisterCommand("help", messages.HelpCommand(messageBot))

	// Register commands from each package - this is the clean, modular approach
	channels.RegisterCommands(messageBot)
	roles.RegisterCommands(messageBot)
	users.RegisterCommands(messageBot)

	// Set up the main message handler
	session.AddHandler(func(s *bot.Session, m *bot.MessageCreate) {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					logrus.Errorf("Panic in message handler: %v", r)
				}
			}()
			messageBot.HandleMessage(m, s)
		}()
	})

	// Initialize and set up other handlers
	reactionRoleManager := users.NewReactionRoleManager(session)
	userManager := users.NewUserManager(session)

	// Set up reaction role handlers
	session.AddHandler(func(s *bot.Session, r *bot.MessageReactionAdd) {
		go func() {
			defer func() {
				if rec := recover(); rec != nil {
					logrus.Errorf("Panic in reaction add handler: %v", rec)
				}
			}()
			reactionRoleManager.HandleReactionAdd(s, r)
		}()
	})

	session.AddHandler(func(s *bot.Session, r *bot.MessageReactionRemove) {
		go func() {
			defer func() {
				if rec := recover(); rec != nil {
					logrus.Errorf("Panic in reaction remove handler: %v", rec)
				}
			}()
			reactionRoleManager.HandleReactionRemove(s, r)
		}()
	})

	// Set up welcome message handler
	session.AddHandler(func(s *bot.Session, m *bot.GuildMemberAdd) {
		go func() {
			defer func() {
				if rec := recover(); rec != nil {
					logrus.Errorf("Panic in member add handler: %v", rec)
				}
			}()
			userManager.WelcomeNewMember(s, m)
		}()
	})

	session.Identify.Intents = bot.IntentsAllWithoutPrivileged

	// Open WebSocket connection to Discord
	err = session.Open()
	if err != nil {
		log.Fatal("Error opening connection:", err)
	}
	defer session.Close()

	fmt.Println("Bot started!")

	// keep the program running until interrupted
	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-sc
}
