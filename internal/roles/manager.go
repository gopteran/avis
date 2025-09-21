package roles

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	bot "github.com/bwmarrin/discordgo"
	"github.com/gopteran2/avis/internal/config"
	"github.com/gopteran2/avis/internal/messages"
	"github.com/sirupsen/logrus"
)

// RegisterCommands registers all role commands with the message bot
func RegisterCommands(messageBot *messages.MessageBot) {
	messageBot.RegisterCommand("role-create", CreateRoleCommand)
	messageBot.RegisterCommand("role-delete", DeleteRoleCommand)
	messageBot.RegisterCommand("roles", ListRolesCommand)
	messageBot.RegisterCommand("role-add", AssignRoleCommand)
	messageBot.RegisterCommand("role-remove", RemoveRoleCommand)
	messageBot.RegisterCommand("role-setup", SetupRolesCommand)
	messageBot.RegisterCommand("role-cleanup", DeleteRolesCommand)
	logrus.Info("Registered role management commands")
}

// RoleConfig represents a single role configuration
type RoleConfig struct {
	Name        string   `json:"name"`
	Color       string   `json:"color"`
	Permissions []string `json:"permissions"`
	Hoist       bool     `json:"hoist"`
	Mentionable bool     `json:"mentionable"`
	Position    int      `json:"position"`
}

// RoleGroup represents a group of roles
type RoleGroup struct {
	AdminRoles   []RoleConfig `json:"admin_roles,omitempty"`
	StaffRoles   []RoleConfig `json:"staff_roles,omitempty"`
	MemberRoles  []RoleConfig `json:"member_roles,omitempty"`
	SpecialRoles []RoleConfig `json:"special_roles,omitempty"`
	GameRoles    []RoleConfig `json:"game_roles,omitempty"`
}

// DevTeamsGroup represents GitHub/development team roles
type DevTeamsGroup struct {
	BackendTeams        []RoleConfig `json:"backend_teams,omitempty"`
	FrontendTeams       []RoleConfig `json:"frontend_teams,omitempty"`
	SecurityTeams       []RoleConfig `json:"security_teams,omitempty"`
	QATeams             []RoleConfig `json:"qa_teams,omitempty"`
	DevTeams            []RoleConfig `json:"dev_teams,omitempty"`
	InfrastructureTeams []RoleConfig `json:"infrastructure_teams,omitempty"`
	DocumentationTeams  []RoleConfig `json:"documentation_teams,omitempty"`
	LeadershipTeams     []RoleConfig `json:"leadership_teams,omitempty"`
}

// RolesConfiguration holds all server role configurations
type RolesConfiguration struct {
	DefaultRoles  RoleGroup            `json:"default_roles"`
	GamingServer  RoleGroup            `json:"gaming_server"`
	DevTeams      DevTeamsGroup        `json:"dev_teams"`
	CustomServers map[string]RoleGroup `json:"custom_servers,omitempty"`
}

// RoleManager handles Discord role operations
type RoleManager struct {
	session *bot.Session
}

// NewRoleManager creates a new RoleManager instance
func NewRoleManager(session *bot.Session) *RoleManager {
	return &RoleManager{
		session: session,
	}
}

// GetGuildRoles returns all roles in a guild
func (rm *RoleManager) GetGuildRoles(guildID string) ([]*bot.Role, error) {
	roles, err := rm.session.GuildRoles(guildID)
	if err != nil {
		logrus.Errorf("Error fetching guild roles: %v", err)
		return nil, err
	}
	return roles, nil
}

// FindRoleByName finds a role by name (case-insensitive)
func (rm *RoleManager) FindRoleByName(guildID, name string) (*bot.Role, error) {
	roles, err := rm.GetGuildRoles(guildID)
	if err != nil {
		return nil, err
	}

	for _, role := range roles {
		if strings.EqualFold(role.Name, name) {
			return role, nil
		}
	}
	return nil, fmt.Errorf("role '%s' not found", name)
}

