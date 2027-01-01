package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/cridiv/Eden/shared"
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

func TestPrintLog(t *testing.T) {
	base := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	resp := shared.SessionHistoryResponse{
		Commits: []shared.Commit{
			{ID: "c_1", Why: "base", Tests: shared.TestUnknown, CreatedAt: base},
			{ID: "c_2", Why: "retry checkout", Tests: shared.TestPassed, CreatedAt: base.Add(time.Minute)},
		},
		Checkpoints: []shared.Checkpoint{
			{ID: "cp_1", CommitID: "c_1", PointID: "pnt_1", Complete: true},
			{ID: "cp_2", CommitID: "c_2", PointID: "pnt_2", Complete: true},
			{ID: "cp_orphan", CommitID: "c_missing", PointID: "pnt_9", Complete: false},
		},
	}

	var out bytes.Buffer
	printLog(&out, resp, true)
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("oneline lines = %q", lines)
	}
	if !strings.HasPrefix(lines[0], "c_2  passed  retry checkout") {
		t.Fatalf("first line = %q, want newest commit first", lines[0])
	}
	if !strings.Contains(lines[0], "point=pnt_2") {
		t.Fatalf("commit line missing point: %q", lines[0])
	}
	if lines[1] != "c_1  unknown  base  point=pnt_1" {
		t.Fatalf("second line = %q", lines[1])
	}
	if !strings.Contains(lines[2], "cp_orphan") || !strings.Contains(lines[2], "incomplete") {
		t.Fatalf("orphan checkpoint line = %q", lines[2])
	}

	out.Reset()
	printLog(&out, resp, false)
	text := out.String()
	for _, want := range []string{
		"commit=c_2  tests=passed",
		"why: retry checkout",
		"checkpoint cp_1  point=pnt_1  complete",
		"checkpoint cp_2  point=pnt_2  complete",
		"commit=c_1  tests=unknown",
		"why: base",
		"cp_orphan",
		"incomplete",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("verbose log missing %q:\n%s", want, text)
		}
	}
	if strings.Index(text, "retry checkout") > strings.Index(text, "why: base") {
		t.Fatalf("verbose log should list newest commit first:\n%s", text)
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
