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

	// Register built-in commands
	messageBot.RegisterCommand("ping", PingCommand)
	messageBot.RegisterCommand("help", DynamicHelpCommand(messageBot))

	// Register channel management commands
	messageBot.RegisterCommand("createchannel", CreateChannelCommand)
	messageBot.RegisterCommand("deletechannel", DeleteChannelCommand)
	messageBot.RegisterCommand("listchannels", ListChannelsCommand)
	messageBot.RegisterCommand("channelinfo", ChannelInfoCommand)

	// Register channel configuration commands (TODO: Implement missing commands)
	// messageBot.RegisterCommand("setupserver", SetupServerCommand)
	// messageBot.RegisterCommand("deleteserver", DeleteServerCommand)
	// messageBot.RegisterCommand("listconfigs", ListConfigsCommand)
	// messageBot.RegisterCommand("previewconfig", PreviewConfigCommand)
	// messageBot.RegisterCommand("previewdelete", PreviewDeleteCommand)

	// Register role management commands
	messageBot.RegisterCommand("createrole", CreateRoleCommand)
	messageBot.RegisterCommand("deleterole", DeleteRoleCommand)
	messageBot.RegisterCommand("listroles", ListRolesCommand)
	messageBot.RegisterCommand("assignrole", AssignRoleCommand)
	messageBot.RegisterCommand("removerole", RemoveRoleCommand)
	messageBot.RegisterCommand("setuproles", SetupRolesCommand)
	messageBot.RegisterCommand("deleteroles", DeleteRolesCommand)


	// // Register built-in triggers, these are for demo purposes
	// messageBot.RegisterTrigger("hello", HelloTrigger)
	// messageBot.RegisterTrigger("hi", HelloTrigger)
	// messageBot.RegisterTrigger("hey", HelloTrigger)
	// messageBot.RegisterTrigger("goodbye", GoodbyeTrigger)
	// messageBot.RegisterTrigger("bye", GoodbyeTrigger)

	// Add custom commands
	messageBot.RegisterCommand("info", func(m *bot.MessageCreate, s *bot.Session, args []string) {
		embed := messageBot.CreateEmbed("Bot Information",
			"I'm Avis, your Discord bot assistant!\nBuilt with Go and discordgo library.",
			0x0099ff)
		messageBot.SendEmbed(s, m.ChannelID, embed)
	})

	messageBot.RegisterCommand("echo", func(m *bot.MessageCreate, s *bot.Session, args []string) {
		if len(args) == 0 {
			messageBot.SendMessage(s, m.ChannelID, "Please provide something to echo!")
			return
		}
		echoText := fmt.Sprintf("Echo: %s", fmt.Sprintf("%v", args))
		messageBot.SendMessage(s, m.ChannelID, echoText)
	})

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
