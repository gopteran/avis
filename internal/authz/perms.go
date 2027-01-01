// Package authz decides whether a Discord user may run an administrative
// command. It has no Discord dependency so every refusal can be unit tested.
package authz

import (
	"fmt"
	"sort"
	"strings"
)

// Perm is a Discord permission bit set.
type Perm uint64

// Permission bits as documented by Discord. Only the ones a role created
// through avis may carry are listed in permNames.
const (
	CreateInstantInvite Perm = 1 << 0
	KickMembers         Perm = 1 << 1
	BanMembers          Perm = 1 << 2
	Administrator       Perm = 1 << 3
	ManageChannels      Perm = 1 << 4
	ViewChannel         Perm = 1 << 10
	ManageGuild         Perm = 1 << 5
	ManageRoles         Perm = 1 << 28
)

// permNames maps the names accepted by /role create to bits. ADMINISTRATOR is
// deliberately absent: it can never be granted through a command.
var permNames = map[string]Perm{
	"CREATE_INSTANT_INVITE": 1 << 0,
	"KICK_MEMBERS":          1 << 1,
	"BAN_MEMBERS":           1 << 2,
	"MANAGE_CHANNELS":       1 << 4,
	"MANAGE_GUILD":          1 << 5,
	"ADD_REACTIONS":         1 << 6,
	"VIEW_AUDIT_LOG":        1 << 7,
	"PRIORITY_SPEAKER":      1 << 8,
	"STREAM":                1 << 9,
	"VIEW_CHANNEL":          1 << 10,
	"SEND_MESSAGES":         1 << 11,
	"SEND_TTS_MESSAGES":     1 << 12,
	"MANAGE_MESSAGES":       1 << 13,
	"EMBED_LINKS":           1 << 14,
	"ATTACH_FILES":          1 << 15,
	"READ_MESSAGE_HISTORY":  1 << 16,
	"MENTION_EVERYONE":      1 << 17,
	"USE_EXTERNAL_EMOJIS":   1 << 18,
	"CONNECT":               1 << 20,
	"SPEAK":                 1 << 21,
	"MUTE_MEMBERS":          1 << 22,
	"DEAFEN_MEMBERS":        1 << 23,
	"MOVE_MEMBERS":          1 << 24,
	"USE_VAD":               1 << 25,
	"CHANGE_NICKNAME":       1 << 26,
	"MANAGE_NICKNAMES":      1 << 27,
	"MANAGE_ROLES":          1 << 28,
	"MANAGE_WEBHOOKS":       1 << 29,
	"MANAGE_EMOJIS":         1 << 30,
	"MODERATE_MEMBERS":      1 << 40,
}

// Has reports whether every bit in want is set.
func (p Perm) Has(want Perm) bool { return p&want == want }

// ParsePerms turns a comma separated list of permission names into a bit set.
// Unknown names are an error, and ADMINISTRATOR is always refused.
func ParsePerms(list string) (Perm, error) {
	var out Perm
	for _, raw := range strings.Split(list, ",") {
		name := strings.ToUpper(strings.TrimSpace(raw))
		if name == "" {
			continue
		}
		if name == "ADMINISTRATOR" {
			return 0, deny("the ADMINISTRATOR permission can never be granted through a command")
		}
		bit, ok := permNames[name]
		if !ok {
			return 0, fmt.Errorf("unknown permission %q", name)
		}
		out |= bit
	}
	return out, nil
}

// PermNames returns the accepted permission names, sorted.
func PermNames() []string {
	names := make([]string, 0, len(permNames))
	for n := range permNames {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
