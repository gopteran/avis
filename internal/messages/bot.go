package messages

import (
	"fmt"
	"strings"

	bot "github.com/bwmarrin/discordgo"
	"github.com/sirupsen/logrus"
)

const prefix string = "!"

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

// HelpCommand displays available commands dynamically from registered commands
func HelpCommand(mb *MessageBot) func(*bot.MessageCreate, *bot.Session, []string) {
	return func(m *bot.MessageCreate, s *bot.Session, args []string) {
		// Generate help from actually registered commands
		var helpText strings.Builder

		// Group commands by inferred category
		basicCommands := []string{}
		channelCommands := []string{}
		roleCommands := []string{}
		userCommands := []string{}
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
			} else if isUserCommand(cmdName) {
				userCommands = append(userCommands, cmdName)
			} else if isConfigCommand(cmdName) {
				configCommands = append(configCommands, cmdName)
			} else {
				otherCommands = append(otherCommands, cmdName)
			}
		}

		// Build help text for each category
		if len(basicCommands) > 0 {
			helpText.WriteString("**🔧 Essential Commands:**\n")
			for _, cmd := range basicCommands {
				description := generateDescription(cmd)
				usage := generateUsage(cmd)
				helpText.WriteString(fmt.Sprintf("**%s %s** - %s\n", prefix, usage, description))
			}
			helpText.WriteString("\n")
		}

		if len(channelCommands) > 0 {
			helpText.WriteString("**📋 Channel Management:**\n")
			for _, cmd := range channelCommands {
				description := generateDescription(cmd)
				usage := generateUsage(cmd)
				helpText.WriteString(fmt.Sprintf("**%s %s** - %s\n", prefix, usage, description))
			}
			helpText.WriteString("\n")
		}

		if len(roleCommands) > 0 {
			helpText.WriteString("**👑 Role Management:**\n")
			for _, cmd := range roleCommands {
				description := generateDescription(cmd)
				usage := generateUsage(cmd)
				helpText.WriteString(fmt.Sprintf("**%s %s** - %s\n", prefix, usage, description))
			}
			helpText.WriteString("\n")
		}

		if len(userCommands) > 0 {
			helpText.WriteString("**👤 User Interaction:**\n")
			for _, cmd := range userCommands {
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
	basicCommands := []string{"help"}
	for _, cmd := range basicCommands {
		if cmdName == cmd {
			return true
		}
	}
	return false
}

func isChannelCommand(cmdName string) bool {
	channelCommands := []string{"channel-create", "channel-delete", "channels", "channel-info"}
	for _, cmd := range channelCommands {
		if cmdName == cmd {
			return true
		}
	}
	return false
}

func isRoleCommand(cmdName string) bool {
	roleCommands := []string{"role-create", "role-delete", "roles", "role-add", "role-remove", "role-setup", "role-cleanup"}
	for _, cmd := range roleCommands {
		if cmdName == cmd {
			return true
		}
	}
	return false
}

func isUserCommand(cmdName string) bool {
	userCommands := []string{"user-info", "reaction-role-setup"}
	for _, cmd := range userCommands {
		if cmdName == cmd {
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
		"help":                "Show all available commands",
		"channel-create":      "Create a new channel",
		"channel-delete":      "Delete a channel",
		"channels":            "List all server channels",
		"channel-info":        "Show detailed channel information",
		"role-create":         "Create a new role with permissions",
		"role-delete":         "Delete a role",
		"roles":               "List all server roles",
		"role-add":            "Add a role to a user",
		"role-remove":         "Remove a role from a user",
		"role-setup":          "Set up roles from configuration",
		"role-cleanup":        "Remove roles from configuration",
		"user-info":           "Show detailed user information",
		"reaction-role-setup": "Set up reaction roles for automatic role assignment",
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
		"help":                "help",
		"channel-create":      "channel-create <type> <name>",
		"channel-delete":      "channel-delete <name>",
		"channels":            "channels",
		"channel-info":        "channel-info [name]",
		"role-create":         "role-create <name> [color] [permissions...]",
		"role-delete":         "role-delete <name>",
		"roles":               "roles",
		"role-add":            "role-add <user> <role>",
		"role-remove":         "role-remove <user> <role>",
		"role-setup":          "role-setup <type>",
		"role-cleanup":        "role-cleanup <type> CONFIRM DELETE",
		"user-info":           "user-info [@user]",
		"reaction-role-setup": "reaction-role-setup <message-id> <emoji> <role>",
	}

	if usage, exists := usages[cmdName]; exists {
		return usage
	}

	// Default usage is just the command name
	return cmdName
}
