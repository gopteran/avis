package discordbot

import (
	"log/slog"
	"unicode/utf8"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/omit"

	"github.com/gopteran/avis/internal/admin"
	"github.com/gopteran/avis/internal/authz"
)

// maxReply is below Discord's 2000 character message limit.
const maxReply = 1900

func guildOnly() []discord.InteractionContextType {
	return []discord.InteractionContextType{discord.InteractionContextTypeGuild}
}

// Commands are the slash commands avis registers. The default member
// permissions only decide who sees the command; the service checks again.
func Commands() []discord.ApplicationCommandCreate {
	roleOpt := func(desc string) discord.ApplicationCommandOptionRole {
		return discord.ApplicationCommandOptionRole{Name: "role", Description: desc, Required: true}
	}
	userOpt := discord.ApplicationCommandOptionUser{Name: "user", Description: "The member", Required: true}
	return []discord.ApplicationCommandCreate{
		discord.SlashCommandCreate{
			Name:                     "role",
			Description:              "Manage roles",
			DefaultMemberPermissions: omit.NewPtr(discord.PermissionManageRoles),
			Contexts:                 guildOnly(),
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionSubCommand{Name: "create", Description: "Create a role", Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionString{Name: "name", Description: "Role name", Required: true},
					discord.ApplicationCommandOptionString{Name: "permissions", Description: "Comma separated, e.g. SEND_MESSAGES,VIEW_CHANNEL (never ADMINISTRATOR)"},
					discord.ApplicationCommandOptionString{Name: "color", Description: "Hex color, e.g. #00ff99"},
				}},
				discord.ApplicationCommandOptionSubCommand{Name: "delete", Description: "Delete a role", Options: []discord.ApplicationCommandOption{roleOpt("Role to delete")}},
				discord.ApplicationCommandOptionSubCommand{Name: "add", Description: "Give a role to a member", Options: []discord.ApplicationCommandOption{roleOpt("Role to give"), userOpt}},
				discord.ApplicationCommandOptionSubCommand{Name: "remove", Description: "Take a role from a member", Options: []discord.ApplicationCommandOption{roleOpt("Role to take"), userOpt}},
				discord.ApplicationCommandOptionSubCommand{Name: "list", Description: "List roles"},
			},
		},
		discord.SlashCommandCreate{
			Name:                     "channel",
			Description:              "Manage channels",
			DefaultMemberPermissions: omit.NewPtr(discord.PermissionManageChannels),
			Contexts:                 guildOnly(),
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionSubCommand{Name: "create", Description: "Create a channel", Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionString{Name: "type", Description: "Channel type", Required: true, Choices: []discord.ApplicationCommandOptionChoiceString{
						{Name: "text", Value: "text"}, {Name: "voice", Value: "voice"}, {Name: "category", Value: "category"},
					}},
					discord.ApplicationCommandOptionString{Name: "name", Description: "Channel name", Required: true},
				}},
				discord.ApplicationCommandOptionSubCommand{Name: "delete", Description: "Delete a channel", Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionChannel{Name: "channel", Description: "Channel to delete", Required: true},
				}},
				discord.ApplicationCommandOptionSubCommand{Name: "list", Description: "List channels"},
			},
		},
	}
}

// Router maps the slash commands to the service.
func Router(svc *admin.Service, log *slog.Logger) *handler.Mux {
	r := handler.New()
	run := func(fn func(e *handler.CommandEvent, data discord.SlashCommandInteractionData, req admin.Request) (string, error)) handler.SlashCommandHandler {
		return func(data discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			req, ok := requestFrom(e)
			var msg string
			var err error
			if ok {
				msg, err = fn(e, data, req)
			} else {
				err = &authz.DeniedError{Reason: "this command only works in a server"}
			}
			if err != nil {
				log.Debug("command failed", slog.String("error", err.Error()))
				msg = admin.Message(err)
			}
			if len(msg) > maxReply {
				msg = truncate(msg, maxReply)
			}
			if msg == "" {
				msg = "Nothing to show."
			}
			return e.CreateMessage(discord.NewMessageCreate().WithContent(msg).WithEphemeral(true).
				WithAllowedMentions(&discord.AllowedMentions{}))
		}
	}
	r.SlashCommand("/role/create", run(func(e *handler.CommandEvent, d discord.SlashCommandInteractionData, req admin.Request) (string, error) {
		return svc.CreateRole(e.Ctx, req, d.String("name"), d.String("permissions"), d.String("color"))
	}))
	r.SlashCommand("/role/delete", run(func(e *handler.CommandEvent, d discord.SlashCommandInteractionData, req admin.Request) (string, error) {
		return svc.DeleteRole(e.Ctx, req, uint64(d.Role("role").ID))
	}))
	r.SlashCommand("/role/add", run(func(e *handler.CommandEvent, d discord.SlashCommandInteractionData, req admin.Request) (string, error) {
		return svc.GiveRole(e.Ctx, req, uint64(d.Role("role").ID), uint64(d.User("user").ID), false)
	}))
	r.SlashCommand("/role/remove", run(func(e *handler.CommandEvent, d discord.SlashCommandInteractionData, req admin.Request) (string, error) {
		return svc.GiveRole(e.Ctx, req, uint64(d.Role("role").ID), uint64(d.User("user").ID), true)
	}))
	r.SlashCommand("/role/list", run(func(e *handler.CommandEvent, _ discord.SlashCommandInteractionData, req admin.Request) (string, error) {
		return svc.ListRoles(e.Ctx, req)
	}))
	r.SlashCommand("/channel/create", run(func(e *handler.CommandEvent, d discord.SlashCommandInteractionData, req admin.Request) (string, error) {
		return svc.CreateChannel(e.Ctx, req, admin.ChannelKind(d.String("type")), d.String("name"))
	}))
	r.SlashCommand("/channel/delete", run(func(e *handler.CommandEvent, d discord.SlashCommandInteractionData, req admin.Request) (string, error) {
		return svc.DeleteChannel(e.Ctx, req, uint64(d.Channel("channel").ID))
	}))
	r.SlashCommand("/channel/list", run(func(e *handler.CommandEvent, _ discord.SlashCommandInteractionData, req admin.Request) (string, error) {
		return svc.ListChannels(e.Ctx, req)
	}))
	return r
}

// requestFrom builds the request from the interaction. It fails closed: a
// missing guild or member means the command is refused.
func requestFrom(e *handler.CommandEvent) (admin.Request, bool) {
	gid := e.GuildID()
	m := e.Member()
	if gid == nil || m == nil {
		return admin.Request{}, false
	}
	roles := make([]uint64, len(m.RoleIDs))
	for i, id := range m.RoleIDs {
		roles[i] = uint64(id)
	}
	return admin.Request{
		GuildID:   uint64(*gid),
		ChannelID: uint64(e.Channel().ID()),
		// Perms stay empty: the service computes server-wide permissions.
		// m.Permissions includes channel overwrites and must not be used.
		Actor: authz.Actor{ID: uint64(m.User.ID), RoleIDs: roles},
	}, true
}

// truncate cuts msg to at most n bytes without splitting a UTF-8 character.
func truncate(msg string, n int) string {
	if len(msg) <= n {
		return msg
	}
	for n > 0 && !utf8.RuneStart(msg[n]) {
		n--
	}
	return msg[:n] + "…"
}
