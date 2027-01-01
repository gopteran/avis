package requirements

import (
	"slices"
	"testing"
)

func TestAdded(t *testing.T) {
	old := Requirements{Intents: []string{"GUILDS"}, Permissions: []string{"MANAGE_ROLES"}}
	if got := old.Added(old); len(got) != 0 {
		t.Fatalf("same requirements: got %v", got)
	}
	less := Requirements{Intents: []string{"GUILDS"}}
	if got := old.Added(less); len(got) != 0 {
		t.Fatalf("fewer requirements: got %v", got)
	}
	more := Requirements{Intents: []string{"GUILDS", "GUILD_MEMBERS"}, Permissions: []string{"MANAGE_ROLES", "KICK_MEMBERS"}}
	want := []string{"intent GUILD_MEMBERS", "permission KICK_MEMBERS"}
	if got := old.Added(more); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRoundTrip(t *testing.T) {
	in := Requirements{Intents: []string{"B", "A", "A"}}
	data, err := in.JSON()
	if err != nil {
		t.Fatal(err)
	}
	out, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(out.Intents, []string{"A", "B"}) || out.Permissions == nil {
		t.Fatalf("got %+v", out)
	}
	if _, err := Parse([]byte("nope")); err == nil {
		t.Fatal("expected error")
	}
}