// CreateRole creates a new role with specified properties
func (rm *RoleManager) CreateRole(guildID string, config RoleConfig) (*bot.Role, error) {
	permissions := rm.calculatePermissions(config.Permissions)
	color := rm.parseColor(config.Color)

	roleData := &bot.RoleParams{
		Name:        config.Name,
		Color:       &color,
		Hoist:       &config.Hoist,
		Permissions: &permissions,
		Mentionable: &config.Mentionable,
	}

	role, err := rm.session.GuildRoleCreate(guildID, roleData)
	if err != nil {
		logrus.Errorf("Error creating role %s: %v", config.Name, err)
		return nil, err
	}

	logrus.Infof("Created role: %s", role.Name)
	return role, nil
}

// DeleteRole deletes a role by ID
func (rm *RoleManager) DeleteRole(guildID, roleID string) error {
	err := rm.session.GuildRoleDelete(guildID, roleID)
	if err != nil {
		logrus.Errorf("Error deleting role: %v", err)
		return err
	}
	logrus.Infof("Deleted role with ID: %s", roleID)
	return nil
}

// ModifyRole modifies an existing role
func (rm *RoleManager) ModifyRole(guildID, roleID string, config RoleConfig) (*bot.Role, error) {
	permissions := rm.calculatePermissions(config.Permissions)
	color := rm.parseColor(config.Color)

	roleData := &bot.RoleParams{
		Name:        config.Name,
		Color:       &color,
		Hoist:       &config.Hoist,
		Permissions: &permissions,
		Mentionable: &config.Mentionable,
	}

	role, err := rm.session.GuildRoleEdit(guildID, roleID, roleData)
	if err != nil {
		logrus.Errorf("Error modifying role: %v", err)
		return nil, err
	}

	logrus.Infof("Modified role: %s", role.Name)
	return role, nil
}

// AssignRole assigns a role to a user
func (rm *RoleManager) AssignRole(guildID, userID, roleID string) error {
	err := rm.session.GuildMemberRoleAdd(guildID, userID, roleID)
	if err != nil {
		logrus.Errorf("Error assigning role: %v", err)
		return err
	}
	logrus.Infof("Assigned role %s to user %s", roleID, userID)
	return nil
}

// RemoveRole removes a role from a user
func (rm *RoleManager) RemoveRole(guildID, userID, roleID string) error {
	err := rm.session.GuildMemberRoleRemove(guildID, userID, roleID)
	if err != nil {
		logrus.Errorf("Error removing role: %v", err)
		return err
	}
	logrus.Infof("Removed role %s from user %s", roleID, userID)
	return nil
}

// Helper function to calculate permissions from string array
func (rm *RoleManager) calculatePermissions(permissions []string) int64 {
	var totalPermissions int64 = 0

	permissionMap := map[string]int64{
		"CREATE_INSTANT_INVITE": 0x00000001,
		"KICK_MEMBERS":          0x00000002,
		"BAN_MEMBERS":           0x00000004,
		"ADMINISTRATOR":         0x00000008,
		"MANAGE_CHANNELS":       0x00000010,
		"MANAGE_GUILD":          0x00000020,
		"ADD_REACTIONS":         0x00000040,
		"VIEW_AUDIT_LOG":        0x00000080,
		"PRIORITY_SPEAKER":      0x00000100,
		"STREAM":                0x00000200,
		"VIEW_CHANNEL":          0x00000400,
		"SEND_MESSAGES":         0x00000800,
		"SEND_TTS_MESSAGES":     0x00001000,
		"MANAGE_MESSAGES":       0x00002000,
		"EMBED_LINKS":           0x00004000,
		"ATTACH_FILES":          0x00008000,
		"READ_MESSAGE_HISTORY":  0x00010000,
		"MENTION_EVERYONE":      0x00020000,
		"USE_EXTERNAL_EMOJIS":   0x00040000,
		"VIEW_GUILD_INSIGHTS":   0x00080000,
		"CONNECT":               0x00100000,
		"SPEAK":                 0x00200000,
		"MUTE_MEMBERS":          0x00400000,
		"DEAFEN_MEMBERS":        0x00800000,
		"MOVE_MEMBERS":          0x01000000,
		"USE_VAD":               0x02000000,
		"CHANGE_NICKNAME":       0x04000000,
		"MANAGE_NICKNAMES":      0x08000000,
		"MANAGE_ROLES":          0x10000000,
		"MANAGE_WEBHOOKS":       0x20000000,
		"MANAGE_EMOJIS":         0x40000000,
	}

	for _, perm := range permissions {
		if value, exists := permissionMap[strings.ToUpper(perm)]; exists {
			totalPermissions |= value
		}
	}

	return totalPermissions
}

