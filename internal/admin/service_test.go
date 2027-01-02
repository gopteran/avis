package admin

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/gopteran/avis/internal/authz"
	"github.com/gopteran/avis/internal/store"
)

const (
	gid      = 1
	otherGID = 2
	ownerID  = 100
	modID    = 101
	userID   = 102
	targetID = 103
)

type fake struct {
	guild    authz.Guild
	members  map[uint64][]uint64
	channels map[uint64]Channel
	listed   []Channel
	calls    []string
	failOn   string
}

func (f *fake) rec(s string) error {
	f.calls = append(f.calls, s)
	if f.failOn == s {
		return errors.New("boom")
	}
	return nil
}

func (f *fake) Guild(context.Context, uint64) (authz.Guild, error) { return f.guild, f.rec("guild") }
func (f *fake) MemberRoles(_ context.Context, _, u uint64) ([]uint64, error) {
	return f.members[u], f.rec("member")
}
func (f *fake) CreateRole(_ context.Context, _ uint64, n string, _ authz.Perm, _ int) (authz.Role, error) {
	return authz.Role{ID: 99, Name: n}, f.rec("createRole")
}
func (f *fake) DeleteRole(context.Context, uint64, uint64) error      { return f.rec("deleteRole") }
func (f *fake) AddRole(context.Context, uint64, uint64, uint64) error { return f.rec("addRole") }
func (f *fake) RemoveRole(context.Context, uint64, uint64, uint64) error {
	return f.rec("removeRole")
}
func (f *fake) Channels(context.Context, uint64) ([]Channel, error) {
	return f.listed, f.rec("channels")
}
func (f *fake) Channel(_ context.Context, id uint64) (Channel, error) {
	c, ok := f.channels[id]
	if !ok {
		return Channel{}, errors.New("not found")
	}
	return c, f.rec("channel")
}
func (f *fake) CreateChannel(_ context.Context, _ uint64, _ ChannelKind, n string) (Channel, error) {
	return Channel{ID: 77, Name: n}, f.rec("createChannel")
}
func (f *fake) DeleteChannel(context.Context, uint64) error { return f.rec("deleteChannel") }

func (f *fake) mutated() bool {
	for _, c := range f.calls {
		switch c {
		case "createRole", "deleteRole", "addRole", "removeRole", "createChannel", "deleteChannel":
			return true
		}
	}
	return false
}

func newFake() *fake {
	return &fake{
		guild: authz.Guild{ID: gid, OwnerID: ownerID, Roles: []authz.Role{
			{ID: gid, Name: "@everyone"},
			{ID: 10, Name: "mod", Position: 5, Perms: authz.ManageRoles | authz.ManageChannels | authz.ViewChannel | 1<<11},
			{ID: 11, Name: "low", Position: 1},
			{ID: 12, Name: "admin", Position: 9, Perms: authz.Administrator},
		}},
		members:  map[uint64][]uint64{targetID: {11}},
		channels: map[uint64]Channel{50: {ID: 50, GuildID: gid, Name: "x"}, 51: {ID: 51, GuildID: otherGID, Name: "y"}},
	}
}

