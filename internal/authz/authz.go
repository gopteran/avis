package authz

import (
	"errors"
	"fmt"
)

// ErrDenied is wrapped by every refusal; use errors.Is to recognise it.
var ErrDenied = errors.New("denied")

// DeniedError carries the reason shown to the user.
type DeniedError struct{ Reason string }

func (e *DeniedError) Error() string { return "denied: " + e.Reason }
func (e *DeniedError) Unwrap() error { return ErrDenied }

func deny(format string, a ...any) error {
	return &DeniedError{Reason: fmt.Sprintf(format, a...)}
}

// Role is the part of a Discord role the checks need.
type Role struct {
	ID       uint64
	Name     string
	Position int
	Perms    Perm
	Managed  bool
}

// Guild is a snapshot of a server. Roles must include @everyone (ID equal to
// the guild ID).
type Guild struct {
	ID      uint64
	OwnerID uint64
	Roles   []Role
}

// Actor is the user who issued the command. Perms are the server-wide
// permissions from BasePerms. Never fill it from the interaction: Discord
// computes those for the channel of the command, including overwrites.
type Actor struct {
	ID      uint64
	Perms   Perm
	RoleIDs []uint64
}

func (g Guild) role(id uint64) (Role, bool) {
	for _, r := range g.Roles {
		if r.ID == id {
			return r, true
		}
	}
	return Role{}, false
}

// TopPosition is the position of the highest of the given roles. Unknown role
// IDs are ignored; a member without known roles has position 0 (@everyone).
func (g Guild) TopPosition(roleIDs []uint64) int {
	top := 0
	for _, id := range roleIDs {
		if r, ok := g.role(id); ok && r.Position > top {
			top = r.Position
		}
	}
	return top
}

func (g Guild) isOwner(userID uint64) bool { return g.OwnerID != 0 && g.OwnerID == userID }

// Require checks that the actor holds perm (or ADMINISTRATOR, or owns the
// guild). This is checked in code in addition to the default member
// permissions of the slash command, which server admins can override.
func Require(g Guild, a Actor, perm Perm) error {
	if a.ID == 0 {
		return deny("unknown user")
	}
	if g.isOwner(a.ID) || a.Perms.Has(Administrator) || a.Perms.Has(perm) {
		return nil
	}
	return deny("you lack the permission needed for this command")
}

// effective returns the permissions the actor may pass on. Administrators
// hold everything except that ADMINISTRATOR itself is never passed on.
func effective(g Guild, a Actor) Perm {
	if g.isOwner(a.ID) || a.Perms.Has(Administrator) {
		return ^Perm(0)
	}
	return a.Perms
}

// CanCreateRole checks /role create. A new role is placed at position 1 by
// Discord, so the actor must have a role above that unless they own the guild.
func CanCreateRole(g Guild, a Actor, want Perm) error {
	if err := Require(g, a, ManageRoles); err != nil {
		return err
	}
	if want.Has(Administrator) {
		return deny("the ADMINISTRATOR permission can never be granted through a command")
	}
	if want&^effective(g, a) != 0 {
		return deny("you cannot create a role with permissions you do not have yourself")
	}
	if !g.isOwner(a.ID) && g.TopPosition(a.RoleIDs) <= 1 {
		return deny("your highest role is not above the position new roles are created at")
	}
	return nil
}

// checkManageable applies the rules shared by every command that touches an
// existing role.
func checkManageable(g Guild, a Actor, r Role) error {
	if err := Require(g, a, ManageRoles); err != nil {
		return err
	}
	if r.ID == g.ID {
		return deny("@everyone cannot be changed through this command")
	}
	if r.Managed {
		return deny("managed (integration or bot) roles cannot be changed through this command")
	}
	if !g.isOwner(a.ID) && r.Position >= g.TopPosition(a.RoleIDs) {
		return deny("that role is not below your highest role")
	}
	return nil
}

