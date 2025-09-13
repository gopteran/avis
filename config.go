package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	bot "github.com/bwmarrin/discordgo"
	"github.com/sirupsen/logrus"
)

// ChannelConfig represents a single channel configuration
type ChannelConfig struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Topic string `json:"topic,omitempty"`
}

// CategoryConfig represents a category with its channels
type CategoryConfig struct {
	Name     string          `json:"name"`
	Channels []ChannelConfig `json:"channels"`
}

// ServerConfig represents a complete server configuration
type ServerConfig struct {
	Categories         []CategoryConfig `json:"categories"`
	StandaloneChannels []ChannelConfig  `json:"standalone_channels,omitempty"`
}

// ChannelsConfiguration holds all server configurations
type ChannelsConfiguration struct {
	DefaultChannels ServerConfig            `json:"default_channels"`
	GamingServer    ServerConfig            `json:"gaming_server"`
	CustomServers   map[string]ServerConfig `json:"custom_servers,omitempty"`
}

// ConfigManager handles channel configuration
type ConfigManager struct {
	config     *ChannelsConfiguration
	configFile string
}

// NewConfigManager creates a new ConfigManager
func NewConfigManager(configFile string) (*ConfigManager, error) {
	cm := &ConfigManager{
		configFile: configFile,
	}

	err := cm.LoadConfig()
	if err != nil {
		return nil, err
	}

	return cm, nil
}

// LoadConfig loads the channel configuration from JSON file
func (cm *ConfigManager) LoadConfig() error {
	data, err := os.ReadFile(cm.configFile)
	if err != nil {
		return fmt.Errorf("error reading config file: %v", err)
	}

	err = json.Unmarshal(data, &cm.config)
	if err != nil {
		return fmt.Errorf("error parsing config file: %v", err)
	}

	logrus.Infof("Loaded channel configuration from %s", cm.configFile)
	return nil
}

// SaveConfig saves the current configuration to the JSON file
func (cm *ConfigManager) SaveConfig() error {
	data, err := json.MarshalIndent(cm.config, "", "  ")
	if err != nil {
		return fmt.Errorf("error marshalling config: %v", err)
	}

	err = os.WriteFile(cm.configFile, data, 0644)
	if err != nil {
		return fmt.Errorf("error writing config file: %v", err)
	}

	logrus.Infof("Saved channel configuration to %s", cm.configFile)
	return nil
}

// GetServerConfig gets configuration for a specific server type
func (cm *ConfigManager) GetServerConfig(serverType string) (*ServerConfig, error) {
	switch strings.ToLower(serverType) {
	case "default", "":
		return &cm.config.DefaultChannels, nil
	case "gaming":
		return &cm.config.GamingServer, nil
	default:
		if config, exists := cm.config.CustomServers[serverType]; exists {
			return &config, nil
		}
		return nil, fmt.Errorf("server type '%s' not found", serverType)
	}
}

// ListServerTypes returns all available server types
func (cm *ConfigManager) ListServerTypes() []string {
	types := []string{"default", "gaming"}
	for customType := range cm.config.CustomServers {
		types = append(types, customType)
	}
	return types
}

