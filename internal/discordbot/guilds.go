// Package discordbot is the only package that imports disgo. It adapts the
// Discord REST API to admin.Guilds and maps slash commands to admin.Service.
package discordbot

import (
	"context"
	"errors"
	"fmt"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/gopteran/avis/internal/admin"
	"github.com/gopteran/avis/internal/authz"
)

// Guilds implements admin.Guilds on top of the disgo REST client.
type Guilds struct{ rest rest.Rest }

// NewGuilds returns an admin.Guilds backed by Discord.
func NewGuilds(r rest.Rest) *Guilds { return &Guilds{rest: r} }

var _ admin.Guilds = (*Guilds)(nil)

func toRole(r discord.Role) authz.Role {
	return authz.Role{ID: uint64(r.ID), Name: r.Name, Position: r.Position,
		Perms: authz.Perm(r.Permissions), Managed: r.Managed}
}

// Guild fetches the guild with its roles.
func (g *Guilds) Guild(ctx context.Context, guildID uint64) (authz.Guild, error) {
	rg, err := g.rest.GetGuild(snowflake.ID(guildID), false, rest.WithCtx(ctx))
	if err != nil {
		return authz.Guild{}, err
	}
	out := authz.Guild{ID: guildID, OwnerID: uint64(rg.OwnerID)}
	for _, r := range rg.Roles {
		out.Roles = append(out.Roles, toRole(r))
	}
	return out, nil
}

// MemberRoles returns the role IDs of a member.
func (g *Guilds) MemberRoles(ctx context.Context, guildID, userID uint64) ([]uint64, error) {
	m, err := g.rest.GetMember(snowflake.ID(guildID), snowflake.ID(userID), rest.WithCtx(ctx))
	if err != nil {
		return nil, err
	}
	ids := make([]uint64, len(m.RoleIDs))
	for i, id := range m.RoleIDs {
		ids[i] = uint64(id)
	}
	return ids, nil
}

// CreateRole creates a role.
func (g *Guilds) CreateRole(ctx context.Context, guildID uint64, name string, perms authz.Perm, color int) (authz.Role, error) {
	p := discord.Permissions(perms)
	r, err := g.rest.CreateRole(snowflake.ID(guildID), discord.RoleCreate{Name: name, Permissions: &p, Color: color}, rest.WithCtx(ctx))
	if err != nil {
		return authz.Role{}, err
	}
	return toRole(*r), nil
}

// DeleteRole deletes a role.
func (g *Guilds) DeleteRole(ctx context.Context, guildID, roleID uint64) error {
	return g.rest.DeleteRole(snowflake.ID(guildID), snowflake.ID(roleID), rest.WithCtx(ctx))
}

// AddRole gives a member a role.
func (g *Guilds) AddRole(ctx context.Context, guildID, userID, roleID uint64) error {
	return g.rest.AddMemberRole(snowflake.ID(guildID), snowflake.ID(userID), snowflake.ID(roleID), rest.WithCtx(ctx))
}

// RemoveRole takes a role from a member.
func (g *Guilds) RemoveRole(ctx context.Context, guildID, userID, roleID uint64) error {
	return g.rest.RemoveMemberRole(snowflake.ID(guildID), snowflake.ID(userID), snowflake.ID(roleID), rest.WithCtx(ctx))
}

func kindOf(t discord.ChannelType) admin.ChannelKind {
	switch t {
	case discord.ChannelTypeGuildText:
		return admin.KindText
	case discord.ChannelTypeGuildVoice:
		return admin.KindVoice
	case discord.ChannelTypeGuildCategory:
		return admin.KindCategory
	}
	return admin.ChannelKind(fmt.Sprintf("type %d", int(t)))
}

func toChannel(c discord.GuildChannel) admin.Channel {
	var ows []authz.Overwrite
	for _, o := range c.PermissionOverwrites() {
		switch o := o.(type) {
		case discord.RolePermissionOverwrite:
			ows = append(ows, authz.Overwrite{ID: uint64(o.RoleID), Allow: authz.Perm(o.Allow), Deny: authz.Perm(o.Deny)})
		case discord.MemberPermissionOverwrite:
			ows = append(ows, authz.Overwrite{ID: uint64(o.UserID), Member: true, Allow: authz.Perm(o.Allow), Deny: authz.Perm(o.Deny)})
		}
	}
	return admin.Channel{ID: uint64(c.ID()), GuildID: uint64(c.GuildID()), Name: c.Name(), Kind: kindOf(c.Type()), Overwrites: ows}
}

// Channels lists the channels of a guild.
func (g *Guilds) Channels(ctx context.Context, guildID uint64) ([]admin.Channel, error) {
	chs, err := g.rest.GetGuildChannels(snowflake.ID(guildID), rest.WithCtx(ctx))
	if err != nil {
		return nil, err
	}
	out := make([]admin.Channel, len(chs))
	for i, c := range chs {
		out[i] = toChannel(c)
	}
	return out, nil
}

// Channel fetches one channel; only guild channels are returned.
func (g *Guilds) Channel(ctx context.Context, channelID uint64) (admin.Channel, error) {
	c, err := g.rest.GetChannel(snowflake.ID(channelID), rest.WithCtx(ctx))
	if err != nil {
		return admin.Channel{}, err
	}
	gc, ok := c.(discord.GuildChannel)
	if !ok {
		return admin.Channel{}, errors.New("not a guild channel")
	}
	return toChannel(gc), nil
}

// CreateChannel creates a channel of the given kind.
func (g *Guilds) CreateChannel(ctx context.Context, guildID uint64, kind admin.ChannelKind, name string) (admin.Channel, error) {
	var create discord.GuildChannelCreate
	switch kind {
	case admin.KindText:
		create = discord.GuildTextChannelCreate{Name: name}
	case admin.KindVoice:
		create = discord.GuildVoiceChannelCreate{Name: name}
	case admin.KindCategory:
		create = discord.GuildCategoryChannelCreate{Name: name}
	default:
		return admin.Channel{}, fmt.Errorf("unsupported channel kind %q", kind)
	}
	c, err := g.rest.CreateGuildChannel(snowflake.ID(guildID), create, rest.WithCtx(ctx))
	if err != nil {
		return admin.Channel{}, err
	}
	return toChannel(c), nil
}

// DeleteChannel deletes a channel.
func (g *Guilds) DeleteChannel(ctx context.Context, channelID uint64) error {
	return g.rest.DeleteChannel(snowflake.ID(channelID), rest.WithCtx(ctx))
}
