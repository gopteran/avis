package main

import (
	"fmt"
	"strings"

	bot "github.com/bwmarrin/discordgo"
	"github.com/sirupsen/logrus"
)

const prefix string = "!gopteran"

// Checks if a message is from the bot itself
func isFromBot(m *bot.MessageCreate, s *bot.Session) bool {
	return m.Author.ID == s.State.User.ID
}

// CommandHandler represents a function that handles a specific command
type CommandHandler func(m *bot.MessageCreate, s *bot.Session, args []string)

// TriggerHandler represents a function that handles content-based triggers
type TriggerHandler func(m *bot.MessageCreate, s *bot.Session)

// MessageBot handles message processing and routing
type MessageBot struct {
	commands map[string]CommandHandler
	triggers map[string]TriggerHandler
}

// NewMessageBot creates a new MessageBot instance
func NewMessageBot() *MessageBot {
	return &MessageBot{
		commands: make(map[string]CommandHandler),
		triggers: make(map[string]TriggerHandler),
	}
}

// RegisterCommand registers a new command handler
func (mb *MessageBot) RegisterCommand(command string, handler CommandHandler) {
	mb.commands[strings.ToLower(command)] = handler
	logrus.Infof("Registered command: %s", command)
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

// HelpCommand displays available commands
func HelpCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &MessageBot{}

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

**Triggers:**
Say "hello", "hi", or "hey" for a greeting!
Say "goodbye" or "bye" for a farewell!`,
		prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix)

	embed := mb.CreateEmbed("Available Commands 📋", helpText, 0x00ff00)
	mb.SendEmbed(s, m.ChannelID, embed)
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
