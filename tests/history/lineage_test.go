package history_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cridiv/Eden/history"
	"github.com/cridiv/Eden/shared"
)

func strPtr(s string) *string { return &s }

func requireAPIErrorCode(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected APIError %q, got nil", wantCode)
	}
	var apiErr shared.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected shared.APIError %q, got %T: %v", wantCode, err, err)
	}
	if apiErr.Code != wantCode {
		t.Fatalf("expected APIError code %q, got %q (%s)", wantCode, apiErr.Code, apiErr.Message)
	}
}

func TestFindCommonBaseFixtures(t *testing.T) {
	ctx := context.Background()
	db, err := history.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	base := loadFixture(t, "base.json")
	forkA := loadFixture(t, "fork-a.json")
	forkB := loadFixture(t, "fork-b.json")

	for _, f := range []shared.Fixture{base, forkA, forkB} {
		for _, c := range f.Commits {
			if err := db.SaveCommit(ctx, c); err != nil {
				t.Fatalf("SaveCommit %s: %v", c.ID, err)
			}
		}
		for _, cp := range f.Checkpoints {
			if err := db.SaveCheckpoint(ctx, cp); err != nil {
				t.Fatalf("SaveCheckpoint %s: %v", cp.ID, err)
			}
		}
	}

	// Test both checkpoint IDs and machine IDs.
	pairs := [][2]string{
		{"cp-a", "cp-b"},
		{"vm-agent-a", "vm-agent-b"},
	}
	for _, p := range pairs {
		res, err := history.FindCommonBase(ctx, db, p[0], p[1])
		if err != nil {
			t.Fatalf("FindCommonBase(%s, %s): %v", p[0], p[1], err)
		}
		if res.Base.ID != "cp-base" {
			t.Fatalf("(%s, %s) base = %q, want cp-base", p[0], p[1], res.Base.ID)
		}
		if len(res.CommitsA) != 1 || res.CommitsA[0].ID != "c2" {
			t.Fatalf("(%s, %s) commitsA = %+v, want [c2]", p[0], p[1], res.CommitsA)
		}
		if len(res.CommitsB) != 1 || res.CommitsB[0].ID != "c3" {
			t.Fatalf("(%s, %s) commitsB = %+v, want [c3]", p[0], p[1], res.CommitsB)
		}
	}
}

