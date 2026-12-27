package cli

import (
	"strings"
	"testing"

	"eden/shared"
)

func TestParseMessageArgs(t *testing.T) {
	pos, why, err := parseMessageArgs([]string{"agent-a", "-m", "add retry"})
	if err != nil {
		t.Fatal(err)
	}
	if len(pos) != 1 || pos[0] != "agent-a" || why != "add retry" {
		t.Fatalf("got pos=%v why=%q", pos, why)
	}
}

func TestParseResolution(t *testing.T) {
	res, err := parseResolution("cf-file=a")
	if err != nil {
		t.Fatal(err)
	}
	if res.ConflictID != "cf-file" || res.Choice != "a" {
		t.Fatalf("got %+v", res)
	}
	if _, err := parseResolution("cf-file=custom"); err == nil {
		t.Fatal("expected invalid choice error")
	}
}

func TestChangeLines(t *testing.T) {
	before := "aaa"
	after := "bbb"
	cs := shared.ChangeSet{
		Files: []shared.FileChange{
			{Path: "src/checkout.js", Before: &before, After: &after},
			{Path: "new.js", After: &after},
		},
		Services: []shared.ServiceChange{{Name: "worker", Action: shared.ServiceAdded}},
	}
	lines := changeLines(cs)
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"modified: src/checkout.js", "added: new.js", "service: worker (added)"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in:\n%s", want, joined)
		}
	}
	if !strings.Contains(changeCounts(cs), "files=2") {
		t.Fatalf("bad counts: %s", changeCounts(cs))
	}
}
