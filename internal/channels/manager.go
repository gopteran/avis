package channels

import (
	"fmt"
	"strconv"
	"strings"

	bot "github.com/bwmarrin/discordgo"
	"github.com/sirupsen/logrus"

	"github.com/gopteran2/avis/internal/messages"
)

// RegisterCommands registers all channel commands with the message bot
func RegisterCommands(messageBot *messages.MessageBot) {
	messageBot.RegisterCommand("channel-create", CreateChannelCommand)
	messageBot.RegisterCommand("channel-delete", DeleteChannelCommand)
	messageBot.RegisterCommand("channels", ListChannelsCommand)
	messageBot.RegisterCommand("channel-info", ChannelInfoCommand)
	logrus.Info("Registered channel management commands")
}

// ChannelManager handles Discord channel operations
type ChannelManager struct {
	session *bot.Session
}

// NewChannelManager creates a new ChannelManager instance
func NewChannelManager(session *bot.Session) *ChannelManager {
	return &ChannelManager{
		session: session,
	}
}

// GetGuildChannels returns all channels in a guild
func (cm *ChannelManager) GetGuildChannels(guildID string) ([]*bot.Channel, error) {
	channels, err := cm.session.GuildChannels(guildID)
	if err != nil {
		logrus.Errorf("Error fetching guild channels: %v", err)
		return nil, err
	}
	return channels, nil
}

// CreateTextChannel creates a new text channel
func (cm *ChannelManager) CreateTextChannel(guildID, name string) (*bot.Channel, error) {
	channel, err := cm.session.GuildChannelCreate(guildID, name, bot.ChannelTypeGuildText)
	if err != nil {
		logrus.Errorf("Error creating text channel: %v", err)
		return nil, err
	}
	logrus.Infof("Created text channel: %s", channel.Name)
	return channel, nil
}

// CreateVoiceChannel creates a new voice channel
func (cm *ChannelManager) CreateVoiceChannel(guildID, name string) (*bot.Channel, error) {
	channel, err := cm.session.GuildChannelCreate(guildID, name, bot.ChannelTypeGuildVoice)
	if err != nil {
		logrus.Errorf("Error creating voice channel: %v", err)
		return nil, err
	}
	logrus.Infof("Created voice channel: %s", channel.Name)
	return channel, nil
}

// CreateCategory creates a new category channel
func (cm *ChannelManager) CreateCategory(guildID, name string) (*bot.Channel, error) {
	channel, err := cm.session.GuildChannelCreate(guildID, name, bot.ChannelTypeGuildCategory)
	if err != nil {
		logrus.Errorf("Error creating category: %v", err)
		return nil, err
	}
	logrus.Infof("Created category: %s", channel.Name)
	return channel, nil
}

// DeleteChannel deletes a channel by ID
func (cm *ChannelManager) DeleteChannel(channelID string) error {
	channel, err := cm.session.Channel(channelID)
	if err != nil {
		return err
	}

	_, err = cm.session.ChannelDelete(channelID)
	if err != nil {
		logrus.Errorf("Error deleting channel: %v", err)
		return err
	}
	logrus.Infof("Deleted channel: %s", channel.Name)
	return nil
}

// FindChannelByName finds a channel by name in a guild
func (cm *ChannelManager) FindChannelByName(guildID, name string) (*bot.Channel, error) {
	channels, err := cm.GetGuildChannels(guildID)
	if err != nil {
		return nil, err
	}

	for _, channel := range channels {
		if strings.EqualFold(channel.Name, name) {
			return channel, nil
		}
	}
	return nil, fmt.Errorf("channel '%s' not found", name)
}

// ModifyChannel modifies channel properties
func (cm *ChannelManager) ModifyChannel(channelID string, data *bot.ChannelEdit) (*bot.Channel, error) {
	channel, err := cm.session.ChannelEdit(channelID, data)
	if err != nil {
		logrus.Errorf("Error modifying channel: %v", err)
		return nil, err
	}
	logrus.Infof("Modified channel: %s", channel.Name)
	return channel, nil
}

// GetChannelInfo gets detailed information about a channel
func (cm *ChannelManager) GetChannelInfo(channelID string) (*bot.Channel, error) {
	channel, err := cm.session.Channel(channelID)
	if err != nil {
		logrus.Errorf("Error getting channel info: %v", err)
		return nil, err
	}
	return channel, nil
}

// --- Channel Management Commands ---

// CreateChannelCommand handles the create channel command
func CreateChannelCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	if len(args) < 2 {
		mb := &messages.MessageBot{}
		mb.SendMessage(s, m.ChannelID, "Usage: `!gopteran createchannel <type> <name>`\nTypes: text, voice, category")
		return
	}

	cm := NewChannelManager(s)
	mb := &messages.MessageBot{}

	channelType := strings.ToLower(args[0])
	channelName := strings.Join(args[1:], "-")

	// Get guild ID from the message
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
		return
	}

	var newChannel *bot.Channel
	switch channelType {
	case "text":
		newChannel, err = cm.CreateTextChannel(channel.GuildID, channelName)
	case "voice":
		newChannel, err = cm.CreateVoiceChannel(channel.GuildID, channelName)
	case "category":
		newChannel, err = cm.CreateCategory(channel.GuildID, channelName)
	default:
		mb.SendMessage(s, m.ChannelID, "Invalid channel type. Use: text, voice, or category")
		return
	}

	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error creating channel: %v", err))
		return
	}

	embed := mb.CreateEmbed("Channel Created! ✅",
		fmt.Sprintf("**Name:** %s\n**Type:** %s\n**ID:** %s", newChannel.Name, channelType, newChannel.ID),
		0x00ff00)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// DeleteChannelCommand handles the delete channel command
func DeleteChannelCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	if len(args) < 1 {
		mb := &messages.MessageBot{}
		mb.SendMessage(s, m.ChannelID, "Usage: `!gopteran deletechannel <channel-name>`")
		return
	}

	cm := NewChannelManager(s)
	mb := &messages.MessageBot{}

	channelName := strings.Join(args, "-")

	// Get guild ID from the message
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
		return
	}

	targetChannel, err := cm.FindChannelByName(channel.GuildID, channelName)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Channel '%s' not found.", channelName))
		return
	}

	// Safety check - don't delete the current channel
	if targetChannel.ID == m.ChannelID {
		mb.SendMessage(s, m.ChannelID, "Cannot delete the current channel!")
		return
	}

	err = cm.DeleteChannel(targetChannel.ID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error deleting channel: %v", err))
		return
	}

	embed := mb.CreateEmbed("Channel Deleted! 🗑️",
		fmt.Sprintf("**Name:** %s\n**Type:** %s", targetChannel.Name, getChannelTypeName(targetChannel.Type)),
		0xff0000)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// ListChannelsCommand lists all channels in the guild
func ListChannelsCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	cm := NewChannelManager(s)
	mb := &messages.MessageBot{}

	// Get guild ID from the message
	channel, err := s.State.Channel(m.ChannelID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
		return
	}

	channels, err := cm.GetGuildChannels(channel.GuildID)
	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error fetching channels: %v", err))
		return
	}

	// Group channels by type
	textChannels := []string{}
	voiceChannels := []string{}
	categories := []string{}

	for _, ch := range channels {
		switch ch.Type {
		case bot.ChannelTypeGuildText:
			textChannels = append(textChannels, fmt.Sprintf("#%s", ch.Name))
		case bot.ChannelTypeGuildVoice:
			voiceChannels = append(voiceChannels, fmt.Sprintf("🔊 %s", ch.Name))
		case bot.ChannelTypeGuildCategory:
			categories = append(categories, fmt.Sprintf("📁 %s", ch.Name))
		}
	}

	description := ""
	if len(textChannels) > 0 {
		description += "**Text Channels:**\n" + strings.Join(textChannels, "\n") + "\n\n"
	}
	if len(voiceChannels) > 0 {
		description += "**Voice Channels:**\n" + strings.Join(voiceChannels, "\n") + "\n\n"
	}
	if len(categories) > 0 {
		description += "**Categories:**\n" + strings.Join(categories, "\n")
	}

	embed := mb.CreateEmbed("Server Channels 📋", description, 0x0099ff)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// ChannelInfoCommand shows information about a specific channel
func ChannelInfoCommand(m *bot.MessageCreate, s *bot.Session, args []string) {
	mb := &messages.MessageBot{}
	cm := NewChannelManager(s)

	var targetChannel *bot.Channel
	var err error

	if len(args) == 0 {
		// Show info about current channel
		targetChannel, err = cm.GetChannelInfo(m.ChannelID)
	} else {
		// Find channel by name
		channel, err := s.State.Channel(m.ChannelID)
		if err != nil {
			mb.SendMessage(s, m.ChannelID, "Error: Could not determine guild.")
			return
		}

		channelName := strings.Join(args, "-")
		targetChannel, err = cm.FindChannelByName(channel.GuildID, channelName)
		if err != nil {
			mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Channel '%s' not found.", channelName))
			return
		}
	}

	if err != nil {
		mb.SendMessage(s, m.ChannelID, fmt.Sprintf("Error getting channel info: %v", err))
		return
	}

	description := fmt.Sprintf(
		"**Name:** %s\n**Type:** %s\n**ID:** %s\n**Position:** %d\n**Topic:** %s",
		targetChannel.Name,
		getChannelTypeName(targetChannel.Type),
		targetChannel.ID,
		targetChannel.Position,
		getChannelTopic(targetChannel.Topic),
	)

	embed := mb.CreateEmbed("Channel Information 📊", description, 0x00ff99)
	mb.SendEmbed(s, m.ChannelID, embed)
}

// --- Helper Functions ---

// getChannelTypeName returns a human-readable channel type name
func getChannelTypeName(channelType bot.ChannelType) string {
	switch channelType {
	case bot.ChannelTypeGuildText:
		return "Text Channel"
	case bot.ChannelTypeGuildVoice:
		return "Voice Channel"
	case bot.ChannelTypeGuildCategory:
		return "Category"
	case bot.ChannelTypeDM:
		return "Direct Message"
	case bot.ChannelTypeGroupDM:
		return "Group DM"
	default:
		return "Unknown (" + strconv.Itoa(int(channelType)) + ")"
	}
}

// getChannelTopic returns the channel topic or "None" if empty
func getChannelTopic(topic string) string {
	if topic == "" {
		return "None"
	}
	return topic
}
