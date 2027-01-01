package config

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
	Roles    RolesConfiguration    `yaml:"roles" mapstructure:"roles"`
}

// RoleConfig represents a single role configuration
type RoleConfig struct {
	Name        string   `yaml:"name" json:"name" mapstructure:"name"`
	Color       string   `yaml:"color" json:"color" mapstructure:"color"`
	Permissions []string `yaml:"permissions" json:"permissions" mapstructure:"permissions"`
	Hoist       bool     `yaml:"hoist" json:"hoist" mapstructure:"hoist"`
	Mentionable bool     `yaml:"mentionable" json:"mentionable" mapstructure:"mentionable"`
	Position    int      `yaml:"position" json:"position" mapstructure:"position"`
}

// RoleGroup represents a group of roles
type RoleGroup struct {
	AdminRoles   []RoleConfig `yaml:"admin_roles,omitempty" json:"admin_roles,omitempty" mapstructure:"admin_roles"`
	StaffRoles   []RoleConfig `yaml:"staff_roles,omitempty" json:"staff_roles,omitempty" mapstructure:"staff_roles"`
	MemberRoles  []RoleConfig `yaml:"member_roles,omitempty" json:"member_roles,omitempty" mapstructure:"member_roles"`
	SpecialRoles []RoleConfig `yaml:"special_roles,omitempty" json:"special_roles,omitempty" mapstructure:"special_roles"`
	GameRoles    []RoleConfig `yaml:"game_roles,omitempty" json:"game_roles,omitempty" mapstructure:"game_roles"`
}

// DevTeamsGroup represents GitHub/development team roles
type DevTeamsGroup struct {
	BackendTeams        []RoleConfig `yaml:"backend_teams,omitempty" json:"backend_teams,omitempty" mapstructure:"backend_teams"`
	FrontendTeams       []RoleConfig `yaml:"frontend_teams,omitempty" json:"frontend_teams,omitempty" mapstructure:"frontend_teams"`
	SecurityTeams       []RoleConfig `yaml:"security_teams,omitempty" json:"security_teams,omitempty" mapstructure:"security_teams"`
	QATeams             []RoleConfig `yaml:"qa_teams,omitempty" json:"qa_teams,omitempty" mapstructure:"qa_teams"`
	DevTeams            []RoleConfig `yaml:"dev_teams,omitempty" json:"dev_teams,omitempty" mapstructure:"dev_teams"`
	InfrastructureTeams []RoleConfig `yaml:"infrastructure_teams,omitempty" json:"infrastructure_teams,omitempty" mapstructure:"infrastructure_teams"`
	DocumentationTeams  []RoleConfig `yaml:"documentation_teams,omitempty" json:"documentation_teams,omitempty" mapstructure:"documentation_teams"`
	LeadershipTeams     []RoleConfig `yaml:"leadership_teams,omitempty" json:"leadership_teams,omitempty" mapstructure:"leadership_teams"`
}

// RolesConfiguration holds all server role configurations
type RolesConfiguration struct {
	DefaultRoles RoleGroup            `yaml:"default_roles" json:"default_roles" mapstructure:"default_roles"`
	GamingServer RoleGroup            `yaml:"gaming_server" json:"gaming_server" mapstructure:"gaming_server"`
	DevTeams     DevTeamsGroup        `yaml:"dev_teams" json:"dev_teams" mapstructure:"dev_teams"`
	CustomRoles  map[string]RoleGroup `yaml:"custom_roles,omitempty" json:"custom_roles,omitempty" mapstructure:"custom_roles"`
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
}

// NewConfigManager creates a new configuration manager
func NewConfigManager() (*ConfigManager, error) {
	cm := &ConfigManager{
		appConfig: &AppConfig{},
		viper:     viper.New(),
	}

	// Load configuration
	if err := cm.LoadConfig(); err != nil {
		return nil, err
	}

	return cm, nil
}

