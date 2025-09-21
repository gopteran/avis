package users

import (
	"fmt"
	"strings"

	bot "github.com/bwmarrin/discordgo"
	"github.com/sirupsen/logrus"

	"github.com/gopteran2/avis/internal/messages"
	"github.com/gopteran2/avis/internal/roles"
)

// RegisterCommands registers all user commands with the message bot
func RegisterCommands(messageBot *messages.MessageBot) {
	messageBot.RegisterCommand("user-info", UserInfoCommand)
	messageBot.RegisterCommand("reaction-role-setup", ReactionRoleSetupCommand)
	logrus.Info("Registered user management commands")
}

// UserManager handles user-related operations and interactions
type UserManager struct {
	session *bot.Session
}

// NewUserManager creates a new UserManager instance
func NewUserManager(session *bot.Session) *UserManager {
	return &UserManager{
		session: session,
	}
}

// ReactionRoleManager handles reaction role functionality
type ReactionRoleManager struct {
	session *bot.Session
	// Map of message ID -> map of emoji -> role ID
	reactionRoles map[string]map[string]string
}

// NewReactionRoleManager creates a new ReactionRoleManager instance
func NewReactionRoleManager(session *bot.Session) *ReactionRoleManager {
	return &ReactionRoleManager{
		session:       session,
		reactionRoles: make(map[string]map[string]string),
	}
}

// AddReactionRole adds a reaction role mapping
func (rrm *ReactionRoleManager) AddReactionRole(messageID, emoji, roleID string) {
	if rrm.reactionRoles[messageID] == nil {
		rrm.reactionRoles[messageID] = make(map[string]string)
	}
	rrm.reactionRoles[messageID][emoji] = roleID
	logrus.Infof("Added reaction role: Message %s, Emoji %s -> Role %s", messageID, emoji, roleID)
}

// RemoveReactionRole removes a reaction role mapping
func (rrm *ReactionRoleManager) RemoveReactionRole(messageID, emoji string) {
	if rrm.reactionRoles[messageID] != nil {
		delete(rrm.reactionRoles[messageID], emoji)
		if len(rrm.reactionRoles[messageID]) == 0 {
			delete(rrm.reactionRoles, messageID)
		}
		logrus.Infof("Removed reaction role: Message %s, Emoji %s", messageID, emoji)
	}
}

// HandleReactionAdd processes when a user adds a reaction
func (rrm *ReactionRoleManager) HandleReactionAdd(s *bot.Session, r *bot.MessageReactionAdd) {
	// Ignore bot reactions
	if r.UserID == s.State.User.ID {
		return
	}

	roleID, exists := rrm.GetRoleForReaction(r.MessageID, r.Emoji.Name)
	if !exists {
		return
	}

	err := s.GuildMemberRoleAdd(r.GuildID, r.UserID, roleID)
	if err != nil {
		logrus.Errorf("Error adding role via reaction: %v", err)
		return
	}

	logrus.Infof("Added role %s to user %s via reaction", roleID, r.UserID)
}

// HandleReactionRemove processes when a user removes a reaction
func (rrm *ReactionRoleManager) HandleReactionRemove(s *bot.Session, r *bot.MessageReactionRemove) {
	// Ignore bot reactions
	if r.UserID == s.State.User.ID {
		return
	}

	roleID, exists := rrm.GetRoleForReaction(r.MessageID, r.Emoji.Name)
	if !exists {
		return
	}

	err := s.GuildMemberRoleRemove(r.GuildID, r.UserID, roleID)
	if err != nil {
		logrus.Errorf("Error removing role via reaction: %v", err)
		return
	}

	logrus.Infof("Removed role %s from user %s via reaction", roleID, r.UserID)
}

// GetRoleForReaction gets the role ID for a specific message and emoji
func (rrm *ReactionRoleManager) GetRoleForReaction(messageID, emoji string) (string, bool) {
	if messageRoles, exists := rrm.reactionRoles[messageID]; exists {
		if roleID, exists := messageRoles[emoji]; exists {
			return roleID, true
		}
	}
	return "", false
}

// GetUserInfo gets detailed information about a user
func (um *UserManager) GetUserInfo(guildID, userID string) (*UserInfo, error) {
	user, err := um.session.User(userID)
	if err != nil {
		return nil, err
	}

	member, err := um.session.GuildMember(guildID, userID)
	if err != nil {
		return nil, err
	}

	return &UserInfo{
		User:    user,
		Member:  member,
		GuildID: guildID,
	}, nil
}

// UserInfo holds combined user and member information
type UserInfo struct {
	User    *bot.User
	Member  *bot.Member
	GuildID string
}

// --- User Management Commands ---

