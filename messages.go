package main

import (
	"fmt"
	"strings"

	bot "github.com/bwmarrin/discordgo"
	"github.com/sirupsen/logrus"
)

const prefix string = "!avis"

// Checks if a message is from the bot itself
func isFromBot(m *bot.MessageCreate, s *bot.Session) bool {
	return m.Author.ID == s.State.User.ID
}

// CommandHandler represents a function that handles a specific command
type CommandHandler func(m *bot.MessageCreate, s *bot.Session, args []string)

// TriggerHandler represents a function that handles content-based triggers
type TriggerHandler func(m *bot.MessageCreate, s *bot.Session)

// CommandInfo holds information about a command for help display
type CommandInfo struct {
	Name        string
	Description string
	Usage       string
	Category    string
}

// MessageBot handles message processing and routing
type MessageBot struct {
	commands     map[string]CommandHandler
	triggers     map[string]TriggerHandler
	commandInfos map[string]CommandInfo
}

// NewMessageBot creates a new MessageBot instance
func NewMessageBot() *MessageBot {
	return &MessageBot{
		commands:     make(map[string]CommandHandler),
		triggers:     make(map[string]TriggerHandler),
		commandInfos: make(map[string]CommandInfo),
	}
}

// RegisterCommand registers a new command handler with info
func (mb *MessageBot) RegisterCommand(command string, handler CommandHandler) {
	mb.commands[strings.ToLower(command)] = handler
	logrus.Infof("Registered command: %s", command)
}

// RegisterCommandWithInfo registers a new command handler with detailed info
func (mb *MessageBot) RegisterCommandWithInfo(command string, handler CommandHandler, info CommandInfo) {
	mb.commands[strings.ToLower(command)] = handler
	mb.commandInfos[strings.ToLower(command)] = info
	logrus.Infof("Registered command with info: %s", command)
}

// RegisterCommandWithCategory registers a command with a simple category
func (mb *MessageBot) RegisterCommandWithCategory(command string, handler CommandHandler, description, usage, category string) {
	info := CommandInfo{
		Name:        command,
		Description: description,
		Usage:       usage,
		Category:    category,
	}
	mb.RegisterCommandWithInfo(command, handler, info)
}

// RegisterTrigger registers a new content trigger
func (mb *MessageBot) RegisterTrigger(trigger string, handler TriggerHandler) {
	mb.triggers[strings.ToLower(trigger)] = handler
	logrus.Infof("Registered trigger: %s", trigger)
}

// HandleMessage processes incoming messages
func (mb *MessageBot) HandleMessage(m *bot.MessageCreate, s *bot.Session) {
	if isFromBot(m, s) {
		return
	}

	logrus.Debugf("Processing message: %s from %s", m.Content, m.Author.Username)

	// Check for triggers first (content-based)
	mb.checkTriggers(m, s)

	// Check for commands (prefix-based)
	mb.checkCommands(m, s)
}

// checkTriggers looks for content-based triggers in the message
func (mb *MessageBot) checkTriggers(m *bot.MessageCreate, s *bot.Session) {
	content := strings.ToLower(m.Content)
	words := strings.Fields(content) // Split into individual words

	for trigger, handler := range mb.triggers {
		// Check if the trigger exists as a complete word
		for _, word := range words {
			// Remove common punctuation from the word
			cleanWord := strings.Trim(word, ".,!?;:()[]{}\"'")
			if cleanWord == trigger {
				logrus.Debugf("Trigger activated: %s", trigger)
				handler(m, s)
				break // Only trigger once per message
			}
		}
	}
}