// NewConfigManagerForTesting creates a ConfigManager without validation - for testing only
func NewConfigManagerForTesting() (*ConfigManager, error) {
	cm := &ConfigManager{
		viper:     viper.New(),
		appConfig: &AppConfig{},
	}

	// Set default values
	cm.setDefaults()

	// Configure Viper for main config
	cm.viper.SetConfigName("config")
	cm.viper.SetConfigType("yaml")

	// Look for config file in multiple locations
	cm.viper.AddConfigPath(".")
	cm.viper.AddConfigPath("./configs")
	// Tests run from the package directory, so also look in the repo's configs dir
	cm.viper.AddConfigPath("../../configs")
	cm.viper.AddConfigPath("/etc/avis/")
	cm.viper.AddConfigPath("$HOME/.avis")

	// Enable reading from environment variables
	cm.viper.AutomaticEnv()
	cm.viper.SetEnvPrefix("AVIS")
	cm.viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// Read YAML config file (don't fail if not found)
	if err := cm.viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			logrus.Warn("No YAML config file found, using defaults and environment variables")
		} else {
			return nil, fmt.Errorf("error reading YAML config file: %w", err)
		}
	} else {
		logrus.Infof("Using YAML config file: %s", cm.viper.ConfigFileUsed())
	}

	// Unmarshal configuration
	if err := cm.viper.Unmarshal(cm.appConfig); err != nil {
		return nil, fmt.Errorf("error unmarshaling YAML config: %w", err)
	}

	// Skip validation for testing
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
	cm.viper.AddConfigPath("./configs")
	cm.viper.AddConfigPath("/etc/avis/")
	cm.viper.AddConfigPath("$HOME/.avis")

	// Enable reading from environment variables
	cm.viper.AutomaticEnv()
	cm.viper.SetEnvPrefix("AVIS")
	cm.viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// Read YAML config file
	if err := cm.viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			logrus.Warn("No YAML config file found, using defaults and environment variables")
		} else {
			return fmt.Errorf("error reading YAML config file: %w", err)
		}
	} else {
		logrus.Infof("Using YAML config file: %s", cm.viper.ConfigFileUsed())
	}

	// Unmarshal configuration
	if err := cm.viper.Unmarshal(cm.appConfig); err != nil {
		return fmt.Errorf("error unmarshaling YAML config: %w", err)
	}

	// Load roles configuration
	if err := cm.LoadRolesConfig(); err != nil {
		logrus.Warnf("Could not load roles configuration: %v", err)
		// Initialize with empty roles config instead of failing
		cm.appConfig.Servers.Roles = RolesConfiguration{}
	}

	// Validate configuration
	if err := cm.validateConfig(); err != nil {
		return fmt.Errorf("config validation failed: %w", err)
	}

	return nil
}

// LoadRolesConfig loads roles configuration from roles.json using Viper - public for testing
func (cm *ConfigManager) LoadRolesConfig() error {
	// Create a separate Viper instance for roles configuration
	rolesViper := viper.New()
	rolesViper.SetConfigName("roles")
	rolesViper.SetConfigType("json")

	// Look for roles.json in the same paths as main config
	rolesViper.AddConfigPath(".")
	rolesViper.AddConfigPath("./configs")
	rolesViper.AddConfigPath("../../configs") // For tests running from internal/ subdirectories
	rolesViper.AddConfigPath("/etc/avis/")
	rolesViper.AddConfigPath("$HOME/.avis")

	// Read roles config file
	if err := rolesViper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			return fmt.Errorf("roles.json file not found")
		}
		return fmt.Errorf("error reading roles config file: %w", err)
	}

	logrus.Infof("Using roles config file: %s", rolesViper.ConfigFileUsed())

	// Unmarshal roles configuration
	if err := rolesViper.Unmarshal(&cm.appConfig.Servers.Roles); err != nil {
		return fmt.Errorf("error unmarshaling roles config: %w", err)
	}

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

