package messages

import (
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestMessageBot(t *testing.T) {
	bot := NewMessageBot()

	if bot == nil {
		t.Fatal("Expected NewMessageBot to return a non-nil bot") // Use Fatal instead of Error
	}

	// Test command registration
	testHandler := func(m *discordgo.MessageCreate, s *discordgo.Session, args []string) {}
	bot.RegisterCommand("test", testHandler)

	if len(bot.commands) != 1 {
		t.Errorf("Expected 1 command, got %d", len(bot.commands))
	}
}

func TestBotMessageFiltering(t *testing.T) {
	// Create mock message and session for testing
	botUser := &discordgo.User{
		ID:  "123456789",
		Bot: true,
	}

	humanUser := &discordgo.User{
		ID:  "987654321",
		Bot: false,
	}

	// Create mock messages
	botMessage := &discordgo.MessageCreate{
		Message: &discordgo.Message{
			Author: botUser,
		},
	}

	humanMessage := &discordgo.MessageCreate{
		Message: &discordgo.Message{
			Author: humanUser,
		},
	}

	// Create mock session
	session := &discordgo.Session{
		State: &discordgo.State{},
	}
	session.State.User = botUser // Bot is the same as the user in session

	// Test bot message detection
	if !isFromBot(botMessage, session) {
		t.Error("Expected bot message to be detected as from bot")
	}

	// Update session to have different user ID
	session.State.User = &discordgo.User{ID: "000000000"}

	if isFromBot(botMessage, session) {
		t.Error("Expected bot message to not be detected as from bot when IDs don't match")
	}

	if isFromBot(humanMessage, session) {
		t.Error("Expected human message to not be detected as from bot")
	}
}

func TestCommandRegistration(t *testing.T) {
	bot := NewMessageBot()

	// Test basic command registration
	testHandler := func(m *discordgo.MessageCreate, s *discordgo.Session, args []string) {}
	bot.RegisterCommand("test", testHandler)

	if len(bot.commands) != 1 {
		t.Errorf("Expected 1 command, got %d", len(bot.commands))
	}

	// Test command with info registration
	info := CommandInfo{
		Name:        "testcmd",
		Description: "Test command",
		Usage:       "testcmd <arg>",
		Category:    "test",
	}
	bot.RegisterCommandWithInfo("testcmd", testHandler, info)

	if len(bot.commands) != 2 {
		t.Errorf("Expected 2 commands, got %d", len(bot.commands))
	}

	if len(bot.commandInfos) != 1 {
		t.Errorf("Expected 1 command info, got %d", len(bot.commandInfos))
	}
}

func TestTriggerRegistration(t *testing.T) {
	bot := NewMessageBot()

	triggerHandler := func(m *discordgo.MessageCreate, s *discordgo.Session) {}
	bot.RegisterTrigger("hello", triggerHandler)

	if len(bot.triggers) != 1 {
		t.Errorf("Expected 1 trigger, got %d", len(bot.triggers))
	}
}

func TestCommandCategorization(t *testing.T) {
	// Test the helper functions for command categorization
	testCases := []struct {
		command  string
		function string
		expected bool
	}{
		{"help", "basic", true},
		{"channel-create", "channel", true},
		{"channel-delete", "channel", true},
		{"channels", "channel", true},
		{"channel-info", "channel", true},
		{"role-create", "role", true},
		{"role-delete", "role", true},
		{"roles", "role", true},
		{"role-add", "role", true},
		{"role-remove", "role", true},
		{"role-setup", "role", true},
		{"role-cleanup", "role", true},
		{"randomcommand", "other", true},
	}

	for _, tc := range testCases {
		var result bool
		switch tc.function {
		case "basic":
			result = isBasicCommand(tc.command)
		case "channel":
			result = isChannelCommand(tc.command)
		case "role":
			result = isRoleCommand(tc.command)
		case "config":
			result = isConfigCommand(tc.command)
		case "other":
			// For other commands, test that none of the category functions return true
			result = !isBasicCommand(tc.command) && !isChannelCommand(tc.command) &&
				!isRoleCommand(tc.command) && !isConfigCommand(tc.command)
		}

		if result != tc.expected {
			t.Errorf("%s command categorization failed: expected %v, got %v", tc.command, tc.expected, result)
		}
	}
}

func TestMessageUtilities(t *testing.T) {
	bot := NewMessageBot()

	// Test embed creation
	embed := bot.CreateEmbed("Test Title", "Test Description", 0xFF0000)

	if embed.Title != "Test Title" {
		t.Errorf("Expected title 'Test Title', got '%s'", embed.Title)
	}

	if embed.Description != "Test Description" {
		t.Errorf("Expected description 'Test Description', got '%s'", embed.Description)
	}

	if embed.Color != 0xFF0000 {
		t.Errorf("Expected color 0xFF0000, got %d", embed.Color)
	}
}