// CanDeleteRole checks /role delete.
func CanDeleteRole(g Guild, a Actor, roleID uint64) error {
	r, ok := g.role(roleID)
	if !ok {
		return deny("unknown role")
	}
	return checkManageable(g, a, r)
}

// CanGiveRole checks /role add. targetRoleIDs are the roles the target member
// already has.
func CanGiveRole(g Guild, a Actor, roleID, targetID uint64, targetRoleIDs []uint64) error {
	r, ok := g.role(roleID)
	if !ok {
		return deny("unknown role")
	}
	if err := checkManageable(g, a, r); err != nil {
		return err
	}
	if r.Perms.Has(Administrator) {
		return deny("a role with the ADMINISTRATOR permission can never be given through a command")
	}
	if r.Perms&^effective(g, a) != 0 {
		return deny("you cannot give a role with permissions you do not have yourself")
	}
	return checkTarget(g, a, targetID, targetRoleIDs)
}

// CanTakeRole checks /role remove.
func CanTakeRole(g Guild, a Actor, roleID, targetID uint64, targetRoleIDs []uint64) error {
	r, ok := g.role(roleID)
	if !ok {
		return deny("unknown role")
	}
	if err := checkManageable(g, a, r); err != nil {
		return err
	}
	return checkTarget(g, a, targetID, targetRoleIDs)
}

// checkTarget keeps users from changing members who outrank them. Changing
// yourself is allowed; the role checks above still apply.
func checkTarget(g Guild, a Actor, targetID uint64, targetRoleIDs []uint64) error {
	if targetID == 0 {
		return deny("unknown target user")
	}
	if targetID == a.ID || g.isOwner(a.ID) {
		return nil
	}
	if g.isOwner(targetID) {
		return deny("the server owner cannot be changed")
	}
	if g.TopPosition(targetRoleIDs) >= g.TopPosition(a.RoleIDs) {
		return deny("that member's highest role is not below yours")
	}
	return nil
}

// Overwrite is a channel permission overwrite for a role or a member.
type Overwrite struct {
	ID     uint64
	Member bool // false: ID is a role
	Allow  Perm
	Deny   Perm
}

// BasePerms computes the server-wide permissions of a member: @everyone plus
// the member's roles, without any channel overwrites. The owner and
// administrators hold everything.
func BasePerms(g Guild, userID uint64, roleIDs []uint64) Perm {
	if g.isOwner(userID) {
		return ^Perm(0)
	}
	var p Perm
	if r, ok := g.role(g.ID); ok {
		p = r.Perms
	}
	for _, id := range roleIDs {
		if id == g.ID {
			continue
		}
		if r, ok := g.role(id); ok {
			p |= r.Perms
		}
	}
	if p.Has(Administrator) {
		return ^Perm(0)
	}
	return p
}

// ChannelPerms applies a channel's overwrites to BasePerms, in the order
// Discord uses: @everyone, then roles, then the member.
func ChannelPerms(g Guild, a Actor, ows []Overwrite) Perm {
	base := BasePerms(g, a.ID, a.RoleIDs)
	if base == ^Perm(0) {
		return base
	}
	p := base
	for _, o := range ows {
		if !o.Member && o.ID == g.ID {
			p = p&^o.Deny | o.Allow
		}
	}
	var allow, deny Perm
	for _, o := range ows {
		if o.Member || o.ID == g.ID {
			continue
		}
		for _, id := range a.RoleIDs {
			if id == o.ID {
				allow |= o.Allow
				deny |= o.Deny
			}
		}
	}
	p = p&^deny | allow
	for _, o := range ows {
		if o.Member && o.ID == a.ID {
			p = p&^o.Deny | o.Allow
		}
	}
	return p
}

// CanManageChannel checks that the actor may see and manage a channel: both
// ViewChannel and ManageChannels must hold once its overwrites are applied.
func CanManageChannel(g Guild, a Actor, ows []Overwrite) error {
	p := ChannelPerms(g, a, ows)
	if !p.Has(ViewChannel) || !p.Has(ManageChannels) {
		return deny("you cannot see or manage that channel")
	}
	return nil
}
