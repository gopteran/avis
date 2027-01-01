package discordbot

import (
	"slices"
	"testing"

	"github.com/disgoorg/disgo/gateway"
)

// Needs must cover what the code really uses.
func TestNeedsMatchCode(t *testing.T) {
	if Intents != gateway.IntentGuilds {
		t.Fatal("Intents changed: update Needs.Intents and the README")
	}
	if !slices.Equal(Needs.Intents, []string{"GUILDS"}) {
		t.Fatalf("Needs.Intents = %v", Needs.Intents)
	}
	for _, want := range []string{"MANAGE_ROLES", "MANAGE_CHANNELS"} {
		if !slices.Contains(Needs.Permissions, want) {
			t.Errorf("Needs.Permissions lacks %s", want)
		}
	}
	// Every command's default permission must be declared.
	names := map[string]string{"role": "MANAGE_ROLES", "channel": "MANAGE_CHANNELS"}
	for _, c := range Commands() {
		if want, ok := names[c.CommandName()]; ok && !slices.Contains(Needs.Permissions, want) {
			t.Errorf("command %s needs %s", c.CommandName(), want)
		}
	}
}