func newSvc(f *fake) *Service {
	return New(f, []uint64{gid}, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func modReq() Request {
	return Request{GuildID: gid, ChannelID: 40, Actor: authz.Actor{ID: modID,
		Perms: authz.ManageRoles | authz.ManageChannels | 1<<11, RoleIDs: []uint64{10}}}
}

func userReq() Request {
	return Request{GuildID: gid, ChannelID: 40, Actor: authz.Actor{ID: userID}}
}

func denied(t *testing.T, f *fake, err error) {
	t.Helper()
	if !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("want denial, got %v", err)
	}
	if f.mutated() {
		t.Fatalf("a denied command still changed Discord: %v", f.calls)
	}
}

func TestGuildNotConfigured(t *testing.T) {
	ctx := context.Background()
	for _, gidTry := range []uint64{0, otherGID} {
		f := newFake()
		s := newSvc(f)
		r := modReq()
		r.GuildID = gidTry
		_, err := s.CreateRole(ctx, r, "x", "", "")
		denied(t, f, err)
		_, err = s.DeleteRole(ctx, r, 11)
		denied(t, f, err)
		_, err = s.GiveRole(ctx, r, 11, targetID, false)
		denied(t, f, err)
		_, err = s.CreateChannel(ctx, r, KindText, "x")
		denied(t, f, err)
		_, err = s.DeleteChannel(ctx, r, 50)
		denied(t, f, err)
		_, err = s.ListChannels(ctx, r)
		denied(t, f, err)
		_, err = s.ListRoles(ctx, r)
		denied(t, f, err)
		if len(f.calls) != 0 {
			t.Fatalf("unconfigured guild reached Discord: %v", f.calls)
		}
	}
}

func TestMemberWithoutPermissionsIsRefused(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	s := newSvc(f)
	r := userReq()
	_, err := s.CreateRole(ctx, r, "x", "", "")
	denied(t, f, err)
	_, err = s.DeleteRole(ctx, r, 11)
	denied(t, f, err)
	_, err = s.GiveRole(ctx, r, 11, targetID, false)
	denied(t, f, err)
	_, err = s.GiveRole(ctx, r, 11, targetID, true)
	denied(t, f, err)
	_, err = s.CreateChannel(ctx, r, KindText, "x")
	denied(t, f, err)
	_, err = s.DeleteChannel(ctx, r, 50)
	denied(t, f, err)
	_, err = s.ListChannels(ctx, r)
	denied(t, f, err)
	_, err = s.ListRoles(ctx, r)
	denied(t, f, err)
}

func TestAdministratorCannotBeGranted(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	s := newSvc(f)
	_, err := s.CreateRole(ctx, modReq(), "x", "SEND_MESSAGES,ADMINISTRATOR", "")
	denied(t, f, err)
	// a role that already carries ADMINISTRATOR cannot be given, even by the owner
	r := Request{GuildID: gid, ChannelID: 40, Actor: authz.Actor{ID: ownerID, Perms: ^authz.Perm(0)}}
	_, err = s.GiveRole(ctx, r, 12, targetID, false)
	denied(t, f, err)
}

func TestRoleHierarchy(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	s := newSvc(f)
	_, err := s.GiveRole(ctx, modReq(), 12, targetID, false) // role above the mod
	denied(t, f, err)
	_, err = s.DeleteRole(ctx, modReq(), 12)
	denied(t, f, err)
}

func TestUnknownTargetMemberIsRefused(t *testing.T) {
	f := newFake()
	f.failOn = "member"
	_, err := newSvc(f).GiveRole(context.Background(), modReq(), 11, targetID, false)
	denied(t, f, err)
}

func TestChannelRefusals(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	s := newSvc(f)
	if _, err := s.DeleteChannel(ctx, modReq(), 40); err == nil || f.mutated() {
		t.Fatalf("deleting the current channel must fail, got %v", err)
	}
	_, err := s.DeleteChannel(ctx, modReq(), 51) // other guild
	denied(t, f, err)
	_, err = s.DeleteChannel(ctx, modReq(), 999) // unknown
	denied(t, f, err)
}

func TestInputValidation(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	s := newSvc(f)
	for _, name := range []string{"", "   ", strings.Repeat("a", 101), "a\nb"} {
		if _, err := s.CreateRole(ctx, modReq(), name, "", ""); err == nil {
			t.Errorf("role name %q accepted", name)
		}
		if _, err := s.CreateChannel(ctx, modReq(), KindText, name); err == nil {
			t.Errorf("channel name %q accepted", name)
		}
	}
	if _, err := s.CreateRole(ctx, modReq(), "x", "NOT_A_PERM", ""); err == nil {
		t.Error("unknown permission accepted")
	}
	if _, err := s.CreateRole(ctx, modReq(), "x", "", "red"); err == nil {
		t.Error("bad color accepted")
	}
	if _, err := s.CreateChannel(ctx, modReq(), "forum", "x"); err == nil {
		t.Error("bad channel type accepted")
	}
	if f.mutated() {
		t.Fatalf("invalid input reached Discord: %v", f.calls)
	}
}

func TestAllowedCommands(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	s := newSvc(f)
	if _, err := s.CreateRole(ctx, modReq(), " helpers ", "SEND_MESSAGES", "#00ff99"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GiveRole(ctx, modReq(), 11, targetID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GiveRole(ctx, modReq(), 11, targetID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteRole(ctx, modReq(), 11); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateChannel(ctx, modReq(), KindVoice, "talk"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteChannel(ctx, modReq(), 50); err != nil {
		t.Fatal(err)
	}
}

func TestMessage(t *testing.T) {
	if m := Message(&authz.DeniedError{Reason: "no"}); !strings.Contains(m, "no") {
		t.Error(m)
	}
	if m := Message(errors.New("secret internals")); strings.Contains(m, "secret") {
		t.Error("internal error leaked to the user")
	}
}

func TestParseColor(t *testing.T) {
	for in, want := range map[string]int{"": 0, "#ff0000": 0xff0000, "00FF99": 0x00ff99} {
		if got, err := ParseColor(in); err != nil || got != want {
			t.Errorf("%q: %v %v", in, got, err)
		}
	}
	for _, in := range []string{"#fff", "#gggggg", "1234567"} {
		if _, err := ParseColor(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

// A user without server-wide permissions who was handed Manage Channels and
// Manage Roles through a channel overwrite: Discord reports those in
// Actor.Perms for that channel, but the service must ignore them.
func TestChannelOverwritePermsAreIgnored(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	s := newSvc(f)
	r := Request{GuildID: gid, ChannelID: 40, Actor: authz.Actor{ID: userID,
		Perms: authz.ManageChannels | authz.ManageRoles | authz.ViewChannel}}
	_, err := s.CreateChannel(ctx, r, KindText, "x")
	denied(t, f, err)
	_, err = s.DeleteChannel(ctx, r, 50)
	denied(t, f, err)
	_, err = s.ListChannels(ctx, r)
	denied(t, f, err)
	_, err = s.CreateRole(ctx, r, "x", "", "")
	denied(t, f, err)
	_, err = s.ListRoles(ctx, r)
	denied(t, f, err)
}

func TestPrivateChannels(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	// 52 hides itself from @everyone; the mod role (10) is not let back in.
	f.channels[52] = Channel{ID: 52, GuildID: gid, Name: "secret-room", Overwrites: []authz.Overwrite{
		{ID: gid, Deny: authz.ViewChannel},
	}}
	// 53 hides itself from the mod role only.
	f.channels[53] = Channel{ID: 53, GuildID: gid, Name: "hidden-from-mod", Overwrites: []authz.Overwrite{
		{ID: 10, Deny: authz.ViewChannel},
	}}
	s := newSvc(f)
	_, err := s.DeleteChannel(ctx, modReq(), 52)
	denied(t, f, err)
	_, err = s.DeleteChannel(ctx, modReq(), 53)
	denied(t, f, err)

	// Listing leaves hidden channels out.
	f.listed = []Channel{f.channels[50], f.channels[52], f.channels[53]}
	out, err := s.ListChannels(ctx, modReq())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "secret-room") || strings.Contains(out, "hidden-from-mod") || !strings.Contains(out, "50") {
		t.Fatalf("list leaked or lost channels:\n%s", out)
	}

	// The owner is never locked out.
	o := Request{GuildID: gid, ChannelID: 40, Actor: authz.Actor{ID: ownerID}}
	if _, err = s.DeleteChannel(ctx, o, 52); err != nil {
		t.Fatal(err)
	}
}

func TestGateStopsCommandsBeforeDiscord(t *testing.T) {
	f := newFake()
	s := newSvc(f)
	s.SetGate(func(context.Context) error { return &UserError{Msg: "not approved"} })
	_, err := s.CreateRole(context.Background(), modReq(), "x", "", "")
	if err == nil || Message(err) != "not approved" {
		t.Fatalf("err = %v", err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("gate did not stop before Discord: %v", f.calls)
	}
}

func TestCommandsEndUpInChangeLog(t *testing.T) {
	f := newFake()
	s := newSvc(f)
	var got []store.Entry
	s.SetRecorder(func(_ context.Context, e store.Entry) error { got = append(got, e); return nil })
	ctx := context.Background()
	if _, err := s.CreateRole(ctx, modReq(), "helper", "", ""); err != nil {
		t.Fatal(err)
	}
	_, _ = s.DeleteRole(ctx, userReq(), 11) // denied
	if len(got) != 2 {
		t.Fatalf("entries = %+v", got)
	}
	if got[0].Action != "role.create" || got[0].ActorID != modID || got[0].TargetID != 99 || got[0].Reason != "ok" {
		t.Fatalf("create entry = %+v", got[0])
	}
	if got[1].Action != "role.delete" || got[1].Reason != "denied" {
		t.Fatalf("denied entry = %+v", got[1])
	}
}