// Helper function to parse color from hex string
func (rm *RoleManager) parseColor(colorStr string) int {
	// Remove # if present
	colorStr = strings.TrimPrefix(colorStr, "#")

	// Convert hex to int
	if color, err := strconv.ParseInt(colorStr, 16, 32); err == nil {
		return int(color)
	}

	// Default to a neutral color if parsing fails
	return 0x99AAB5
}

// --- Role Configuration Management ---

// RoleConfigManager handles role configuration
type RoleConfigManager struct {
	config     *RolesConfiguration
	configFile string
}

// NewRoleConfigManager creates a new RoleConfigManager
func NewRoleConfigManager(configFile string) (*RoleConfigManager, error) {
	rcm := &RoleConfigManager{
		configFile: configFile,
	}

	err := rcm.LoadConfig()
	if err != nil {
		return nil, err
	}

	return rcm, nil
}

// LoadConfig loads the role configuration from JSON file
func (rcm *RoleConfigManager) LoadConfig() error {
	data, err := os.ReadFile(rcm.configFile)
	if err != nil {
		return fmt.Errorf("error reading role config file: %v", err)
	}

	err = json.Unmarshal(data, &rcm.config)
	if err != nil {
		return fmt.Errorf("error parsing role config file: %v", err)
	}

	logrus.Infof("Loaded role configuration from %s", rcm.configFile)
	return nil
}

// GetServerRoles gets role configuration for a specific server type
func (rcm *RoleConfigManager) GetServerRoles(serverType string) (*RoleGroup, error) {
	switch strings.ToLower(serverType) {
	case "default", "":
		return &rcm.config.DefaultRoles, nil
	case "gaming":
		return &rcm.config.GamingServer, nil
	case "dev_teams", "devteams":
		// Convert dev teams to a role group format for compatibility
		return rcm.convertDevTeamsToRoleGroup(), nil
	default:
		if roles, exists := rcm.config.CustomServers[serverType]; exists {
			return &roles, nil
		}
		return nil, fmt.Errorf("server type '%s' not found", serverType)
	}
}

