package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	bot "github.com/bwmarrin/discordgo"
	"github.com/joho/godotenv"
)

func main() {
	// Create session
	err := godotenv.Load()
	if err != nil {
		log.Println("Error loading .env file:", err)
	}
	token := os.Getenv("DISCORD_TOKEN")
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

	// Register channel configuration commands
	messageBot.RegisterCommand("setupserver", SetupServerCommand)
	messageBot.RegisterCommand("deleteserver", DeleteServerCommand)
	messageBot.RegisterCommand("listconfigs", ListConfigsCommand)
	messageBot.RegisterCommand("previewconfig", PreviewConfigCommand)
	messageBot.RegisterCommand("previewdelete", PreviewDeleteCommand)

	// Register role management commands
	messageBot.RegisterCommand("createrole", CreateRoleCommand)
	messageBot.RegisterCommand("deleterole", DeleteRoleCommand)
	messageBot.RegisterCommand("listroles", ListRolesCommand)
	messageBot.RegisterCommand("assignrole", AssignRoleCommand)
	messageBot.RegisterCommand("removerole", RemoveRoleCommand)
	messageBot.RegisterCommand("setuproles", SetupRolesCommand)
	messageBot.RegisterCommand("deleteroles", DeleteRolesCommand)

	// Register built-in triggers
	messageBot.RegisterTrigger("hello", HelloTrigger)
	messageBot.RegisterTrigger("hi", HelloTrigger)
	messageBot.RegisterTrigger("hey", HelloTrigger)
	messageBot.RegisterTrigger("goodbye", GoodbyeTrigger)
	messageBot.RegisterTrigger("bye", GoodbyeTrigger)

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

	// Set up the message handler
	session.AddHandler(func(s *bot.Session, m *bot.MessageCreate) {
		messageBot.HandleMessage(m, s)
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