// checkCommands looks for prefix-based commands
func (mb *MessageBot) checkCommands(m *bot.MessageCreate, s *bot.Session) {
	if !strings.HasPrefix(strings.ToLower(m.Content), strings.ToLower(prefix)) {
		return
	}

	args := strings.Fields(m.Content)
	if len(args) < 2 {
		mb.SendMessage(s, m.ChannelID, "Please specify a command after the prefix.")
		return
	}

	command := strings.ToLower(args[1])
	commandArgs := args[2:]

	if handler, exists := mb.commands[command]; exists {
		logrus.Debugf("Command executed: %s", command)
		handler(m, s, commandArgs)
	} else {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Unknown command: %s", command))
	}
}

// SendMessage sends a message to a specific channel
func (mb *MessageBot) SendMessage(s *bot.Session, channelID, content string) error {
	_, err := s.ChannelMessageSend(channelID, content)
	if err != nil {
		logrus.Errorf("Error sending message: %v", err)
	}
	return err
}

// SendEmbed sends an embed message to a specific channel
func (mb *MessageBot) SendEmbed(s *bot.Session, channelID string, embed *bot.MessageEmbed) error {
	_, err := s.ChannelMessageSendEmbed(channelID, embed)
	if err != nil {
		logrus.Errorf("Error sending embed: %v", err)
	}
	return err
}

// CreateEmbed creates a simple embed with title and description
func (mb *MessageBot) CreateEmbed(title, description string, color int) *bot.MessageEmbed {
	return &bot.MessageEmbed{
		Title:       title,
		Description: description,
		Color:       color,
	}
}

// React adds a reaction to a message
func (mb *MessageBot) React(s *bot.Session, channelID, messageID, emoji string) error {
	err := s.MessageReactionAdd(channelID, messageID, emoji)
	if err != nil {
		logrus.Errorf("Error adding reaction: %v", err)
	}
	return err
}

// SendMessageWithReaction sends a message and adds a reaction to it
func (mb *MessageBot) SendMessageWithReaction(s *bot.Session, channelID, content, emoji string) error {
	msg, err := s.ChannelMessageSend(channelID, content)
	if err != nil {
		return err
	}
	return mb.React(s, channelID, msg.ID, emoji)
}

// --- Built-in Command Handlers ---

// PingCommand handles the ping command
func PingCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &MessageBot{}
	mb.SendMessage(s, m.ChannelID, "🏓 Pong!")
}

// HelpCommand displays available commands dynamically
func HelpCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &MessageBot{}

	// Get the actual messageBot instance to access registered commands
	// We'll need to pass this differently, but for now let's create a static version
	// that fixes the formatting issue

	helpText := fmt.Sprintf(`**Basic Commands:**
**%s ping** - Check if bot is responsive
**%s help** - Show this help message
**%s info** - Show bot information
**%s echo <message>** - Echo back your message

**Channel Management:**
**%s createchannel <type> <name>** - Create a channel (text/voice/category)  
**%s deletechannel <name>** - Delete a channel
**%s listchannels** - List all server channels
**%s channelinfo [name]** - Show channel information

**Server Configuration:**
**%s setupserver <type>** - Set up channels from config (default/gaming)
**%s deleteserver <type> CONFIRM DELETE** - Remove channels from config
**%s listconfigs** - List available server configurations
**%s previewconfig <type>** - Preview what channels will be created
**%s previewdelete <type>** - Preview what channels will be deleted

**Triggers:**
Say "hello", "hi", or "hey" for a greeting!
Say "goodbye" or "bye" for a farewell!`,
		prefix, prefix, prefix, prefix, // Basic commands (4)
		prefix, prefix, prefix, prefix, // Channel management (4)
		prefix, prefix, prefix, prefix, prefix) // Server configuration (5)

	embed := mb.CreateEmbed("Available Commands 📋", helpText, 0x00ff00)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// DynamicHelpCommand displays available commands dynamically from registered commands