// DeleteServerChannels removes all channels for a server type
func (cm *ConfigManager) DeleteServerChannels(session *bot.Session, guildID, serverType string) error {
	config, err := cm.GetServerConfig(serverType)
	if err != nil {
		return err
	}

	channelManager := NewChannelManager(session)
	deletedCount := 0

	// Get all guild channels first
	allChannels, err := channelManager.GetGuildChannels(guildID)
	if err != nil {
		return fmt.Errorf("error fetching guild channels: %v", err)
	}

	// Create a map of channel names to IDs for easy lookup
	channelMap := make(map[string]*bot.Channel)
	for _, channel := range allChannels {
		channelMap[strings.ToLower(channel.Name)] = channel
	}

	// Delete channels from categories
	for _, categoryConfig := range config.Categories {
		// Delete channels in this category first
		for _, channelConfig := range categoryConfig.Channels {
			channelName := strings.ToLower(channelConfig.Name)
			if channel, exists := channelMap[channelName]; exists {
				err = channelManager.DeleteChannel(channel.ID)
				if err != nil {
					logrus.Errorf("Error deleting channel %s: %v", channelConfig.Name, err)
				} else {
					deletedCount++
				}
			}
		}

		// Delete the category itself
		categoryName := strings.ToLower(categoryConfig.Name)
		if category, exists := channelMap[categoryName]; exists {
			err = channelManager.DeleteChannel(category.ID)
			if err != nil {
				logrus.Errorf("Error deleting category %s: %v", categoryConfig.Name, err)
			} else {
				deletedCount++
			}
		}
	}

	// Delete standalone channels
	for _, channelConfig := range config.StandaloneChannels {
		channelName := strings.ToLower(channelConfig.Name)
		if channel, exists := channelMap[channelName]; exists {
			err = channelManager.DeleteChannel(channel.ID)
			if err != nil {
				logrus.Errorf("Error deleting standalone channel %s: %v", channelConfig.Name, err)
			} else {
				deletedCount++
			}
		}
	}

	logrus.Infof("Deleted %d channels/categories for server type: %s", deletedCount, serverType)
	return nil
}
func (cm *ConfigManager) SetupServerChannels(session *bot.Session, guildID, serverType string) error {
	config, err := cm.GetServerConfig(serverType)
	if err != nil {
		return err
	}

	channelManager := NewChannelManager(session)

	// Create categories and their channels
	for _, categoryConfig := range config.Categories {
		// Create category
		category, err := channelManager.CreateCategory(guildID, categoryConfig.Name)
		if err != nil {
			logrus.Errorf("Error creating category %s: %v", categoryConfig.Name, err)
			continue
		}

		// Create channels in the category
		for _, channelConfig := range categoryConfig.Channels {
			err = cm.createChannelInCategory(channelManager, guildID, category.ID, channelConfig)
			if err != nil {
				logrus.Errorf("Error creating channel %s: %v", channelConfig.Name, err)
			}
		}
	}

	// Create standalone channels
	for _, channelConfig := range config.StandaloneChannels {
		err = cm.createStandaloneChannel(channelManager, guildID, channelConfig)
		if err != nil {
			logrus.Errorf("Error creating standalone channel %s: %v", channelConfig.Name, err)
		}
	}

	return nil
}

// createChannelInCategory creates a channel within a specific category
func (cm *ConfigManager) createChannelInCategory(channelManager *ChannelManager, guildID, categoryID string, config ChannelConfig) error {
	var channel *bot.Channel
	var err error

	switch strings.ToLower(config.Type) {
	case "text":
		channel, err = channelManager.CreateTextChannel(guildID, config.Name)
	case "voice":
		channel, err = channelManager.CreateVoiceChannel(guildID, config.Name)
	default:
		return fmt.Errorf("unknown channel type: %s", config.Type)
	}

	if err != nil {
		return err
	}

	// Move channel to category and set topic if provided
	editData := &bot.ChannelEdit{
		ParentID: categoryID,
	}

	if config.Topic != "" && strings.ToLower(config.Type) == "text" {
		editData.Topic = config.Topic
	}

	_, err = channelManager.ModifyChannel(channel.ID, editData)
	return err
}

// createStandaloneChannel creates a channel without a category
func (cm *ConfigManager) createStandaloneChannel(channelManager *ChannelManager, guildID string, config ChannelConfig) error {
	var channel *bot.Channel
	var err error

	switch strings.ToLower(config.Type) {
	case "text":
		channel, err = channelManager.CreateTextChannel(guildID, config.Name)
	case "voice":
		channel, err = channelManager.CreateVoiceChannel(guildID, config.Name)
	default:
		return fmt.Errorf("unknown channel type: %s", config.Type)
	}

	if err != nil {
		return err
	}

	// Set topic if provided for text channels
	if config.Topic != "" && strings.ToLower(config.Type) == "text" {
		editData := &bot.ChannelEdit{
			Topic: config.Topic,
		}
		_, err = channelManager.ModifyChannel(channel.ID, editData)
	}

	return err
}