func TestFindCommonBaseMultiCommitAndNestedFork(t *testing.T) {
	ctx := context.Background()
	db, err := history.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	t0 := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

	save := func(c shared.Commit) {
		t.Helper()
		if err := db.SaveCommit(ctx, c); err != nil {
			t.Fatalf("SaveCommit %s: %v", c.ID, err)
		}
	}
	saveCP := func(cp shared.Checkpoint) {
		t.Helper()
		if err := db.SaveCheckpoint(ctx, cp); err != nil {
			t.Fatalf("SaveCheckpoint %s: %v", cp.ID, err)
		}
	}

	// Base machine: c1 -> cp-base
	save(shared.Commit{ID: "c1", MachineID: "vm-base", Actor: "setup", Why: "base", Tests: shared.TestPassed, CreatedAt: t0})
	saveCP(shared.Checkpoint{ID: "cp-base", CommitID: "c1", MachineID: "vm-base", PointID: "pt-base", Complete: true, CreatedAt: t0})

	// vm-agent-a forks from cp-base, makes c2 -> c3 (cp-a1), then c4 (cp-a2).
	// Mimic real sessiond by keeping cp-a2.ParentCheckpointID pointing to cp-base.
	save(shared.Commit{ID: "c2", MachineID: "vm-agent-a", Parent: strPtr("c1"), Actor: "a", Why: "step 1", Tests: shared.TestPassed, CreatedAt: t0.Add(1 * time.Minute)})
	save(shared.Commit{ID: "c3", MachineID: "vm-agent-a", Parent: strPtr("c2"), Actor: "a", Why: "step 2", Tests: shared.TestPassed, CreatedAt: t0.Add(2 * time.Minute)})
	saveCP(shared.Checkpoint{ID: "cp-a1", CommitID: "c3", MachineID: "vm-agent-a", PointID: "pt-a1", ParentCheckpointID: strPtr("cp-base"), Complete: true, CreatedAt: t0.Add(2 * time.Minute)})

	save(shared.Commit{ID: "c4", MachineID: "vm-agent-a", Parent: strPtr("c3"), Actor: "a", Why: "step 3", Tests: shared.TestPassed, CreatedAt: t0.Add(3 * time.Minute)})
	saveCP(shared.Checkpoint{ID: "cp-a2", CommitID: "c4", MachineID: "vm-agent-a", PointID: "pt-a2", ParentCheckpointID: strPtr("cp-base"), Complete: true, CreatedAt: t0.Add(3 * time.Minute)})

	// vm-sub forks from cp-a1 and seals cp-sub with commit c5 (Parent nil, mimicking real sessiond).
	if err := db.RecordMachine(ctx, history.Machine{ID: "vm-sub", ParentCheckpointID: strPtr("cp-a1"), CreatedAt: t0.Add(4 * time.Minute)}); err != nil {
		t.Fatalf("RecordMachine vm-sub: %v", err)
	}
	save(shared.Commit{ID: "c5", MachineID: "vm-sub", Actor: "sub", Why: "sub fork edit", Tests: shared.TestPassed, CreatedAt: t0.Add(4 * time.Minute)})
	saveCP(shared.Checkpoint{ID: "cp-sub", CommitID: "c5", MachineID: "vm-sub", PointID: "pt-sub", ParentCheckpointID: strPtr("cp-a1"), Complete: true, CreatedAt: t0.Add(4 * time.Minute)})

	res, err := history.FindCommonBase(ctx, db, "vm-agent-a", "vm-sub")
	if err != nil {
		t.Fatalf("FindCommonBase(vm-agent-a, vm-sub): %v", err)
	}
	if res.Base.ID != "cp-a1" {
		t.Fatalf("base = %q, want cp-a1", res.Base.ID)
	}
	if len(res.CommitsA) != 1 || res.CommitsA[0].ID != "c4" {
		t.Fatalf("commitsA = %+v, want [c4]", res.CommitsA)
	}
	if len(res.CommitsB) != 1 || res.CommitsB[0].ID != "c5" {
		t.Fatalf("commitsB = %+v, want [c5]", res.CommitsB)
	}

	// Ancestor vs descendant: cp-a1 vs cp-base.
	ancRes, err := history.FindCommonBase(ctx, db, "cp-a1", "cp-base")
	if err != nil {
		t.Fatalf("FindCommonBase(cp-a1, cp-base): %v", err)
	}
	if ancRes.Base.ID != "cp-base" {
		t.Fatalf("base = %q, want cp-base", ancRes.Base.ID)
	}
	if len(ancRes.CommitsA) != 2 || ancRes.CommitsA[0].ID != "c2" || ancRes.CommitsA[1].ID != "c3" {
		t.Fatalf("commitsA = %+v, want [c2, c3]", ancRes.CommitsA)
	}
	if len(ancRes.CommitsB) != 0 {
		t.Fatalf("commitsB = %+v, want []", ancRes.CommitsB)
	}
}

func TestFindCommonBaseUnrelatedMachines(t *testing.T) {
	ctx := context.Background()
	db, err := history.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	t0 := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

	_ = db.SaveCommit(ctx, shared.Commit{ID: "cx", MachineID: "vm-x", Actor: "x", Why: "init x", Tests: shared.TestPassed, CreatedAt: t0})
	_ = db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-x", CommitID: "cx", MachineID: "vm-x", PointID: "pt-x", Complete: true, CreatedAt: t0})

	_ = db.SaveCommit(ctx, shared.Commit{ID: "cy", MachineID: "vm-y", Actor: "y", Why: "init y", Tests: shared.TestPassed, CreatedAt: t0})
	_ = db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-y", CommitID: "cy", MachineID: "vm-y", PointID: "pt-y", Complete: true, CreatedAt: t0})

	_, err = history.FindCommonBase(ctx, db, "vm-x", "vm-y")
	requireAPIErrorCode(t, err, shared.ErrCodeUnrelatedMachines)
}