// SetupServerRoles creates all roles for a server type with concurrent processing and timeout
func (rcm *RoleConfigManager) SetupServerRoles(session *bot.Session, guildID, serverType string) error {
	// Add timeout context for the entire operation
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	roleGroup, err := rcm.GetServerRoles(serverType)
	if err != nil {
		return err
	}

	roleManager := NewRoleManager(session)

	// Collect all roles to create
	var allRoles []RoleConfig
	allRoleGroups := [][]RoleConfig{
		roleGroup.AdminRoles,
		roleGroup.StaffRoles,
		roleGroup.MemberRoles,
		roleGroup.SpecialRoles,
		roleGroup.GameRoles,
	}

	for _, roles := range allRoleGroups {
		allRoles = append(allRoles, roles...)
	}

	if len(allRoles) == 0 {
		logrus.Info("No roles to create")
		return nil
	}

	// Create with controlled concurrency (respect Discord rate limits)
	const maxConcurrent = 3
	semaphore := make(chan struct{}, maxConcurrent)
	errorChan := make(chan error, len(allRoles))
	var wg sync.WaitGroup

	logrus.Infof("Creating %d roles with up to %d concurrent operations", len(allRoles), maxConcurrent)

	for _, roleConfig := range allRoles {
		wg.Add(1)
		go func(config RoleConfig) {
			defer wg.Done()

			// Check if context is cancelled
			select {
			case <-ctx.Done():
				logrus.Warnf("Role creation cancelled due to timeout: %s", config.Name)
				errorChan <- fmt.Errorf("role creation timed out: %s", config.Name)
				return
			default:
				// Continue with role creation
			}

			semaphore <- struct{}{}        // Acquire semaphore
			defer func() { <-semaphore }() // Release semaphore

			logrus.Debugf("Creating role: %s", config.Name)
			_, err := roleManager.CreateRole(guildID, config)
			if err != nil {
				logrus.Errorf("Error creating role %s: %v", config.Name, err)
				errorChan <- fmt.Errorf("failed to create role %s: %w", config.Name, err)
			} else {
				logrus.Infof("Successfully created role: %s", config.Name)
				errorChan <- nil
			}
		}(roleConfig)
	}

	// Wait for all goroutines to complete or timeout
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// All goroutines completed normally
		close(errorChan)
	case <-ctx.Done():
		// Timeout occurred
		logrus.Error("Role creation operation timed out")
		close(errorChan)
		return fmt.Errorf("role creation operation timed out after 5 minutes")
	}

	// Collect any errors
	var createErrors []error
	for err := range errorChan {
		if err != nil {
			createErrors = append(createErrors, err)
		}
	}

	if len(createErrors) > 0 {
		logrus.Errorf("Role creation completed with %d errors out of %d roles", len(createErrors), len(allRoles))
		// Don't return error immediately - log all errors but continue
		for _, err := range createErrors {
			logrus.Error(err)
		}
		return fmt.Errorf("encountered %d role creation errors (check logs for details)", len(createErrors))
	}

	logrus.Infof("Successfully created all %d roles for server type: %s", len(allRoles), serverType)
	return nil
}

