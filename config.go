package main

import (
	"fmt"
	"strings"

	"github.com/fsnotify/fsnotify"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

// ChannelConfig represents a single channel configuration
type ChannelConfig struct {
	Name  string `yaml:"name" json:"name" mapstructure:"name"`
	Type  string `yaml:"type" json:"type" mapstructure:"type"`
	Topic string `yaml:"topic,omitempty" json:"topic,omitempty" mapstructure:"topic"`
}

// CategoryConfig represents a category with its channels
type CategoryConfig struct {
	Name     string          `yaml:"name" json:"name" mapstructure:"name"`
	Channels []ChannelConfig `yaml:"channels" json:"channels" mapstructure:"channels"`
}

// ServerConfig represents a complete server configuration
type ServerConfig struct {
	Categories         []CategoryConfig `yaml:"categories" json:"categories" mapstructure:"categories"`
	StandaloneChannels []ChannelConfig  `yaml:"standalone_channels,omitempty" json:"standalone_channels,omitempty" mapstructure:"standalone_channels"`
}

// ChannelsConfiguration holds all server configurations
type ChannelsConfiguration struct {
	DefaultChannels ServerConfig            `yaml:"default_channels" json:"default_channels" mapstructure:"default_channels"`
	GamingServer    ServerConfig            `yaml:"gaming_server" json:"gaming_server" mapstructure:"gaming_server"`
	CustomServers   map[string]ServerConfig `yaml:"custom_servers,omitempty" json:"custom_servers,omitempty" mapstructure:"custom_servers"`
}

// AppConfig represents the main application configuration
type AppConfig struct {
	// Bot configuration
	Bot BotConfig `yaml:"bot" mapstructure:"bot"`

	// Discord server configurations
	Servers ServerConfigs `yaml:"servers" mapstructure:"servers"`

	// Logging configuration
	Logging LoggingConfig `yaml:"logging" mapstructure:"logging"`
}

// BotConfig contains bot-specific settings
type BotConfig struct {
	Token  string `yaml:"token" mapstructure:"token"`
	Prefix string `yaml:"prefix" mapstructure:"prefix"`

	// Bot behavior settings
	ResponseDelay int  `yaml:"response_delay" mapstructure:"response_delay"`
	MaxRetries    int  `yaml:"max_retries" mapstructure:"max_retries"`
	Debug         bool `yaml:"debug" mapstructure:"debug"`
}

// ServerConfigs contains all server configuration types
type ServerConfigs struct {
	Channels ChannelsConfiguration `yaml:"channels" mapstructure:"channels"`
	Roles    interface{}           `yaml:"roles" mapstructure:"roles"` // Will be loaded from roles.json for now
}

// LoggingConfig contains logging configuration
type LoggingConfig struct {
	Level  string `yaml:"level" mapstructure:"level"`
	Format string `yaml:"format" mapstructure:"format"` // "text" or "json"
	File   string `yaml:"file,omitempty" mapstructure:"file"`
}

// ConfigManager handles application configuration using Viper
type ConfigManager struct {
	appConfig *AppConfig
	viper     *viper.Viper

	// Backward compatibility with existing channel config system
	channelConfig *ChannelsConfiguration
	configFile    string
}

// NewConfigManager creates a new configuration manager with backward compatibility
func NewConfigManager(configFile string) (*ConfigManager, error) {
	cm := &ConfigManager{
		appConfig:     &AppConfig{},
		viper:         viper.New(),
		channelConfig: &ChannelsConfiguration{},
		configFile:    configFile,
	}

	// Try to load new YAML config first, then fall back to old JSON system
	if err := cm.LoadConfig(); err != nil {
		return nil, err
	}

	return cm, nil
}

// LoadConfig loads configuration from YAML file with environment variable fallbacks
func (cm *ConfigManager) LoadConfig() error {
	// Set default values
	cm.setDefaults()

	// Configure Viper for main config
	cm.viper.SetConfigName("config")
	cm.viper.SetConfigType("yaml")

	// Look for config file in multiple locations
	cm.viper.AddConfigPath(".")
	cm.viper.AddConfigPath("./config")
	cm.viper.AddConfigPath("/etc/avis/")
	cm.viper.AddConfigPath("$HOME/.avis")

	// Enable reading from environment variables
	cm.viper.AutomaticEnv()
	cm.viper.SetEnvPrefix("AVIS")
	cm.viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// Try to read YAML config file
	yamlConfigFound := true
	if err := cm.viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			logrus.Warn("No YAML config file found, using defaults and environment variables")
			yamlConfigFound = false
		} else {
			return fmt.Errorf("error reading YAML config file: %w", err)
		}
	} else {
		logrus.Infof("Using YAML config file: %s", cm.viper.ConfigFileUsed())
	}

	// Unmarshal main configuration
	if yamlConfigFound {
		if err := cm.viper.Unmarshal(cm.appConfig); err != nil {
			return fmt.Errorf("error unmarshaling YAML config: %w", err)
		}
	}

	// Load channel configuration from YAML if available, otherwise fall back to JSON
	if yamlConfigFound && cm.viper.IsSet("servers.channels") {
		cm.channelConfig = &cm.appConfig.Servers.Channels
		logrus.Info("Using channel configuration from YAML config")
	} else {
		// Fall back to old JSON system for backward compatibility
		if err := cm.loadLegacyChannelConfig(); err != nil {
			return fmt.Errorf("failed to load legacy channel config: %w", err)
		}
	}

	// Validate configuration
	if err := cm.validateConfig(); err != nil {
		return fmt.Errorf("config validation failed: %w", err)
	}

	return nil
}