// GetServerConfig gets configuration for a specific server type
func (cm *ConfigManager) GetServerConfig(serverType string) (*ServerConfig, error) {
	switch strings.ToLower(serverType) {
	case "default", "":
		return &cm.appConfig.Servers.Channels.DefaultChannels, nil
	case "gaming":
		return &cm.appConfig.Servers.Channels.GamingServer, nil
	default:
		if config, exists := cm.appConfig.Servers.Channels.CustomServers[serverType]; exists {
			return &config, nil
		}
		return nil, fmt.Errorf("server type '%s' not found", serverType)
	}
}

// SaveConfig saves the current configuration to YAML
func (cm *ConfigManager) SaveConfig() error {
	// Save configuration back to YAML file
	if err := cm.viper.WriteConfig(); err != nil {
		return fmt.Errorf("error writing YAML config: %w", err)
	}

	logrus.Info("Saved configuration to YAML config file")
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
	for serverType := range cm.appConfig.Servers.Channels.CustomServers {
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

// === Role Configuration Methods ===

// GetRolesConfig returns the roles configuration
func (cm *ConfigManager) GetRolesConfig() *RolesConfiguration {
	return &cm.appConfig.Servers.Roles
}

// GetServerRoles gets role configuration for a specific server type
func (cm *ConfigManager) GetServerRoles(serverType string) (*RoleGroup, error) {
	switch strings.ToLower(serverType) {
	case "default", "":
		return &cm.appConfig.Servers.Roles.DefaultRoles, nil
	case "gaming":
		return &cm.appConfig.Servers.Roles.GamingServer, nil
	case "dev_teams", "devteams":
		// Convert dev teams to a role group format for compatibility
		return cm.convertDevTeamsToRoleGroup(), nil
	default:
		// Check custom roles
		if customRoles, exists := cm.appConfig.Servers.Roles.CustomRoles[serverType]; exists {
			return &customRoles, nil
		}
		return nil, fmt.Errorf("unknown server type: %s", serverType)
	}
}

// convertDevTeamsToRoleGroup converts DevTeamsGroup to RoleGroup for compatibility
func (cm *ConfigManager) convertDevTeamsToRoleGroup() *RoleGroup {
	devTeams := &cm.appConfig.Servers.Roles.DevTeams
	roleGroup := &RoleGroup{}

	// Combine all dev team types into different role categories
	roleGroup.AdminRoles = append(roleGroup.AdminRoles, devTeams.LeadershipTeams...)
	roleGroup.StaffRoles = append(roleGroup.StaffRoles, devTeams.SecurityTeams...)
	roleGroup.MemberRoles = append(roleGroup.MemberRoles, devTeams.DevTeams...)
	roleGroup.MemberRoles = append(roleGroup.MemberRoles, devTeams.BackendTeams...)
	roleGroup.MemberRoles = append(roleGroup.MemberRoles, devTeams.FrontendTeams...)
	roleGroup.MemberRoles = append(roleGroup.MemberRoles, devTeams.QATeams...)
	roleGroup.MemberRoles = append(roleGroup.MemberRoles, devTeams.InfrastructureTeams...)
	roleGroup.MemberRoles = append(roleGroup.MemberRoles, devTeams.DocumentationTeams...)

	return roleGroup
}

// GetAllRoles returns all roles from all categories for a server type
func (cm *ConfigManager) GetAllRoles(serverType string) ([]RoleConfig, error) {
	roleGroup, err := cm.GetServerRoles(serverType)
	if err != nil {
		return nil, err
	}

	var allRoles []RoleConfig
	allRoles = append(allRoles, roleGroup.AdminRoles...)
	allRoles = append(allRoles, roleGroup.StaffRoles...)
	allRoles = append(allRoles, roleGroup.MemberRoles...)
	allRoles = append(allRoles, roleGroup.SpecialRoles...)
	allRoles = append(allRoles, roleGroup.GameRoles...)

	return allRoles, nil
}

// GetConfigFileUsed returns the path of the config file that was loaded
func (cm *ConfigManager) GetConfigFileUsed() string {
	return cm.viper.ConfigFileUsed()
}