// DeleteServerRoles removes all roles for a server type with concurrent processing and timeout
func (rcm *RoleConfigManager) DeleteServerRoles(session *bot.Session, guildID, serverType string) error {
	// Add timeout context for the entire operation
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	roleGroup, err := rcm.GetServerRoles(serverType)
	if err != nil {
		return err
	}

	roleManager := NewRoleManager(session)

	// Get all guild roles
	guildRoles, err := roleManager.GetGuildRoles(guildID)
	if err != nil {
		return err
	}

	// Create a map for easy lookup
	roleMap := make(map[string]*bot.Role)
	for _, role := range guildRoles {
		roleMap[strings.ToLower(role.Name)] = role
	}

	// Collect all roles to delete
	var rolesToDelete []struct {
		Config RoleConfig
		Role   *bot.Role
	}

	allRoleGroups := [][]RoleConfig{
		roleGroup.AdminRoles,
		roleGroup.StaffRoles,
		roleGroup.MemberRoles,
		roleGroup.SpecialRoles,
		roleGroup.GameRoles,
	}

	for _, roles := range allRoleGroups {
		for _, roleConfig := range roles {
			roleName := strings.ToLower(roleConfig.Name)
			if role, exists := roleMap[roleName]; exists {
				rolesToDelete = append(rolesToDelete, struct {
					Config RoleConfig
					Role   *bot.Role
				}{roleConfig, role})
			}
		}
	}

	if len(rolesToDelete) == 0 {
		logrus.Info("No roles found to delete")
		return nil
	}

	// Delete with controlled concurrency
	const maxConcurrent = 3
	semaphore := make(chan struct{}, maxConcurrent)
	errorChan := make(chan error, len(rolesToDelete))
	successChan := make(chan string, len(rolesToDelete))
	var wg sync.WaitGroup

	logrus.Infof("Deleting %d roles with up to %d concurrent operations", len(rolesToDelete), maxConcurrent)

	for _, roleItem := range rolesToDelete {
		wg.Add(1)
		go func(config RoleConfig, role *bot.Role) {
			defer wg.Done()

			// Check if context is cancelled
			select {
			case <-ctx.Done():
				logrus.Warnf("Role deletion cancelled due to timeout: %s", config.Name)
				errorChan <- fmt.Errorf("role deletion timed out: %s", config.Name)
				return
			default:
				// Continue with role deletion
			}

			semaphore <- struct{}{}        // Acquire semaphore
			defer func() { <-semaphore }() // Release semaphore

			logrus.Debugf("Deleting role: %s (ID: %s)", config.Name, role.ID)
			err := roleManager.DeleteRole(guildID, role.ID)
			if err != nil {
				logrus.Errorf("Error deleting role %s: %v", config.Name, err)
				errorChan <- fmt.Errorf("failed to delete role %s: %w", config.Name, err)
			} else {
				logrus.Infof("Successfully deleted role: %s", config.Name)
				successChan <- config.Name
				errorChan <- nil
			}
		}(roleItem.Config, roleItem.Role)
	}

	// Wait for all goroutines to complete or timeout
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// All goroutines completed normally
		close(errorChan)
		close(successChan)
	case <-ctx.Done():
		// Timeout occurred
		logrus.Error("Role deletion operation timed out")
		close(errorChan)
		close(successChan)
		return fmt.Errorf("role deletion operation timed out after 3 minutes")
	}

	// Collect results
	var deleteErrors []error
	deletedCount := 0
	for err := range errorChan {
		if err != nil {
			deleteErrors = append(deleteErrors, err)
		} else {
			deletedCount++
		}
	}

	// Drain success channel (just for counting)
	for range successChan {
		// Already counted in deletedCount above
	}

	if len(deleteErrors) > 0 {
		logrus.Errorf("Role deletion completed with %d errors out of %d roles", len(deleteErrors), len(rolesToDelete))
		for _, err := range deleteErrors {
			logrus.Error(err)
		}
		// Still log success count
		logrus.Infof("Successfully deleted %d roles for server type: %s", deletedCount, serverType)
		return fmt.Errorf("encountered %d role deletion errors (check logs for details)", len(deleteErrors))
	}

	logrus.Infof("Successfully deleted all %d roles for server type: %s", deletedCount, serverType)
	return nil
}

// --- Role Management Commands ---

// CreateRoleCommand handles the create role command
func CreateRoleCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &messages.MessageBot{}

	if len(args) < 1 {
		mb.SendMessage(s, m.ChannelID, "Usage: `!gopteran createrole <name> [color] [permissions...]`")
		return
	}

	// Get guild ID
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
		return
	}

	roleManager := NewRoleManager(s)
	roleName := args[0]

	// Parse optional color (default to blue)
	color := "#0099ff"
	if len(args) > 1 {
		color = args[1]
	}

	// Parse permissions (rest of args)
	permissions := []string{"VIEW_CHANNEL", "SEND_MESSAGES"}
	if len(args) > 2 {
		permissions = args[2:]
	}

	config := RoleConfig{
		Name:        roleName,
		Color:       color,
		Permissions: permissions,
		Hoist:       false,
		Mentionable: true,
		Position:    1,
	}

	role, err := roleManager.CreateRole(channel.GuildID, config)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error creating role: %v", err))
		return
	}

	embed := mb.CreateEmbed("Role Created! ✅",
		fmt.Sprintf("**Name:** %s\n**Color:** %s\n**ID:** %s", role.Name, color, role.ID),
		roleManager.parseColor(color))
	mb.SendEmbed(s, m.ChannelID, embed)
}

