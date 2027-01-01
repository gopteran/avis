package discordbot

import (
	"github.com/disgoorg/disgo/gateway"

	"github.com/gopteran/avis/internal/requirements"
)

// Intents is the gateway intent set avis connects with. Slash commands need
// no privileged intents. main uses this value, so it cannot drift.
const Intents = gateway.IntentGuilds

// Needs is what avis needs from Discord, published with every release. Adding
// an entry makes the updater wait for a human to approve the release.
var Needs = requirements.Requirements{
	Intents: []string{"GUILDS"},
	// MANAGE_ROLES: /role create|delete|add|remove. MANAGE_CHANNELS: /channel create|delete.
	Permissions: []string{"MANAGE_CHANNELS", "MANAGE_ROLES"},
}.Normalize()