func DynamicHelpCommand(mb *MessageBot) func(*bot.MessageCreate, *bot.Session, []string) {
	return func(m *bot.MessageCreate, s *bot.Session, args []string) {
		// Group commands by category
		categories := map[string][]CommandInfo{
			"Basic":         {},
			"Channel":       {},
			"Configuration": {},
			"Other":         {},
		}

		// Add registered commands with info
		for _, info := range mb.commandInfos {
			if info.Category == "" {
				info.Category = "Other"
			}
			categories[info.Category] = append(categories[info.Category], info)
		}

		// Add default commands if not already registered with info
		defaultCommands := map[string]CommandInfo{
			"ping":          {Name: "ping", Description: "Check if bot is responsive", Usage: "ping", Category: "Basic"},
			"help":          {Name: "help", Description: "Show this help message", Usage: "help", Category: "Basic"},
			"info":          {Name: "info", Description: "Show bot information", Usage: "info", Category: "Basic"},
			"echo":          {Name: "echo", Description: "Echo back your message", Usage: "echo <message>", Category: "Basic"},
			"createchannel": {Name: "createchannel", Description: "Create a channel", Usage: "createchannel <type> <name>", Category: "Channel"},
			"deletechannel": {Name: "deletechannel", Description: "Delete a channel", Usage: "deletechannel <name>", Category: "Channel"},
			"listchannels":  {Name: "listchannels", Description: "List all server channels", Usage: "listchannels", Category: "Channel"},
			"channelinfo":   {Name: "channelinfo", Description: "Show channel information", Usage: "channelinfo [name]", Category: "Channel"},
			"setupserver":   {Name: "setupserver", Description: "Set up channels from config", Usage: "setupserver <type>", Category: "Configuration"},
			"deleteserver":  {Name: "deleteserver", Description: "Remove channels from config", Usage: "deleteserver <type> CONFIRM DELETE", Category: "Configuration"},
			"listconfigs":   {Name: "listconfigs", Description: "List available server configurations", Usage: "listconfigs", Category: "Configuration"},
			"previewconfig": {Name: "previewconfig", Description: "Preview what channels will be created", Usage: "previewconfig <type>", Category: "Configuration"},
			"previewdelete": {Name: "previewdelete", Description: "Preview what channels will be deleted", Usage: "previewdelete <type>", Category: "Configuration"},
		}

		// Fill in missing commands with defaults
		for cmdName, defaultInfo := range defaultCommands {
			if _, exists := mb.commandInfos[cmdName]; !exists {
				// Only add if the command is actually registered
				if _, commandExists := mb.commands[cmdName]; commandExists {
					categories[defaultInfo.Category] = append(categories[defaultInfo.Category], defaultInfo)
				}
			}
		}

		// Build help text
		var helpText strings.Builder

		categoryOrder := []string{"Basic", "Channel", "Configuration", "Other"}
		for _, categoryName := range categoryOrder {
			commands := categories[categoryName]
			if len(commands) > 0 {
				helpText.WriteString(fmt.Sprintf("**%s Commands:**\n", categoryName))
				for _, cmd := range commands {
					helpText.WriteString(fmt.Sprintf("**%s %s** - %s\n", prefix, cmd.Usage, cmd.Description))
				}
				helpText.WriteString("\n")
			}
		}

		// Add triggers section
		helpText.WriteString("**Triggers:**\n")
		helpText.WriteString("Say \"hello\", \"hi\", or \"hey\" for a greeting!\n")
		helpText.WriteString("Say \"goodbye\" or \"bye\" for a farewell!")

		embed := mb.CreateEmbed("Available Commands 📋", helpText.String(), 0x00ff00)
		mb.SendEmbed(s, m.ChannelID, embed)
	}
}

// --- Built-in Trigger Handlers ---

// HelloTrigger responds to greetings
func HelloTrigger(m *bot.MessageCreate, s *bot.Session) {
	mb := &MessageBot{}
	mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Hello %s! 👋", m.Author.Mention()))
}

// GoodbyeTrigger responds to farewells
func GoodbyeTrigger(m *bot.MessageCreate, s *bot.Session) {
	mb := &MessageBot{}
	mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Goodbye %s! See you later! 👋", m.Author.Username))
}
