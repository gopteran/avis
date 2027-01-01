// Package requirements describes what avis needs from Discord. Release
// tooling publishes it and the updater compares it with the installed
// version: a release that needs more waits for a human.
package requirements

import (
	"encoding/json"
	"fmt"
	"slices"
)

// Requirements are the gateway intents and the server permissions the bot
// needs. Names only; both lists are sorted.
type Requirements struct {
	Intents     []string `json:"intents"`
	Permissions []string `json:"permissions"`
}

// Normalize sorts and deduplicates both lists.
func (r Requirements) Normalize() Requirements {
	norm := func(in []string) []string {
		out := slices.Clone(in)
		slices.Sort(out)
		out = slices.Compact(out)
		if out == nil {
			out = []string{}
		}
		return out
	}
	return Requirements{Intents: norm(r.Intents), Permissions: norm(r.Permissions)}
}

// Added returns what next needs that r does not, as "intent X" and
// "permission X" entries.
func (r Requirements) Added(next Requirements) []string {
	var out []string
	for _, i := range next.Intents {
		if !slices.Contains(r.Intents, i) {
			out = append(out, "intent "+i)
		}
	}
	for _, p := range next.Permissions {
		if !slices.Contains(r.Permissions, p) {
			out = append(out, "permission "+p)
		}
	}
	return out
}

// Parse decodes the JSON form.
func Parse(data []byte) (Requirements, error) {
	var r Requirements
	if err := json.Unmarshal(data, &r); err != nil {
		return Requirements{}, fmt.Errorf("parse requirements: %w", err)
	}
	return r.Normalize(), nil
}

// JSON encodes the requirements.
func (r Requirements) JSON() ([]byte, error) {
	return json.MarshalIndent(r.Normalize(), "", "  ")
}
