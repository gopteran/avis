package discordbot

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/disgoorg/disgo/discord"
)

func TestCommandsAreGuildOnlyAndGated(t *testing.T) {
	cmds := Commands()
	if len(cmds) == 0 {
		t.Fatal("no commands")
	}
	for _, c := range cmds {
		sc, ok := c.(discord.SlashCommandCreate)
		if !ok {
			t.Fatalf("%T is not a slash command", c)
		}
		if len(sc.Contexts) != 1 || sc.Contexts[0] != discord.InteractionContextTypeGuild {
			t.Errorf("%s must be guild only", sc.Name)
		}
		if sc.DefaultMemberPermissions.IsZero() {
			t.Errorf("%s has no default member permissions", sc.Name)
		}
		if _, err := json.Marshal(sc); err != nil {
			t.Errorf("%s: %v", sc.Name, err)
		}
	}
}

func TestTruncateKeepsUTF8(t *testing.T) {
	s := strings.Repeat("é", 20) // two bytes each
	for n := 1; n < 40; n++ {
		if out := truncate(s, n); !utf8.ValidString(out) {
			t.Fatalf("n=%d gives invalid UTF-8: %q", n, out)
		}
	}
	if truncate("short", 10) != "short" {
		t.Error("short strings must be unchanged")
	}
}
