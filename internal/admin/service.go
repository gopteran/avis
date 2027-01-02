// Package admin holds the administrative commands of the bot. It talks to
// Discord only through the Guilds interface, so it can be tested without it.
package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gopteran/avis/internal/authz"
	"github.com/gopteran/avis/internal/store"
)

// ChannelKind is the kind of channel /channel create can make.
type ChannelKind string

// The supported channel kinds.
const (
	KindText     ChannelKind = "text"
	KindVoice    ChannelKind = "voice"
	KindCategory ChannelKind = "category"
)

// Channel is a guild channel.
type Channel struct {
	ID      uint64
	GuildID uint64
	Name    string
	Kind    ChannelKind
	// Overwrites are the channel's permission overwrites.
	Overwrites []authz.Overwrite
}

// Guilds is everything the service needs from Discord.
type Guilds interface {
	Guild(ctx context.Context, guildID uint64) (authz.Guild, error)
	MemberRoles(ctx context.Context, guildID, userID uint64) ([]uint64, error)
	CreateRole(ctx context.Context, guildID uint64, name string, perms authz.Perm, color int) (authz.Role, error)
	DeleteRole(ctx context.Context, guildID, roleID uint64) error
	AddRole(ctx context.Context, guildID, userID, roleID uint64) error
	RemoveRole(ctx context.Context, guildID, userID, roleID uint64) error
	Channels(ctx context.Context, guildID uint64) ([]Channel, error)
	Channel(ctx context.Context, channelID uint64) (Channel, error)
	CreateChannel(ctx context.Context, guildID uint64, kind ChannelKind, name string) (Channel, error)
	DeleteChannel(ctx context.Context, channelID uint64) error
}

// Service runs the administrative commands after checking who asks.
type Service struct {
	guilds  Guilds
	allowed map[uint64]bool
	log     *slog.Logger
	gate    func(context.Context) error
	record  func(context.Context, store.Entry) error
}

// SetGate makes every command ask gate first. When it returns an error the
// command stops before anything changes; the error is shown to the user.
func (s *Service) SetGate(gate func(context.Context) error) { s.gate = gate }

// SetRecorder makes every finished command (done, denied or failed) also end
// up in the change log.
func (s *Service) SetRecorder(record func(context.Context, store.Entry) error) { s.record = record }

// New returns a Service that only acts in the given guilds.
func New(g Guilds, allowedGuilds []uint64, log *slog.Logger) *Service {
	allowed := make(map[uint64]bool, len(allowedGuilds))
	for _, id := range allowedGuilds {
		allowed[id] = true
	}
	return &Service{guilds: g, allowed: allowed, log: log}
}

// Request identifies where a command came from and who issued it.
type Request struct {
	GuildID   uint64
	ChannelID uint64
	Actor     authz.Actor
}

// UserError is an error whose message is safe to show to the user.
type UserError struct{ Msg string }

func (e *UserError) Error() string { return e.Msg }

// Message returns the text to show the user for err. Unexpected errors are
// logged by the caller and shown generically.
func Message(err error) string {
	var d *authz.DeniedError
	if errors.As(err, &d) {
		return "Not allowed: " + d.Reason + "."
	}
	var u *UserError
	if errors.As(err, &u) {
		return u.Msg
	}
	return "Something went wrong. It has been logged."
}

// audit logs the outcome of a command. It never logs tokens: none reach here.
func (s *Service) audit(req Request, action string, attrs []any, err error) {
	base := []any{
		slog.Uint64("guild", req.GuildID),
		slog.Uint64("user", req.Actor.ID),
		slog.String("action", action),
	}
	base = append(base, attrs...)
	s.recordEntry(req, action, attrs, err)
	switch {
	case err == nil:
		s.log.Info("audit", append(base, slog.String("outcome", "ok"))...)
	case errors.Is(err, authz.ErrDenied):
		s.log.Warn("audit", append(base, slog.String("outcome", "denied"), slog.String("reason", err.Error()))...)
	default:
		s.log.Error("audit", append(base, slog.String("outcome", "error"), slog.String("error", err.Error()))...)
	}
}

// recordEntry writes the command to the change log. A failure is logged and
// never changes the outcome of the command, which has already happened.
func (s *Service) recordEntry(req Request, action string, attrs []any, err error) {
	if s.record == nil {
		return
	}
	outcome := "ok"
	switch {
	case errors.Is(err, authz.ErrDenied):
		outcome = "denied"
	case err != nil:
		outcome = "error"
	}
	e := store.Entry{GuildID: req.GuildID, ActorID: req.Actor.ID, Action: action, Reason: outcome}
	var detail []string
	for _, a := range attrs {
		if at, ok := a.(slog.Attr); ok {
			switch at.Key {
			case "role", "channel":
				e.TargetKind, e.TargetID = at.Key, at.Value.Uint64()
			default:
				detail = append(detail, at.Key+"="+at.Value.String())
			}
		}
	}
	e.Detail = strings.Join(detail, " ")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if rerr := s.record(ctx, e); rerr != nil {
		s.log.Error("write change log", "err", rerr)
	}
}

