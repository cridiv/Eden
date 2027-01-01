package cli

import (
	"context"
	"strings"
	"testing"

	sessiondpb "github.com/cridiv/Eden/platform/internal/sessiond/pb"
)

func TestForkFromPointID(t *testing.T) {
	f := newMergeFake()
	id, err := forkFromRef(context.Background(), f, "pnt_abc", "", "new-fork")
	if err != nil {
		t.Fatalf("forkFromRef: %v", err)
	}
	if id != "mch_merged" {
		t.Fatalf("fork id = %q", id)
	}
	assertCalls(t, f.calls, []string{"fork:pnt_abc:new-fork"})
}

func TestForkFromCheckpointID(t *testing.T) {
	f := newMergeFake()
	id, err := forkFromRef(context.Background(), f, "cp_base", "fork-a", "new-fork")
	if err != nil {
		t.Fatalf("forkFromRef: %v", err)
	}
	if id != "mch_merged" {
		t.Fatalf("fork id = %q", id)
	}
	assertCalls(t, f.calls, []string{
		sessiondCall(sessiondpb.Sessiond_Checkpoint_FullMethodName, "mch_a"),
		"fork:pnt_base:new-fork",
	})
}

func TestForkFromCheckpointNeedsProxy(t *testing.T) {
	f := newMergeFake()
	_, err := forkFromRef(context.Background(), f, "cp_base", "", "new-fork")
	if err == nil || !strings.Contains(err.Error(), "--machine") {
		t.Fatalf("err = %v, want proxy error", err)
	}
	assertCalls(t, f.calls, nil)
}

func TestForkFromCheckpointWithoutPoint(t *testing.T) {
	f := newMergeFake()
	f.basePoint = ""
	_, err := forkFromRef(context.Background(), f, "cp_base", "fork-a", "new-fork")
	if err == nil || !strings.Contains(err.Error(), "no Virtax point") {
		t.Fatalf("err = %v", err)
	}
	assertCalls(t, f.calls, []string{
		sessiondCall(sessiondpb.Sessiond_Checkpoint_FullMethodName, "mch_a"),
	})
}