// loadLegacyChannelConfig loads channels from the old JSON file system
func (cm *ConfigManager) loadLegacyChannelConfig() error {
	// Use existing JSON loading logic for backward compatibility
	legacyViper := viper.New()
	legacyViper.SetConfigFile(cm.configFile)

	if err := legacyViper.ReadInConfig(); err != nil {
		return fmt.Errorf("error reading legacy channel config: %w", err)
	}

	if err := legacyViper.Unmarshal(cm.channelConfig); err != nil {
		return fmt.Errorf("error unmarshaling legacy channel config: %w", err)
	}

	logrus.Infof("Loaded legacy channel configuration from %s", cm.configFile)
	return nil
}

// setDefaults sets default configuration values
func (cm *ConfigManager) setDefaults() {
	// Bot defaults
	cm.viper.SetDefault("bot.prefix", "!avis")
	cm.viper.SetDefault("bot.response_delay", 0)
	cm.viper.SetDefault("bot.max_retries", 3)
	cm.viper.SetDefault("bot.debug", false)

	// Logging defaults
	cm.viper.SetDefault("logging.level", "info")
	cm.viper.SetDefault("logging.format", "text")
}

// validateConfig validates the loaded configuration
func (cm *ConfigManager) validateConfig() error {
	if cm.appConfig.Bot.Token == "" {
		return fmt.Errorf("bot token is required (set AVIS_BOT_TOKEN environment variable or bot.token in config)")
	}

	if cm.appConfig.Bot.Prefix == "" {
		return fmt.Errorf("bot prefix cannot be empty")
	}

	// Validate logging level
	validLevels := []string{"debug", "info", "warn", "error"}
	levelValid := false
	for _, level := range validLevels {
		if cm.appConfig.Logging.Level == level {
			levelValid = true
			break
		}
	}
	if !levelValid {
		return fmt.Errorf("invalid logging level: %s (must be one of: %s)",
			cm.appConfig.Logging.Level, strings.Join(validLevels, ", "))
	}

	return nil
}

// GetConfig returns the loaded app configuration
func (cm *ConfigManager) GetConfig() *AppConfig {
	return cm.appConfig
}

// GetBotToken returns the bot token
func (cm *ConfigManager) GetBotToken() string {
	return cm.appConfig.Bot.Token
}

// GetBotPrefix returns the bot prefix
func (cm *ConfigManager) GetBotPrefix() string {
	return cm.appConfig.Bot.Prefix
}

// GetServerConfig gets configuration for a specific server type (backward compatibility)
func (cm *ConfigManager) GetServerConfig(serverType string) (*ServerConfig, error) {
	switch strings.ToLower(serverType) {
	case "default", "":
		return &cm.channelConfig.DefaultChannels, nil
	case "gaming":
		return &cm.channelConfig.GamingServer, nil
	default:
		if config, exists := cm.channelConfig.CustomServers[serverType]; exists {
			return &config, nil
		}
		return nil, fmt.Errorf("server type '%s' not found", serverType)
	}
}

// SaveConfig saves the current configuration (legacy JSON support)
func (cm *ConfigManager) SaveConfig() error {
	// Save using legacy system for now
	legacyViper := viper.New()
	legacyViper.SetConfigFile(cm.configFile)
	legacyViper.SetConfigType("json")

	// Convert to map for JSON output
	configMap := map[string]interface{}{
		"default_channels": cm.channelConfig.DefaultChannels,
		"gaming_server":    cm.channelConfig.GamingServer,
	}
	if cm.channelConfig.CustomServers != nil && len(cm.channelConfig.CustomServers) > 0 {
		configMap["custom_servers"] = cm.channelConfig.CustomServers
	}

	for key, value := range configMap {
		legacyViper.Set(key, value)
	}

	if err := legacyViper.WriteConfig(); err != nil {
		return fmt.Errorf("error writing legacy config: %w", err)
	}

	logrus.Infof("Saved channel configuration to %s", cm.configFile)
	return nil
}

// WatchConfig enables configuration file watching for hot reload with non-blocking reloading
func (cm *ConfigManager) WatchConfig() {
	cm.viper.WatchConfig()
	cm.viper.OnConfigChange(func(e fsnotify.Event) {
		// Process config changes in a separate goroutine to avoid blocking
		go func() {
			logrus.Infof("Config file changed: %s, reloading...", e.Name)
			if err := cm.viper.Unmarshal(cm.appConfig); err != nil {
				logrus.Errorf("Error reloading config: %v", err)
			} else {
				logrus.Info("Configuration reloaded successfully")
			}
		}()
	})
}