// DeleteRoleCommand handles the delete role command
func DeleteRoleCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &messages.MessageBot{}

	if len(args) < 1 {
		mb.SendMessage(s, m.ChannelID, "Usage: `!gopteran deleterole <role-name>`")
		return
	}

	// Get guild ID
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
		return
	}

	roleManager := NewRoleManager(s)
	roleName := strings.Join(args, " ")

	role, err := roleManager.FindRoleByName(channel.GuildID, roleName)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Role '%s' not found.", roleName))
		return
	}

	err = roleManager.DeleteRole(channel.GuildID, role.ID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error deleting role: %v", err))
		return
	}

	embed := mb.CreateEmbed("Role Deleted! 🗑️",
		fmt.Sprintf("**Name:** %s", role.Name), 0xff0000)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// ListRolesCommand lists all roles in the guild
func ListRolesCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &messages.MessageBot{}

	// Get guild ID
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
		return
	}

	roleManager := NewRoleManager(s)
	roles, err := roleManager.GetGuildRoles(channel.GuildID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error fetching roles: %v", err))
		return
	}

	var description strings.Builder
	description.WriteString("**Server Roles:**\n")

	for _, role := range roles {
		if role.Name != "@everyone" {
			description.WriteString(fmt.Sprintf("<@&%s> - `%s`\n", role.ID, role.ID))
		}
	}

	embed := mb.CreateEmbed("Server Roles 📋", description.String(), 0x0099ff)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// AssignRoleCommand assigns a role to a user
func AssignRoleCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &messages.MessageBot{}

	if len(args) < 2 {
		mb.SendMessage(s, m.ChannelID, "Usage: `!gopteran assignrole <user> <role-name>`")
		return
	}

	// Get guild ID
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
		return
	}

	// Parse user mention or ID
	userID := strings.Trim(args[0], "<@!>")
	roleName := strings.Join(args[1:], " ")

	roleManager := NewRoleManager(s)
	role, err := roleManager.FindRoleByName(channel.GuildID, roleName)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Role '%s' not found.", roleName))
		return
	}

	err = roleManager.AssignRole(channel.GuildID, userID, role.ID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error assigning role: %v", err))
		return
	}

	embed := mb.CreateEmbed("Role Assigned! ✅",
		fmt.Sprintf("Assigned **%s** to <@%s>", role.Name, userID), 0x00ff00)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// RemoveRoleCommand removes a role from a user
func RemoveRoleCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &messages.MessageBot{}

	if len(args) < 2 {
		mb.SendMessage(s, m.ChannelID, "Usage: `!gopteran removerole <user> <role-name>`")
		return
	}

	// Get guild ID
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
		return
	}

	// Parse user mention or ID
	userID := strings.Trim(args[0], "<@!>")
	roleName := strings.Join(args[1:], " ")

	roleManager := NewRoleManager(s)
	role, err := roleManager.FindRoleByName(channel.GuildID, roleName)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Role '%s' not found.", roleName))
		return
	}

	err = roleManager.RemoveRole(channel.GuildID, userID, role.ID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error removing role: %v", err))
		return
	}

	embed := mb.CreateEmbed("Role Removed! ✅",
		fmt.Sprintf("Removed **%s** from <@%s>", role.Name, userID), 0xffaa00)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// SetupRolesCommand sets up roles based on configuration
func SetupRolesCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &messages.MessageBot{}

	if len(args) < 1 {
		mb.SendMessage(s, m.ChannelID, "Usage: `!gopteran setuproles <type>`\nAvailable types: default, gaming")
		return
	}

	serverType := strings.ToLower(args[0])

	// Get guild ID
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
		return
	}

	// Load unified configuration manager that uses Viper for both YAML and JSON
	mainConfigManager, err := config.NewConfigManager()
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error loading configuration: %v", err))
		return
	}

	// For now, we'll still use the legacy RoleConfigManager but show how Viper could be used
	// In the future, we could eliminate this by moving all role logic into the ConfigManager
	legacyConfigManager, err := NewRoleConfigManager("configs/roles.json")
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error loading role configuration: %v", err))
		return
	}

	// Setup roles
	mb.SendMessage(s, m.ChannelID, fmt.Sprintf("🚀 Setting up roles with '%s' configuration...", serverType))
	logrus.Infof("Using Viper-based config manager (main config loaded from: %s)", mainConfigManager.GetConfigFileUsed())

	err = legacyConfigManager.SetupServerRoles(s, channel.GuildID, serverType)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("❌ Error setting up roles: %v", err))
		return
	}

	embed := mb.CreateEmbed("Role Setup Complete! ✅",
		fmt.Sprintf("Successfully created roles using '%s' configuration.", serverType),
		0x00ff00)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// DeleteRolesCommand removes roles based on configuration
func DeleteRolesCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &messages.MessageBot{}

	if len(args) < 1 {
		mb.SendMessage(s, m.ChannelID, "Usage: `!gopteran deleteroles <type>`\nAvailable types: default, gaming")
		return
	}

	serverType := strings.ToLower(args[0])

	// Require confirmation
	if len(args) < 2 || strings.ToUpper(strings.Join(args[1:], " ")) != "CONFIRM DELETE" {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("⚠️ **WARNING**: This will delete ALL roles from the '%s' configuration!\nTo proceed: `!gopteran deleteroles %s CONFIRM DELETE`", serverType, serverType))
		return
	}

	// Get guild ID
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
		return
	}

	// Load unified configuration manager that uses Viper
	mainConfigManager, err := config.NewConfigManager()
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error loading configuration: %v", err))
		return
	}

	// For now, we'll still use the legacy RoleConfigManager but show Viper integration
	legacyConfigManager, err := NewRoleConfigManager("configs/roles.json")
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error loading role configuration: %v", err))
		return
	}

	// Delete roles
	mb.SendMessage(s, m.ChannelID, fmt.Sprintf("🗑️ Deleting roles from '%s' configuration...", serverType))
	logrus.Infof("Using Viper-based config manager (main config loaded from: %s)", mainConfigManager.GetConfigFileUsed())

	err = legacyConfigManager.DeleteServerRoles(s, channel.GuildID, serverType)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("❌ Error deleting roles: %v", err))
		return
	}

	embed := mb.CreateEmbed("Role Cleanup Complete! ✅",
		fmt.Sprintf("Successfully deleted roles from '%s' configuration.", serverType),
		0xff0000)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// convertDevTeamsToRoleGroup converts DevTeamsGroup to RoleGroup format for compatibility
func (rcm *RoleConfigManager) convertDevTeamsToRoleGroup() *RoleGroup {
	roleGroup := &RoleGroup{}

	// Combine all dev team categories into appropriate role groups
	// Leadership teams go to AdminRoles
	roleGroup.AdminRoles = append(roleGroup.AdminRoles, rcm.config.DevTeams.LeadershipTeams...)

	// Security and QA teams go to StaffRoles
	roleGroup.StaffRoles = append(roleGroup.StaffRoles, rcm.config.DevTeams.SecurityTeams...)
	roleGroup.StaffRoles = append(roleGroup.StaffRoles, rcm.config.DevTeams.QATeams...)

	// All other teams go to MemberRoles
	roleGroup.MemberRoles = append(roleGroup.MemberRoles, rcm.config.DevTeams.BackendTeams...)
	roleGroup.MemberRoles = append(roleGroup.MemberRoles, rcm.config.DevTeams.FrontendTeams...)
	roleGroup.MemberRoles = append(roleGroup.MemberRoles, rcm.config.DevTeams.DevTeams...)
	roleGroup.MemberRoles = append(roleGroup.MemberRoles, rcm.config.DevTeams.InfrastructureTeams...)
	roleGroup.MemberRoles = append(roleGroup.MemberRoles, rcm.config.DevTeams.DocumentationTeams...)

	return roleGroup
}