// --- Configuration Commands ---

// DeleteServerCommand removes channels based on a predefined configuration
func DeleteServerCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &MessageBot{}

	if len(args) < 1 {
		mb.SendMessage(s, m.ChannelID, "Usage: `!gopteran deleteserver <type>`\nAvailable types: default, gaming")
		return
	}

	serverType := strings.ToLower(args[0])

	// Get guild ID
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
		return
	}

	// Load configuration
	configManager, err := NewConfigManager("channels.json")
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error loading configuration: %v", err))
		return
	}

	// Confirm before deletion
	mb.SendMessage(s, m.ChannelID, fmt.Sprintf("⚠️ **WARNING**: This will delete ALL channels from the '%s' configuration!\nThis action cannot be undone. Type `CONFIRM DELETE` to proceed.", serverType))

	// Note: In a real bot, you'd want to implement a confirmation system here
	// For now, let's add a safety check
	if len(args) < 2 || strings.ToUpper(strings.Join(args[1:], " ")) != "CONFIRM DELETE" {
		embed := mb.CreateEmbed("Deletion Cancelled 🛑",
			fmt.Sprintf("To delete channels, use: `!gopteran deleteserver %s CONFIRM DELETE`", serverType),
			0xff9900)
		mb.SendEmbed(s, m.ChannelID, embed)
		return
	}

	// Delete channels
	mb.SendMessage(s, m.ChannelID, fmt.Sprintf("🗑️ Deleting server channels from '%s' configuration...", serverType))

	err = configManager.DeleteServerChannels(s, channel.GuildID, serverType)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("❌ Error deleting server: %v", err))
		return
	}

	embed := mb.CreateEmbed("Server Cleanup Complete! ✅",
		fmt.Sprintf("Successfully deleted channels from '%s' configuration.", serverType),
		0xff0000)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// SetupServerCommand sets up channels based on a predefined configuration
func SetupServerCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &MessageBot{}

	if len(args) < 1 {
		mb.SendMessage(s, m.ChannelID, "Usage: `!gopteran setupserver <type>`\nAvailable types: default, gaming")
		return
	}

	serverType := strings.ToLower(args[0])

	// Get guild ID
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
		return
	}

	// Load configuration
	configManager, err := NewConfigManager("channels.json")
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error loading configuration: %v", err))
		return
	}

	// Setup channels
	mb.SendMessage(s, m.ChannelID, fmt.Sprintf("🚀 Setting up server with '%s' configuration...", serverType))

	err = configManager.SetupServerChannels(s, channel.GuildID, serverType)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("❌ Error setting up server: %v", err))
		return
	}

	embed := mb.CreateEmbed("Server Setup Complete! ✅",
		fmt.Sprintf("Successfully created channels using '%s' configuration.", serverType),
		0x00ff00)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// ListConfigsCommand lists available server configurations
func ListConfigsCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &MessageBot{}

	configManager, err := NewConfigManager("channels.json")
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error loading configuration: %v", err))
		return
	}

	serverTypes := configManager.ListServerTypes()
	typesList := strings.Join(serverTypes, "\n• ")

	embed := mb.CreateEmbed("Available Server Configurations 📋",
		fmt.Sprintf("• %s\n\nUse `!gopteran setupserver <type>` to create channels", typesList),
		0x0099ff)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// PreviewDeleteCommand shows what channels would be deleted
func PreviewDeleteCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &MessageBot{}

	if len(args) < 1 {
		mb.SendMessage(s, m.ChannelID, "Usage: `!gopteran previewdelete <type>`")
		return
	}

	serverType := strings.ToLower(args[0])

	// Get guild ID
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
		return
	}

	configManager, err := NewConfigManager("channels.json")
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error loading configuration: %v", err))
		return
	}

	config, err := configManager.GetServerConfig(serverType)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error: %v", err))
		return
	}

	// Get all guild channels
	channelManager := NewChannelManager(s)
	allChannels, err := channelManager.GetGuildChannels(channel.GuildID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error fetching channels: %v", err))
		return
	}

	// Create a map of channel names to channels for lookup
	channelMap := make(map[string]*bot.Channel)
	for _, ch := range allChannels {
		channelMap[strings.ToLower(ch.Name)] = ch
	}

	description := "**⚠️ The following channels will be DELETED:**\n\n"
	foundCount := 0

	// Check categories and their channels
	for _, categoryConfig := range config.Categories {
		categoryName := strings.ToLower(categoryConfig.Name)
		if category, exists := channelMap[categoryName]; exists {
			description += fmt.Sprintf("**📁 %s** (Category)\n", category.Name)
			foundCount++
		}

		for _, channelConfig := range categoryConfig.Channels {
			channelName := strings.ToLower(channelConfig.Name)
			if ch, exists := channelMap[channelName]; exists {
				icon := "#"
				if ch.Type == bot.ChannelTypeGuildVoice {
					icon = "🔊"
				}
				description += fmt.Sprintf("  %s %s\n", icon, ch.Name)
				foundCount++
			}
		}
		description += "\n"
	}

	// Check standalone channels
	if len(config.StandaloneChannels) > 0 {
		description += "**Standalone Channels:**\n"
		for _, channelConfig := range config.StandaloneChannels {
			channelName := strings.ToLower(channelConfig.Name)
			if ch, exists := channelMap[channelName]; exists {
				icon := "#"
				if ch.Type == bot.ChannelTypeGuildVoice {
					icon = "🔊"
				}
				description += fmt.Sprintf("%s %s\n", icon, ch.Name)
				foundCount++
			}
		}
	}

	if foundCount == 0 {
		description += "No matching channels found to delete."
	} else {
		description += fmt.Sprintf("\n**Total: %d channels/categories will be deleted**", foundCount)
		description += fmt.Sprintf("\n\nTo proceed: `!gopteran deleteserver %s CONFIRM DELETE`", serverType)
	}

	embed := mb.CreateEmbed(fmt.Sprintf("Delete Preview: %s Configuration 🗑️", serverType), description, 0xff4444)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// PreviewConfigCommand shows what channels would be created
func PreviewConfigCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &MessageBot{}

	if len(args) < 1 {
		mb.SendMessage(s, m.ChannelID, "Usage: `!gopteran previewconfig <type>`")
		return
	}

	serverType := strings.ToLower(args[0])

	configManager, err := NewConfigManager("channels.json")
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error loading configuration: %v", err))
		return
	}

	config, err := configManager.GetServerConfig(serverType)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error: %v", err))
		return
	}

	description := ""

	// List categories and channels
	for _, category := range config.Categories {
		description += fmt.Sprintf("**📁 %s**\n", category.Name)
		for _, ch := range category.Channels {
			icon := "#"
			if ch.Type == "voice" {
				icon = "🔊"
			}
			topicText := ""
			if ch.Topic != "" {
				topicText = fmt.Sprintf(" - %s", ch.Topic)
			}
			description += fmt.Sprintf("  %s %s%s\n", icon, ch.Name, topicText)
		}
		description += "\n"
	}

	// List standalone channels
	if len(config.StandaloneChannels) > 0 {
		description += "**Standalone Channels:**\n"
		for _, ch := range config.StandaloneChannels {
			icon := "#"
			if ch.Type == "voice" {
				icon = "🔊"
			}
			topicText := ""
			if ch.Topic != "" {
				topicText = fmt.Sprintf(" - %s", ch.Topic)
			}
			description += fmt.Sprintf("%s %s%s\n", icon, ch.Name, topicText)
		}
	}

	embed := mb.CreateEmbed(fmt.Sprintf("Preview: %s Configuration 👀", serverType), description, 0xffaa00)
	mb.SendEmbed(s, m.ChannelID, embed)
}