// Legacy methods for backward compatibility

// CreateChannel creates a new channel in the specified server configuration
func (cm *ConfigManager) CreateChannel(serverType string, categoryName string, channel ChannelConfig) error {
	serverConfig, err := cm.GetServerConfig(serverType)
	if err != nil {
		return err
	}

	// If category is empty, add as standalone channel
	if categoryName == "" {
		serverConfig.StandaloneChannels = append(serverConfig.StandaloneChannels, channel)
		return cm.SaveConfig()
	}

	// Find existing category or create new one
	for i, category := range serverConfig.Categories {
		if strings.EqualFold(category.Name, categoryName) {
			serverConfig.Categories[i].Channels = append(serverConfig.Categories[i].Channels, channel)
			return cm.SaveConfig()
		}
	}

	// Category doesn't exist, create it
	newCategory := CategoryConfig{
		Name:     categoryName,
		Channels: []ChannelConfig{channel},
	}
	serverConfig.Categories = append(serverConfig.Categories, newCategory)
	return cm.SaveConfig()
}

// DeleteChannel removes a channel from the configuration
func (cm *ConfigManager) DeleteChannel(serverType string, channelName string) error {
	serverConfig, err := cm.GetServerConfig(serverType)
	if err != nil {
		return err
	}

	// Check standalone channels first
	for i, channel := range serverConfig.StandaloneChannels {
		if strings.EqualFold(channel.Name, channelName) {
			serverConfig.StandaloneChannels = append(
				serverConfig.StandaloneChannels[:i],
				serverConfig.StandaloneChannels[i+1:]...)
			return cm.SaveConfig()
		}
	}

	// Check channels within categories
	for catIndex, category := range serverConfig.Categories {
		for chanIndex, channel := range category.Channels {
			if strings.EqualFold(channel.Name, channelName) {
				serverConfig.Categories[catIndex].Channels = append(
					serverConfig.Categories[catIndex].Channels[:chanIndex],
					serverConfig.Categories[catIndex].Channels[chanIndex+1:]...)

				// Remove empty categories
				if len(serverConfig.Categories[catIndex].Channels) == 0 {
					serverConfig.Categories = append(
						serverConfig.Categories[:catIndex],
						serverConfig.Categories[catIndex+1:]...)
				}
				return cm.SaveConfig()
			}
		}
	}

	return fmt.Errorf("channel '%s' not found in server type '%s'", channelName, serverType)
}

// GetAllChannels returns all channels from all categories and standalone channels
func (cm *ConfigManager) GetAllChannels(serverType string) ([]ChannelConfig, error) {
	serverConfig, err := cm.GetServerConfig(serverType)
	if err != nil {
		return nil, err
	}

	var allChannels []ChannelConfig

	// Add standalone channels
	allChannels = append(allChannels, serverConfig.StandaloneChannels...)

	// Add channels from categories
	for _, category := range serverConfig.Categories {
		allChannels = append(allChannels, category.Channels...)
	}

	return allChannels, nil
}

// GetChannelsByType returns channels filtered by type
func (cm *ConfigManager) GetChannelsByType(serverType string, channelType string) ([]ChannelConfig, error) {
	allChannels, err := cm.GetAllChannels(serverType)
	if err != nil {
		return nil, err
	}

	var filteredChannels []ChannelConfig
	for _, channel := range allChannels {
		if strings.EqualFold(channel.Type, channelType) {
			filteredChannels = append(filteredChannels, channel)
		}
	}

	return filteredChannels, nil
}

// ListAvailableServerTypes returns all available server configuration types
func (cm *ConfigManager) ListAvailableServerTypes() []string {
	types := []string{"default", "gaming"}

	// Add custom server types
	for serverType := range cm.channelConfig.CustomServers {
		types = append(types, serverType)
	}

	return types
}

// ChannelExists checks if a channel exists in the configuration
func (cm *ConfigManager) ChannelExists(serverType string, channelName string) bool {
	allChannels, err := cm.GetAllChannels(serverType)
	if err != nil {
		return false
	}

	for _, channel := range allChannels {
		if strings.EqualFold(channel.Name, channelName) {
			return true
		}
	}

	return false
}

// BulkCreateChannels creates multiple channels at once
func (cm *ConfigManager) BulkCreateChannels(serverType string, channels []struct {
	Category string
	Channel  ChannelConfig
}) error {
	for _, item := range channels {
		err := cm.CreateChannel(serverType, item.Category, item.Channel)
		if err != nil {
			return fmt.Errorf("failed to create channel '%s': %w", item.Channel.Name, err)
		}
	}
	return nil
}

// BulkDeleteChannels deletes multiple channels at once
func (cm *ConfigManager) BulkDeleteChannels(serverType string, channelNames []string) error {
	for _, channelName := range channelNames {
		err := cm.DeleteChannel(serverType, channelName)
		if err != nil {
			return fmt.Errorf("failed to delete channel '%s': %w", channelName, err)
		}
	}
	return nil
}