func TestFindCommonBaseIncompleteCheckpoints(t *testing.T) {
	ctx := context.Background()
	db, err := history.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	t0 := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

	// Incomplete base with two complete child forks.
	_ = db.SaveCommit(ctx, shared.Commit{ID: "c-base", MachineID: "vm-base", Actor: "setup", Why: "base", Tests: shared.TestPassed, CreatedAt: t0})
	_ = db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-base-inc", CommitID: "c-base", MachineID: "vm-base", PointID: "pt-base", Complete: false, CreatedAt: t0})

	_ = db.SaveCommit(ctx, shared.Commit{ID: "ca", MachineID: "vm-a", Parent: strPtr("c-base"), Actor: "a", Why: "a", Tests: shared.TestPassed, CreatedAt: t0.Add(time.Minute)})
	_ = db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-a-ok", CommitID: "ca", MachineID: "vm-a", PointID: "pt-a", ParentCheckpointID: strPtr("cp-base-inc"), Complete: true, CreatedAt: t0.Add(time.Minute)})

	_ = db.SaveCommit(ctx, shared.Commit{ID: "cb", MachineID: "vm-b", Parent: strPtr("c-base"), Actor: "b", Why: "b", Tests: shared.TestPassed, CreatedAt: t0.Add(time.Minute)})
	_ = db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-b-ok", CommitID: "cb", MachineID: "vm-b", PointID: "pt-b", ParentCheckpointID: strPtr("cp-base-inc"), Complete: true, CreatedAt: t0.Add(time.Minute)})

	// Incomplete tip checkpoints.
	_ = db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-a-inc", CommitID: "ca", MachineID: "vm-a", PointID: "pt-a2", ParentCheckpointID: strPtr("cp-base-inc"), Complete: false, CreatedAt: t0.Add(2 * time.Minute)})

	// Incomplete tip A
	_, err = history.FindCommonBase(ctx, db, "cp-a-inc", "cp-b-ok")
	requireAPIErrorCode(t, err, shared.ErrCodeIncompleteCheckpoint)

	// Incomplete tip B
	_, err = history.FindCommonBase(ctx, db, "cp-a-ok", "cp-a-inc")
	requireAPIErrorCode(t, err, shared.ErrCodeIncompleteCheckpoint)

	// Incomplete base
	_, err = history.FindCommonBase(ctx, db, "cp-a-ok", "cp-b-ok")
	requireAPIErrorCode(t, err, shared.ErrCodeIncompleteCheckpoint)
}

func TestFindCommonBaseNotFound(t *testing.T) {
	ctx := context.Background()
	db, err := history.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	_, err = history.FindCommonBase(ctx, db, "missing-a", "missing-b")
	requireAPIErrorCode(t, err, shared.ErrCodeNotFound)
}

func TestFindCommonBaseUntouchedFork(t *testing.T) {
	ctx := context.Background()
	db, err := history.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	t0 := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

	if err := db.SaveCommit(ctx, shared.Commit{ID: "c1", MachineID: "vm-base", Actor: "setup", Why: "base", Tests: shared.TestPassed, CreatedAt: t0}); err != nil {
		t.Fatalf("SaveCommit c1: %v", err)
	}
	if err := db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-base", CommitID: "c1", MachineID: "vm-base", PointID: "pt-base", Complete: true, CreatedAt: t0}); err != nil {
		t.Fatalf("SaveCheckpoint cp-base: %v", err)
	}

	if err := db.SaveCommit(ctx, shared.Commit{ID: "c2", MachineID: "vm-agent-a", Parent: strPtr("c1"), Actor: "a", Why: "add column", Tests: shared.TestPassed, CreatedAt: t0.Add(time.Minute)}); err != nil {
		t.Fatalf("SaveCommit c2: %v", err)
	}
	if err := db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-a", CommitID: "c2", MachineID: "vm-agent-a", PointID: "pt-a", ParentCheckpointID: strPtr("cp-base"), Complete: true, CreatedAt: t0.Add(time.Minute)}); err != nil {
		t.Fatalf("SaveCheckpoint cp-a: %v", err)
	}

	// Untouched fork: registered via lineage with no commits or checkpoints of its own.
	if err := db.RecordMachine(ctx, history.Machine{ID: "vm-agent-b", ParentCheckpointID: strPtr("cp-base"), CreatedAt: t0.Add(2 * time.Minute)}); err != nil {
		t.Fatalf("RecordMachine vm-agent-b: %v", err)
	}

	res, err := history.FindCommonBase(ctx, db, "vm-agent-a", "vm-agent-b")
	if err != nil {
		t.Fatalf("FindCommonBase(vm-agent-a, vm-agent-b): %v", err)
	}
	if res.Base.ID != "cp-base" {
		t.Fatalf("base = %q, want cp-base", res.Base.ID)
	}
	if res.TipA.ID != "cp-a" {
		t.Fatalf("tipA = %q, want cp-a", res.TipA.ID)
	}
	if res.TipB.ID != "cp-base" {
		t.Fatalf("tipB = %q, want cp-base", res.TipB.ID)
	}
	if len(res.CommitsA) != 1 || res.CommitsA[0].ID != "c2" {
		t.Fatalf("commitsA = %+v, want [c2]", res.CommitsA)
	}
	if len(res.CommitsB) != 0 {
		t.Fatalf("commitsB = %+v, want []", res.CommitsB)
	}
}

