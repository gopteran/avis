package authz

import (
	"errors"
	"testing"
)

const (
	guildID = 1
	owner   = 100
	mod     = 101 // top role position 5, ManageRoles
	junior  = 102 // top role position 2, ManageRoles
	plain   = 103 // no permissions
	admin   = 104 // ADMINISTRATOR, top position 9
	victim  = 105
	bigBoss = 106 // role position 9, no ManageRoles

	roleEveryone = guildID
	roleMod      = 10
	roleJunior   = 11
	rolePlain    = 12
	roleAdmin    = 13
	roleLow      = 14 // position 1, SEND_MESSAGES
	roleHigh     = 15 // position 7
	roleAdminish = 16 // position 1, has ADMINISTRATOR
	roleManaged  = 17
	rolePowerful = 18 // position 1, BAN_MEMBERS
)

func testGuild() Guild {
	return Guild{ID: guildID, OwnerID: owner, Roles: []Role{
		{ID: roleEveryone, Name: "@everyone", Position: 0},
		{ID: roleMod, Name: "mod", Position: 5, Perms: ManageRoles},
		{ID: roleJunior, Name: "junior", Position: 2, Perms: ManageRoles},
		{ID: rolePlain, Name: "plain", Position: 1},
		{ID: roleAdmin, Name: "admin", Position: 9, Perms: Administrator},
		{ID: roleLow, Name: "low", Position: 1, Perms: 1 << 11},
		{ID: roleHigh, Name: "high", Position: 7},
		{ID: roleAdminish, Name: "adminish", Position: 1, Perms: Administrator},
		{ID: roleManaged, Name: "bot", Position: 1, Managed: true},
		{ID: rolePowerful, Name: "powerful", Position: 1, Perms: BanMembers},
	}}
}

func actor(id uint64, perms Perm, roles ...uint64) Actor {
	return Actor{ID: id, Perms: perms, RoleIDs: roles}
}

func wantDenied(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ErrDenied) {
		t.Fatalf("want a denial, got %v", err)
	}
}

func wantOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("want allowed, got %v", err)
	}
}

func TestRequire(t *testing.T) {
	g := testGuild()
	wantDenied(t, Require(g, actor(0, ManageRoles), ManageRoles))
	wantDenied(t, Require(g, actor(plain, 0, rolePlain), ManageRoles))
	wantDenied(t, Require(g, actor(plain, ManageChannels), ManageRoles))
	wantOK(t, Require(g, actor(mod, ManageRoles, roleMod), ManageRoles))
	wantOK(t, Require(g, actor(admin, Administrator, roleAdmin), ManageRoles))
	wantOK(t, Require(g, actor(owner, 0), ManageRoles))
}

func TestParsePerms(t *testing.T) {
	p, err := ParsePerms("send_messages, MANAGE_ROLES")
	if err != nil || p != 1<<11|ManageRoles {
		t.Fatalf("got %v, %v", p, err)
	}
	_, err = ParsePerms("SEND_MESSAGES,administrator")
	wantDenied(t, err)
	if _, err = ParsePerms("NOPE"); err == nil || errors.Is(err, ErrDenied) {
		t.Fatalf("unknown name should be a plain error, got %v", err)
	}
}

func TestCanCreateRole(t *testing.T) {
	g := testGuild()
	wantOK(t, CanCreateRole(g, actor(mod, ManageRoles|1<<11, roleMod), 1<<11))
	// no ManageRoles
	wantDenied(t, CanCreateRole(g, actor(plain, 1<<11, rolePlain), 1<<11))
	// more permissions than the actor has
	wantDenied(t, CanCreateRole(g, actor(mod, ManageRoles, roleMod), BanMembers))
	// ADMINISTRATOR is refused for everyone, including admins and the owner
	wantDenied(t, CanCreateRole(g, actor(mod, ManageRoles|Administrator, roleMod), Administrator))
	wantDenied(t, CanCreateRole(g, actor(admin, Administrator, roleAdmin), Administrator|1<<11))
	wantDenied(t, CanCreateRole(g, actor(owner, ^Perm(0)), Administrator))
	// actor has ManageRoles but no role above position 1
	wantDenied(t, CanCreateRole(g, actor(plain, ManageRoles, rolePlain), 0))
	// administrators and owner may pass on what they hold, except ADMINISTRATOR
	wantOK(t, CanCreateRole(g, actor(admin, Administrator, roleAdmin), BanMembers))
	wantOK(t, CanCreateRole(g, actor(owner, 0), BanMembers))
}

func TestCanDeleteRole(t *testing.T) {
	g := testGuild()
	wantOK(t, CanDeleteRole(g, actor(mod, ManageRoles, roleMod), rolePlain))
	wantDenied(t, CanDeleteRole(g, actor(plain, 0, rolePlain), roleLow))             // no permission
	wantDenied(t, CanDeleteRole(g, actor(mod, ManageRoles, roleMod), roleHigh))      // above the actor
	wantDenied(t, CanDeleteRole(g, actor(mod, ManageRoles, roleMod), roleMod))       // equal to the actor's top
	wantDenied(t, CanDeleteRole(g, actor(owner, 0), roleEveryone))                   // @everyone
	wantDenied(t, CanDeleteRole(g, actor(owner, 0), roleManaged))                    // managed
	wantDenied(t, CanDeleteRole(g, actor(mod, ManageRoles, roleMod), 999))           // unknown
	wantOK(t, CanDeleteRole(g, actor(owner, 0), roleAdmin))                          // owner outranks all
	wantDenied(t, CanDeleteRole(g, actor(junior, ManageRoles, roleJunior), roleMod)) // above
}