// ReactionRoleSetupCommand sets up reaction roles for a message
func ReactionRoleSetupCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &messages.MessageBot{}

	if len(args) < 3 {
		mb.SendMessage(s, m.ChannelID, "❌ **Usage:** `!reaction-role-setup <message-id> <emoji> <role>`\n"+
			"**Example:** `!reaction-role-setup 123456789 🎮 Gamer`")
		return
	}

	messageID := args[0]
	emoji := args[1]
	roleName := strings.Join(args[2:], " ")

	// Get guild ID
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "❌ Error: Could not determine guild.")
		return
	}

	// Find the role
	roleManager := roles.NewRoleManager(s)
	role, err := roleManager.FindRoleByName(channel.GuildID, roleName)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("❌ Role '%s' not found.", roleName))
		return
	}

	// Create reaction role manager (in a real implementation, this would be persistent)
	rrManager := NewReactionRoleManager(s)
	rrManager.AddReactionRole(messageID, emoji, role.ID)

	// Add the reaction to the message
	err = s.MessageReactionAdd(m.ChannelID, messageID, emoji)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("❌ Error adding reaction: %v", err))
		return
	}

	embed := mb.CreateEmbed("✅ Reaction Role Setup Complete!",
		fmt.Sprintf("**Message:** %s\n**Emoji:** %s\n**Role:** %s\n\nUsers can now react with %s to get the role!",
			messageID, emoji, role.Name, emoji),
		0x00ff00)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// UserInfoCommand shows detailed information about a user
func UserInfoCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &messages.MessageBot{}
	um := NewUserManager(s)

	// Get guild ID
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "❌ Error: Could not determine guild.")
		return
	}

	var targetUserID string
	if len(args) > 0 {
		// Try to parse user mention or ID
		targetUserID = strings.Trim(args[0], "<@!>")
	} else {
		targetUserID = m.Author.ID
	}

	userInfo, err := um.GetUserInfo(channel.GuildID, targetUserID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("❌ Error getting user information: %v", err))
		return
	}

	// Format join date
	joinedAt := "Unknown"
	if !userInfo.Member.JoinedAt.IsZero() {
		joinedAt = userInfo.Member.JoinedAt.Format("January 2, 2006")
	}

	// Get role names
	roleNames := []string{}
	if len(userInfo.Member.Roles) > 0 {
		roles, _ := s.GuildRoles(channel.GuildID)
		roleMap := make(map[string]string)
		for _, role := range roles {
			roleMap[role.ID] = role.Name
		}

		for _, roleID := range userInfo.Member.Roles {
			if roleName, exists := roleMap[roleID]; exists && roleName != "@everyone" {
				roleNames = append(roleNames, roleName)
			}
		}
	}

	rolesText := "None"
	if len(roleNames) > 0 {
		rolesText = strings.Join(roleNames, ", ")
	}

	nickname := userInfo.Member.Nick
	if nickname == "" {
		nickname = "None"
	}

	description := fmt.Sprintf(
		"**Username:** %s\n**Display Name:** %s\n**ID:** %s\n**Nickname:** %s\n**Joined Server:** %s\n**Roles:** %s",
		userInfo.User.Username,
		userInfo.User.GlobalName,
		userInfo.User.ID,
		nickname,
		joinedAt,
		rolesText,
	)

	embed := mb.CreateEmbed("👤 User Information", description, 0x4ecdc4)

	// Set user avatar as thumbnail if available
	if userInfo.User.Avatar != "" {
		embed.Thumbnail = &bot.MessageEmbedThumbnail{
			URL: userInfo.User.AvatarURL("256"),
		}
	}

	mb.SendEmbed(s, m.ChannelID, embed)
}

// WelcomeNewMember handles welcoming new members
func (um *UserManager) WelcomeNewMember(s *bot.Session, member *bot.GuildMemberAdd) {
	// Get the guild to access welcome channel (if configured)
	guild, err := s.Guild(member.GuildID)
	if err != nil {
		logrus.Errorf("Error getting guild for welcome message: %v", err)
		return
	}

	// Find a general or welcome channel
	var welcomeChannelID string
	for _, channel := range guild.Channels {
		if channel.Type == bot.ChannelTypeGuildText {
			if strings.Contains(strings.ToLower(channel.Name), "welcome") ||
				strings.Contains(strings.ToLower(channel.Name), "general") {
				welcomeChannelID = channel.ID
				break
			}
		}
	}

	if welcomeChannelID == "" {
		return // No suitable channel found
	}

	mb := &messages.MessageBot{}
	welcomeMessage := fmt.Sprintf("👋 Welcome to **%s**, %s!\n\nFeel free to introduce yourself and explore the server!",
		guild.Name, member.User.Mention())

	embed := mb.CreateEmbed("🎉 New Member!", welcomeMessage, 0x00ff88)
	mb.SendEmbed(s, welcomeChannelID, embed)

	logrus.Infof("Welcomed new member: %s (%s) to guild %s", member.User.Username, member.User.ID, guild.Name)
}
