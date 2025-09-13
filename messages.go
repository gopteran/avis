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
		// Generate help from actually registered commands
		var helpText strings.Builder

		// Group commands by inferred category
		basicCommands := []string{}
		channelCommands := []string{}
		roleCommands := []string{}
		configCommands := []string{}
		otherCommands := []string{}

		// Sort all registered commands into categories based on name patterns
		for cmdName := range mb.commands {
			// Skip help command to avoid recursion
			if cmdName == "help" {
				continue
			}

			// Categorize based on command name patterns
			if isBasicCommand(cmdName) {
				basicCommands = append(basicCommands, cmdName)
			} else if isChannelCommand(cmdName) {
				channelCommands = append(channelCommands, cmdName)
			} else if isRoleCommand(cmdName) {
				roleCommands = append(roleCommands, cmdName)
			} else if isConfigCommand(cmdName) {
				configCommands = append(configCommands, cmdName)
			} else {
				otherCommands = append(otherCommands, cmdName)
			}
		}

		// Build help text for each category
		if len(basicCommands) > 0 {
			helpText.WriteString("**Basic Commands:**\n")
			for _, cmd := range basicCommands {
				description := generateDescription(cmd)
				usage := generateUsage(cmd)
				helpText.WriteString(fmt.Sprintf("**%s %s** - %s\n", prefix, usage, description))
			}
			helpText.WriteString("\n")
		}

		if len(channelCommands) > 0 {
			helpText.WriteString("**Channel Management:**\n")
			for _, cmd := range channelCommands {
				description := generateDescription(cmd)
				usage := generateUsage(cmd)
				helpText.WriteString(fmt.Sprintf("**%s %s** - %s\n", prefix, usage, description))
			}
			helpText.WriteString("\n")
		}

		if len(roleCommands) > 0 {
			helpText.WriteString("**Role Management:**\n")
			for _, cmd := range roleCommands {
				description := generateDescription(cmd)
				usage := generateUsage(cmd)
				helpText.WriteString(fmt.Sprintf("**%s %s** - %s\n", prefix, usage, description))
			}
			helpText.WriteString("\n")
		}

		if len(configCommands) > 0 {
			helpText.WriteString("**Server Configuration:**\n")
			for _, cmd := range configCommands {
				description := generateDescription(cmd)
				usage := generateUsage(cmd)
				helpText.WriteString(fmt.Sprintf("**%s %s** - %s\n", prefix, usage, description))
			}
			helpText.WriteString("\n")
		}

		if len(otherCommands) > 0 {
			helpText.WriteString("**Other Commands:**\n")
			for _, cmd := range otherCommands {
				description := generateDescription(cmd)
				usage := generateUsage(cmd)
				helpText.WriteString(fmt.Sprintf("**%s %s** - %s\n", prefix, usage, description))
			}
			helpText.WriteString("\n")
		}

		// Add triggers section if any triggers are registered
		if len(mb.triggers) > 0 {
			helpText.WriteString("**Triggers:**\n")
			helpText.WriteString("Say words like: ")
			triggerWords := []string{}
			for trigger := range mb.triggers {
				triggerWords = append(triggerWords, fmt.Sprintf("\"%s\"", trigger))
			}
			helpText.WriteString(strings.Join(triggerWords, ", "))
		}

		embed := mb.CreateEmbed("Available Commands 📋", helpText.String(), 0x00ff00)
		mb.SendEmbed(s, m.ChannelID, embed)
	}
}

// Helper functions for command categorization
func isBasicCommand(cmdName string) bool {
	basicPatterns := []string{"ping", "info", "echo", "help"}
	for _, pattern := range basicPatterns {
		if strings.Contains(cmdName, pattern) {
			return true
		}
	}
	return false
}

func isChannelCommand(cmdName string) bool {
	channelPatterns := []string{"channel", "create", "delete", "list"}
	for _, pattern := range channelPatterns {
		if strings.Contains(cmdName, pattern) && !strings.Contains(cmdName, "server") && !strings.Contains(cmdName, "config") {
			return true
		}
	}
	return false
}

func isRoleCommand(cmdName string) bool {
	rolePatterns := []string{"role", "assign", "remove"}
	for _, pattern := range rolePatterns {
		if strings.Contains(cmdName, pattern) && !strings.Contains(cmdName, "server") {
			return true
		}
	}
	return false
}

func isConfigCommand(cmdName string) bool {
	configPatterns := []string{"server", "config", "setup", "preview"}
	for _, pattern := range configPatterns {
		if strings.Contains(cmdName, pattern) {
			return true
		}
	}
	return false
}

// Generate description based on command name
func generateDescription(cmdName string) string {
	descriptions := map[string]string{
		"ping":          "Check if bot is responsive",
		"info":          "Show bot information",
		"echo":          "Echo back your message",
		"createchannel": "Create a new channel",
		"deletechannel": "Delete a channel",
		"listchannels":  "List all server channels",
		"channelinfo":   "Show channel information",
		"createrole":    "Create a new role",
		"deleterole":    "Delete a role",
		"listroles":     "List all server roles",
		"assignrole":    "Assign a role to a user",
		"removerole":    "Remove a role from a user",
		"setuproles":    "Set up roles from configuration",
		"deleteroles":   "Remove roles from configuration",
		"setupserver":   "Set up channels from configuration",
		"deleteserver":  "Remove channels from configuration",
		"listconfigs":   "List available server configurations",
		"previewconfig": "Preview channels that will be created",
		"previewdelete": "Preview channels that will be deleted",
	}

	if desc, exists := descriptions[cmdName]; exists {
		return desc
	}

	// Generate generic description based on command name
	return fmt.Sprintf("Execute %s command", cmdName)
}

// Generate usage based on command name
func generateUsage(cmdName string) string {
	usages := map[string]string{
		"ping":          "ping",
		"info":          "info",
		"echo":          "echo <message>",
		"createchannel": "createchannel <type> <name>",
		"deletechannel": "deletechannel <name>",
		"listchannels":  "listchannels",
		"channelinfo":   "channelinfo [name]",
		"createrole":    "createrole <name> [color] [permissions...]",
		"deleterole":    "deleterole <name>",
		"listroles":     "listroles",
		"assignrole":    "assignrole <user> <role>",
		"removerole":    "removerole <user> <role>",
		"setuproles":    "setuproles <type>",
		"deleteroles":   "deleteroles <type> CONFIRM DELETE",
		"setupserver":   "setupserver <type>",
		"deleteserver":  "deleteserver <type> CONFIRM DELETE",
		"listconfigs":   "listconfigs",
		"previewconfig": "previewconfig <type>",
		"previewdelete": "previewdelete <type>",
	}

	if usage, exists := usages[cmdName]; exists {
		return usage
	}

	// Default usage is just the command name
	return cmdName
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