func TestCanGiveRole(t *testing.T) {
	g := testGuild()
	m := actor(mod, ManageRoles|1<<11, roleMod)
	wantOK(t, CanGiveRole(g, m, roleLow, victim, []uint64{rolePlain}))
	// role above the actor's highest role
	wantDenied(t, CanGiveRole(g, m, roleHigh, victim, nil))
	// role with ADMINISTRATOR, even for an administrator and for the owner
	wantDenied(t, CanGiveRole(g, actor(admin, Administrator, roleAdmin), roleAdminish, victim, nil))
	wantDenied(t, CanGiveRole(g, actor(owner, 0), roleAdminish, victim, nil))
	wantDenied(t, CanGiveRole(g, actor(owner, 0), roleAdmin, victim, nil))
	// role carries a permission the actor lacks
	wantDenied(t, CanGiveRole(g, m, rolePowerful, victim, nil))
	// no permission
	wantDenied(t, CanGiveRole(g, actor(plain, 0, rolePlain), roleLow, victim, nil))
	// @everyone, managed, unknown
	wantDenied(t, CanGiveRole(g, m, roleEveryone, victim, nil))
	wantDenied(t, CanGiveRole(g, m, roleManaged, victim, nil))
	wantDenied(t, CanGiveRole(g, m, 999, victim, nil))
	// target outranks or equals the actor
	wantDenied(t, CanGiveRole(g, m, roleLow, bigBoss, []uint64{roleAdmin}))
	wantDenied(t, CanGiveRole(g, m, roleLow, bigBoss, []uint64{roleMod}))
	wantDenied(t, CanGiveRole(g, m, roleLow, owner, nil))
	wantDenied(t, CanGiveRole(g, m, roleLow, 0, nil))
	// self-assignment is checked like any other
	wantDenied(t, CanGiveRole(g, m, roleHigh, mod, []uint64{roleMod}))
	wantOK(t, CanGiveRole(g, m, roleLow, mod, []uint64{roleMod}))
	// the owner may give ordinary roles to anyone
	wantOK(t, CanGiveRole(g, actor(owner, 0), roleHigh, victim, []uint64{roleAdmin}))
}

func TestCanTakeRole(t *testing.T) {
	g := testGuild()
	m := actor(mod, ManageRoles, roleMod)
	wantOK(t, CanTakeRole(g, m, roleLow, victim, []uint64{roleLow}))
	wantDenied(t, CanTakeRole(g, m, roleHigh, victim, []uint64{roleHigh}))
	wantDenied(t, CanTakeRole(g, actor(plain, 0, rolePlain), roleLow, victim, nil))
	wantDenied(t, CanTakeRole(g, m, roleLow, bigBoss, []uint64{roleAdmin}))
	wantDenied(t, CanTakeRole(g, m, roleManaged, victim, nil))
}

func TestBasePermsIgnoresChannelOverwrites(t *testing.T) {
	g := testGuild()
	if p := BasePerms(g, plain, []uint64{rolePlain}); p != 0 {
		t.Fatalf("plain member has %v", p)
	}
	if p := BasePerms(g, mod, []uint64{roleMod}); p != ManageRoles {
		t.Fatalf("mod has %v", p)
	}
	if p := BasePerms(g, admin, []uint64{roleAdmin}); p != ^Perm(0) {
		t.Fatalf("admin has %v", p)
	}
	if p := BasePerms(g, owner, nil); p != ^Perm(0) {
		t.Fatalf("owner has %v", p)
	}
}

func TestChannelPerms(t *testing.T) {
	g := testGuild()
	a := actor(mod, 0, roleMod)
	// @everyone deny, role allow, member deny: applied in that order.
	ows := []Overwrite{
		{ID: guildID, Deny: ViewChannel},
		{ID: roleMod, Allow: ViewChannel},
		{ID: mod, Member: true, Deny: ViewChannel},
	}
	if ChannelPerms(g, a, ows[:2]).Has(ViewChannel) == false {
		t.Error("role allow should beat @everyone deny")
	}
	if ChannelPerms(g, a, ows).Has(ViewChannel) {
		t.Error("member deny should win")
	}
	wantDenied(t, CanManageChannel(g, a, nil)) // mod has no ManageChannels
	wantOK(t, CanManageChannel(g, actor(admin, 0, roleAdmin), []Overwrite{{ID: guildID, Deny: ViewChannel}}))
	// Manage Channels that exists only through an overwrite is not enough
	// without ViewChannel, and the other way round.
	onlyManage := []Overwrite{{ID: guildID, Deny: ViewChannel}, {ID: roleMod, Allow: ManageChannels}}
	wantDenied(t, CanManageChannel(g, a, onlyManage))
	both := []Overwrite{{ID: roleMod, Allow: ManageChannels | ViewChannel}}
	wantOK(t, CanManageChannel(g, a, both))
}