// begin checks the guild is allowed and loads it.
// It also sets the actor's server-wide permissions from the guild's roles, so
// whatever the caller put in Actor.Perms is ignored.
func (s *Service) begin(ctx context.Context, req *Request) (authz.Guild, error) {
	if req.GuildID == 0 || !s.allowed[req.GuildID] {
		return authz.Guild{}, &authz.DeniedError{Reason: "this server is not configured for avis"}
	}
	if s.gate != nil {
		if err := s.gate(ctx); err != nil {
			return authz.Guild{}, err
		}
	}
	g, err := s.guilds.Guild(ctx, req.GuildID)
	if err != nil {
		return authz.Guild{}, fmt.Errorf("load guild: %w", err)
	}
	req.Actor.Perms = authz.BasePerms(g, req.Actor.ID, req.Actor.RoleIDs)
	return g, nil
}

// validName accepts 1-100 characters without control characters.
func validName(name string) (string, error) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	if n < 1 || n > 100 {
		return "", &UserError{Msg: "The name must be 1 to 100 characters."}
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", &UserError{Msg: "The name contains control characters."}
		}
	}
	return name, nil
}

// ParseColor parses "#RRGGBB" or "RRGGBB"; empty means no color.
func ParseColor(s string) (int, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if s == "" {
		return 0, nil
	}
	if len(s) != 6 {
		return 0, &UserError{Msg: "The color must look like #RRGGBB."}
	}
	var c int
	for _, r := range s {
		var d int
		switch {
		case r >= '0' && r <= '9':
			d = int(r - '0')
		case r >= 'a' && r <= 'f':
			d = int(r-'a') + 10
		case r >= 'A' && r <= 'F':
			d = int(r-'A') + 10
		default:
			return 0, &UserError{Msg: "The color must look like #RRGGBB."}
		}
		c = c<<4 | d
	}
	return c, nil
}

// CreateRole makes a role.
func (s *Service) CreateRole(ctx context.Context, req Request, name, perms, color string) (msg string, err error) {
	attrs := []any{slog.String("name", name), slog.String("permissions", perms)}
	defer func() { s.audit(req, "role.create", attrs, err) }()

	g, err := s.begin(ctx, &req)
	if err != nil {
		return "", err
	}
	if name, err = validName(name); err != nil {
		return "", err
	}
	want, err := authz.ParsePerms(perms)
	if err != nil {
		var d *authz.DeniedError
		if errors.As(err, &d) {
			return "", err
		}
		return "", &UserError{Msg: err.Error()}
	}
	c, err := ParseColor(color)
	if err != nil {
		return "", err
	}
	if err = authz.CanCreateRole(g, req.Actor, want); err != nil {
		return "", err
	}
	role, err := s.guilds.CreateRole(ctx, req.GuildID, name, want, c)
	if err != nil {
		return "", fmt.Errorf("create role: %w", err)
	}
	attrs = append(attrs, slog.Uint64("role", role.ID))
	return fmt.Sprintf("Created role %s (ID %d).", role.Name, role.ID), nil
}

// DeleteRole removes a role.
func (s *Service) DeleteRole(ctx context.Context, req Request, roleID uint64) (msg string, err error) {
	attrs := []any{slog.Uint64("role", roleID)}
	defer func() { s.audit(req, "role.delete", attrs, err) }()

	g, err := s.begin(ctx, &req)
	if err != nil {
		return "", err
	}
	if err = authz.CanDeleteRole(g, req.Actor, roleID); err != nil {
		return "", err
	}
	if err = s.guilds.DeleteRole(ctx, req.GuildID, roleID); err != nil {
		return "", fmt.Errorf("delete role: %w", err)
	}
	return "Role deleted.", nil
}