func TestResolveCheckpointPrefersLatestComplete(t *testing.T) {
	ctx := context.Background()
	db, err := history.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	t0 := time.Date(2026, 12, 30, 11, 0, 0, 0, time.UTC)

	if err := db.SaveCommit(ctx, shared.Commit{ID: "c1", MachineID: "vm-a", Actor: "a", Why: "good", Tests: shared.TestPassed, CreatedAt: t0}); err != nil {
		t.Fatalf("SaveCommit c1: %v", err)
	}
	if err := db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-1", CommitID: "c1", MachineID: "vm-a", PointID: "pt-1", Complete: true, CreatedAt: t0}); err != nil {
		t.Fatalf("SaveCheckpoint cp-1: %v", err)
	}
	if err := db.SaveCommit(ctx, shared.Commit{ID: "c2", MachineID: "vm-a", Parent: strPtr("c1"), Actor: "a", Why: "timed out", Tests: shared.TestUnknown, CreatedAt: t0.Add(time.Minute)}); err != nil {
		t.Fatalf("SaveCommit c2: %v", err)
	}
	if err := db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-2", CommitID: "c2", MachineID: "vm-a", PointID: "pt-2", Complete: false, CreatedAt: t0.Add(time.Minute)}); err != nil {
		t.Fatalf("SaveCheckpoint cp-2: %v", err)
	}

	// Resolving by machine ID prefers the latest complete checkpoint (cp-1).
	got, err := history.ResolveCheckpoint(ctx, db, "vm-a")
	if err != nil {
		t.Fatalf("ResolveCheckpoint(vm-a): %v", err)
	}
	if got.ID != "cp-1" {
		t.Fatalf("ResolveCheckpoint(vm-a) = %q, want cp-1", got.ID)
	}

	// Passing the incomplete checkpoint ID directly still returns cp-2 and blocks merges.
	gotDirect, err := history.ResolveCheckpoint(ctx, db, "cp-2")
	if err != nil {
		t.Fatalf("ResolveCheckpoint(cp-2): %v", err)
	}
	if gotDirect.ID != "cp-2" || gotDirect.Complete {
		t.Fatalf("ResolveCheckpoint(cp-2) = %+v, want incomplete cp-2", gotDirect)
	}
	_, err = history.FindCommonBase(ctx, db, "cp-2", "cp-1")
	requireAPIErrorCode(t, err, shared.ErrCodeIncompleteCheckpoint)

	// Machine with ONLY an incomplete checkpoint returns INCOMPLETE_CHECKPOINT.
	if err := db.SaveCommit(ctx, shared.Commit{ID: "c-only", MachineID: "vm-only-inc", Actor: "x", Why: "timeout", Tests: shared.TestUnknown, CreatedAt: t0}); err != nil {
		t.Fatalf("SaveCommit c-only: %v", err)
	}
	if err := db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-only-inc", CommitID: "c-only", MachineID: "vm-only-inc", PointID: "pt-only", Complete: false, CreatedAt: t0}); err != nil {
		t.Fatalf("SaveCheckpoint cp-only-inc: %v", err)
	}
	_, err = history.FindCommonBase(ctx, db, "vm-only-inc", "vm-a")
	requireAPIErrorCode(t, err, shared.ErrCodeIncompleteCheckpoint)
}
