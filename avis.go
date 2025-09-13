package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	bot "github.com/bwmarrin/discordgo"
	"github.com/joho/godotenv"
	"github.com/sirupsen/logrus"
)

// setupLogging configures the logging system based on configuration
func setupLogging(config LoggingConfig) {
	// Set log level
	switch config.Level {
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
	if config.Format == "json" {
		logrus.SetFormatter(&logrus.JSONFormatter{})
	} else {
		logrus.SetFormatter(&logrus.TextFormatter{
			FullTimestamp: true,
		})
	}

	// Set log output file if specified
	if config.File != "" {
		file, err := os.OpenFile(config.File, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err != nil {
			logrus.Warn("Failed to open log file, using stdout:", err)
		} else {
			logrus.SetOutput(file)
		}
	}
}

func main() {
	// Load .env file for backward compatibility
	err := godotenv.Load()
	if err != nil {
		log.Println("Warning: .env file not found, using environment variables")
	}

	// Initialize configuration manager
	configManager, err := NewConfigManager("channels.json")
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
		// Fallback to old DISCORD_TOKEN for backward compatibility
		token = os.Getenv("DISCORD_TOKEN")
		if token == "" {
			log.Fatal("Bot token not found. Set AVIS_BOT_TOKEN or DISCORD_TOKEN environment variable, or configure bot.token in config.yaml")
		}
	}

	// Create session
	session, err := bot.New("Bot " + token)
	if err != nil {
		log.Fatal("Error creating Discord session:", err)
	}

	// Initialize the message bot
	messageBot := NewMessageBot()

	// Register essential commands
	messageBot.RegisterCommand("help", HelpCommand(messageBot))

	// Register channel management commands (core functionality)
	messageBot.RegisterCommand("channel-create", CreateChannelCommand)
	messageBot.RegisterCommand("channel-delete", DeleteChannelCommand)
	messageBot.RegisterCommand("channels", ListChannelsCommand)
	messageBot.RegisterCommand("channel-info", ChannelInfoCommand)

	// Register role management commands (core functionality)
	messageBot.RegisterCommand("role-create", CreateRoleCommand)
	messageBot.RegisterCommand("role-delete", DeleteRoleCommand)
	messageBot.RegisterCommand("roles", ListRolesCommand)
	messageBot.RegisterCommand("role-add", AssignRoleCommand)
	messageBot.RegisterCommand("role-remove", RemoveRoleCommand)
	messageBot.RegisterCommand("role-setup", SetupRolesCommand)
	messageBot.RegisterCommand("role-cleanup", DeleteRolesCommand)

	// Register user interaction commands
	messageBot.RegisterCommand("user-info", UserInfoCommand)
	messageBot.RegisterCommand("reaction-role-setup", ReactionRoleSetupCommand)

	// Initialize user management systems
	reactionRoleManager := NewReactionRoleManager(session)
	userManager := NewUserManager(session)

	// Set up the message handler with goroutine for non-blocking processing
	session.AddHandler(func(s *bot.Session, m *bot.MessageCreate) {
		go func() {
			// Add panic recovery to prevent crashes
			defer func() {
				if r := recover(); r != nil {
					logrus.Errorf("Panic in message handler: %v", r)
				}
			}()
			messageBot.HandleMessage(m, s)
		}()
	})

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

	fmt.Println("Bot started")

	// keep the program running until interrupted
	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-sc
}