// GiveRole gives a role to a member; take removes it instead.
func (s *Service) GiveRole(ctx context.Context, req Request, roleID, userID uint64, take bool) (msg string, err error) {
	action := "role.add"
	if take {
		action = "role.remove"
	}
	attrs := []any{slog.Uint64("role", roleID), slog.Uint64("target", userID)}
	defer func() { s.audit(req, action, attrs, err) }()

	g, err := s.begin(ctx, &req)
	if err != nil {
		return "", err
	}
	targetRoles, err := s.guilds.MemberRoles(ctx, req.GuildID, userID)
	if err != nil {
		// Without the target's roles the hierarchy cannot be checked: refuse.
		return "", &authz.DeniedError{Reason: "could not check the target member"}
	}
	if take {
		err = authz.CanTakeRole(g, req.Actor, roleID, userID, targetRoles)
	} else {
		err = authz.CanGiveRole(g, req.Actor, roleID, userID, targetRoles)
	}
	if err != nil {
		return "", err
	}
	if take {
		err = s.guilds.RemoveRole(ctx, req.GuildID, userID, roleID)
	} else {
		err = s.guilds.AddRole(ctx, req.GuildID, userID, roleID)
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", action, err)
	}
	if take {
		return "Role removed.", nil
	}
	return "Role added.", nil
}

// ListRoles lists roles; it needs Manage Roles because it shows the hierarchy.
func (s *Service) ListRoles(ctx context.Context, req Request) (msg string, err error) {
	defer func() { s.audit(req, "role.list", nil, err) }()
	g, err := s.begin(ctx, &req)
	if err != nil {
		return "", err
	}
	if err = authz.Require(g, req.Actor, authz.ManageRoles); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, r := range g.Roles {
		fmt.Fprintf(&b, "%d  %s (position %d)\n", r.ID, r.Name, r.Position)
	}
	return b.String(), nil
}

func (s *Service) requireChannels(g authz.Guild, req Request) error {
	return authz.Require(g, req.Actor, authz.ManageChannels)
}

// CreateChannel makes a channel.
func (s *Service) CreateChannel(ctx context.Context, req Request, kind ChannelKind, name string) (msg string, err error) {
	attrs := []any{slog.String("kind", string(kind)), slog.String("name", name)}
	defer func() { s.audit(req, "channel.create", attrs, err) }()

	g, err := s.begin(ctx, &req)
	if err != nil {
		return "", err
	}
	if err = s.requireChannels(g, req); err != nil {
		return "", err
	}
	switch kind {
	case KindText, KindVoice, KindCategory:
	default:
		return "", &UserError{Msg: "The type must be text, voice or category."}
	}
	if name, err = validName(name); err != nil {
		return "", err
	}
	ch, err := s.guilds.CreateChannel(ctx, req.GuildID, kind, name)
	if err != nil {
		return "", fmt.Errorf("create channel: %w", err)
	}
	attrs = append(attrs, slog.Uint64("channel", ch.ID))
	return fmt.Sprintf("Created %s %s (ID %d).", kind, ch.Name, ch.ID), nil
}

// DeleteChannel removes a channel of this guild, but never the one the
// command was used in.
func (s *Service) DeleteChannel(ctx context.Context, req Request, channelID uint64) (msg string, err error) {
	attrs := []any{slog.Uint64("channel", channelID)}
	defer func() { s.audit(req, "channel.delete", attrs, err) }()

	g, err := s.begin(ctx, &req)
	if err != nil {
		return "", err
	}
	if err = s.requireChannels(g, req); err != nil {
		return "", err
	}
	if channelID == req.ChannelID {
		return "", &UserError{Msg: "You cannot delete the channel you are typing in."}
	}
	ch, err := s.guilds.Channel(ctx, channelID)
	if err != nil {
		return "", &authz.DeniedError{Reason: "could not verify that channel"}
	}
	if ch.GuildID != req.GuildID {
		return "", &authz.DeniedError{Reason: "that channel is not in this server"}
	}
	if err = authz.CanManageChannel(g, req.Actor, ch.Overwrites); err != nil {
		return "", err
	}
	if err = s.guilds.DeleteChannel(ctx, channelID); err != nil {
		return "", fmt.Errorf("delete channel: %w", err)
	}
	return fmt.Sprintf("Deleted channel %s.", ch.Name), nil
}

// ListChannels lists the channels of the guild.
func (s *Service) ListChannels(ctx context.Context, req Request) (msg string, err error) {
	defer func() { s.audit(req, "channel.list", nil, err) }()
	g, err := s.begin(ctx, &req)
	if err != nil {
		return "", err
	}
	if err = s.requireChannels(g, req); err != nil {
		return "", err
	}
	chs, err := s.guilds.Channels(ctx, req.GuildID)
	if err != nil {
		return "", fmt.Errorf("list channels: %w", err)
	}
	var b strings.Builder
	for _, c := range chs {
		if !authz.ChannelPerms(g, req.Actor, c.Overwrites).Has(authz.ViewChannel) {
			continue // do not leak channels the actor cannot see
		}
		fmt.Fprintf(&b, "%d  %s (%s)\n", c.ID, c.Name, c.Kind)
	}
	return b.String(), nil
}
