package history_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cridiv/Eden/history"
	"github.com/cridiv/Eden/shared"
)

func loadFixture(t *testing.T, name string) shared.Fixture {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "shared", "fixtures", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	var f shared.Fixture
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("unmarshal fixture %s: %v", name, err)
	}
	return f
}

func TestOpenDBPragmas(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "nested", "eden.db")
	db, err := history.OpenDB(dbPath)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	if err := db.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	mode, err := db.JournalMode(ctx)
	if err != nil {
		t.Fatalf("JournalMode: %v", err)
	}
	if !strings.EqualFold(mode, "wal") {
		t.Fatalf("expected journal_mode=wal, got %q", mode)
	}
}

func TestPersistenceAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "history.db")

	base := loadFixture(t, "base.json")
	forkA := loadFixture(t, "fork-a.json")

	db, err := history.OpenDB(dbPath)
	if err != nil {
		t.Fatalf("OpenDB (initial): %v", err)
	}

	parentCP := base.Checkpoints[0].ID
	baseMachine := history.Machine{
		ID:        base.Checkpoints[0].MachineID,
		CreatedAt: base.Checkpoints[0].CreatedAt,
	}
	forkAMachine := history.Machine{
		ID:                 forkA.Checkpoints[0].MachineID,
		ParentCheckpointID: &parentCP,
		CreatedAt:          forkA.Checkpoints[0].CreatedAt,
	}

	if err := db.RecordMachine(ctx, baseMachine); err != nil {
		t.Fatalf("RecordMachine base: %v", err)
	}
	if err := db.RecordMachine(ctx, forkAMachine); err != nil {
		t.Fatalf("RecordMachine fork-a: %v", err)
	}

	for _, c := range append(base.Commits, forkA.Commits...) {
		if err := db.SaveCommit(ctx, c); err != nil {
			t.Fatalf("SaveCommit %s: %v", c.ID, err)
		}
	}
	for _, cp := range append(base.Checkpoints, forkA.Checkpoints...) {
		if err := db.SaveCheckpoint(ctx, cp); err != nil {
			t.Fatalf("SaveCheckpoint %s: %v", cp.ID, err)
		}
	}

	blobSHA := "9f2a000000000000000000000000000000000000000000000000000000000001"
	blobSize := int64(len(base.Blobs[blobSHA]))
	if err := db.SaveBlobMeta(ctx, history.BlobMeta{SHA256: blobSHA, Size: blobSize}); err != nil {
		t.Fatalf("SaveBlobMeta: %v", err)
	}

	seq1, err := db.AppendEvent(ctx, "vm-base", "checkpoint.sealed", map[string]string{"checkpointId": "cp-base"})
	if err != nil {
		t.Fatalf("AppendEvent 1: %v", err)
	}
	seq2, err := db.AppendEvent(ctx, "vm-agent-a", "commit.saved", map[string]string{"commitId": "c2"})
	if err != nil {
		t.Fatalf("AppendEvent 2: %v", err)
	}
	if seq2 <= seq1 {
		t.Fatalf("expected increasing event seq, got seq1=%d seq2=%d", seq1, seq2)
	}

	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Reopen the same file to simulate a process restart.
	db, err = history.OpenDB(dbPath)
	if err != nil {
		t.Fatalf("OpenDB (reopen): %v", err)
	}
	defer db.Close()

	gotBase, err := db.GetMachine(ctx, baseMachine.ID)
	if err != nil {
		t.Fatalf("GetMachine base: %v", err)
	}
	if gotBase.ParentCheckpointID != nil {
		t.Fatalf("expected nil parent for base machine, got %v", *gotBase.ParentCheckpointID)
	}

	gotForkA, err := db.GetMachine(ctx, forkAMachine.ID)
	if err != nil {
		t.Fatalf("GetMachine fork-a: %v", err)
	}
	if gotForkA.ParentCheckpointID == nil || *gotForkA.ParentCheckpointID != parentCP {
		t.Fatalf("expected fork-a parent %q, got %v", parentCP, gotForkA.ParentCheckpointID)
	}

	// Verify commit round-trip including nested Changes.
	wantCommit := forkA.Commits[0]
	gotCommit, err := db.GetCommit(ctx, wantCommit.ID)
	if err != nil {
		t.Fatalf("GetCommit %s: %v", wantCommit.ID, err)
	}
	if gotCommit.ID != wantCommit.ID || gotCommit.MachineID != wantCommit.MachineID || gotCommit.Why != wantCommit.Why {
		t.Fatalf("commit header mismatch: got=%+v want=%+v", gotCommit, wantCommit)
	}
	if !reflect.DeepEqual(gotCommit.Changes, wantCommit.Changes) {
		t.Fatalf("commit changes mismatch:\ngot:  %+v\nwant: %+v", gotCommit.Changes, wantCommit.Changes)
	}

	listedCommits, err := db.ListCommitsByMachine(ctx, "vm-agent-a")
	if err != nil {
		t.Fatalf("ListCommitsByMachine: %v", err)
	}
	if len(listedCommits) != 1 || listedCommits[0].ID != "c2" {
		t.Fatalf("unexpected commits list: %+v", listedCommits)
	}

	// Verify checkpoint round-trip.
	wantCP := forkA.Checkpoints[0]
	gotCP, err := db.GetCheckpoint(ctx, wantCP.ID)
	if err != nil {
		t.Fatalf("GetCheckpoint %s: %v", wantCP.ID, err)
	}
	if gotCP.PointID != wantCP.PointID || gotCP.Complete != wantCP.Complete || gotCP.CommitID != wantCP.CommitID {
		t.Fatalf("checkpoint mismatch: got=%+v want=%+v", gotCP, wantCP)
	}

	// Verify blob metadata.
	gotBlob, err := db.GetBlobMeta(ctx, blobSHA)
	if err != nil {
		t.Fatalf("GetBlobMeta: %v", err)
	}
	if gotBlob.Size != blobSize {
		t.Fatalf("expected blob size %d, got %d", blobSize, gotBlob.Size)
	}

	// Verify events.
	events, err := db.ListEvents(ctx, 0, 10)
	if err != nil {
		t.Fatalf("ListEvents: %v", err)
	}
	if len(events) != 2 || events[0].Seq != seq1 || events[1].Seq != seq2 {
		t.Fatalf("unexpected events: %+v", events)
	}
	afterFirst, err := db.ListEvents(ctx, seq1, 10)
	if err != nil {
		t.Fatalf("ListEvents after seq1: %v", err)
	}
	if len(afterFirst) != 1 || afterFirst[0].Type != "commit.saved" {
		t.Fatalf("unexpected filtered events: %+v", afterFirst)
	}
}

func TestCheckpointsIncompleteAndLatest(t *testing.T) {
	ctx := context.Background()
	db, err := history.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	t1 := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(5 * time.Minute)

	c1 := shared.Commit{
		ID: "c1", MachineID: "vm-1", Actor: "agent", Why: "first",
		Tests: shared.TestPassed, CreatedAt: t1,
	}
	if err := db.SaveCommit(ctx, c1); err != nil {
		t.Fatalf("SaveCommit: %v", err)
	}

	cp1 := shared.Checkpoint{
		ID: "cp-1", CommitID: "c1", MachineID: "vm-1", PointID: "pt-1",
		Complete: false, CreatedAt: t1,
	}
	cp2 := shared.Checkpoint{
		ID: "cp-2", CommitID: "c1", MachineID: "vm-1", PointID: "pt-2",
		Complete: true, CreatedAt: t2,
	}
	if err := db.SaveCheckpoint(ctx, cp1); err != nil {
		t.Fatalf("SaveCheckpoint cp1: %v", err)
	}
	if err := db.SaveCheckpoint(ctx, cp2); err != nil {
		t.Fatalf("SaveCheckpoint cp2: %v", err)
	}

	list, err := db.ListCheckpointsByMachine(ctx, "vm-1")
	if err != nil {
		t.Fatalf("ListCheckpointsByMachine: %v", err)
	}
	if len(list) != 2 || list[0].ID != "cp-1" || list[0].Complete || list[1].ID != "cp-2" || !list[1].Complete {
		t.Fatalf("unexpected checkpoints list: %+v", list)
	}

	latest, err := db.LatestCheckpointByMachine(ctx, "vm-1")
	if err != nil {
		t.Fatalf("LatestCheckpointByMachine: %v", err)
	}
	if latest.ID != "cp-2" || !latest.Complete {
		t.Fatalf("unexpected latest checkpoint: %+v", latest)
	}
}

func TestBlobMetaIdempotent(t *testing.T) {
	ctx := context.Background()
	db, err := history.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	sha := "abcdef0123456789"
	exists, err := db.HasBlobMeta(ctx, sha)
	if err != nil {
		t.Fatalf("HasBlobMeta before insert: %v", err)
	}
	if exists {
		t.Fatal("expected blob not to exist before insert")
	}

	meta := history.BlobMeta{SHA256: sha, Size: 42}
	if err := db.SaveBlobMeta(ctx, meta); err != nil {
		t.Fatalf("SaveBlobMeta first: %v", err)
	}
	if err := db.SaveBlobMeta(ctx, meta); err != nil {
		t.Fatalf("SaveBlobMeta duplicate: %v", err)
	}

	exists, err = db.HasBlobMeta(ctx, sha)
	if err != nil {
		t.Fatalf("HasBlobMeta after insert: %v", err)
	}
	if !exists {
		t.Fatal("expected blob to exist after insert")
	}
}

func TestNotFoundErrors(t *testing.T) {
	ctx := context.Background()
	db, err := history.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	if _, err := db.GetMachine(ctx, "missing"); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("GetMachine expected ErrNotFound, got %v", err)
	}
	if _, err := db.GetCommit(ctx, "missing"); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("GetCommit expected ErrNotFound, got %v", err)
	}
	if _, err := db.GetCheckpoint(ctx, "missing"); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("GetCheckpoint expected ErrNotFound, got %v", err)
	}
	if _, err := db.LatestCheckpointByMachine(ctx, "missing"); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("LatestCheckpointByMachine expected ErrNotFound, got %v", err)
	}
	if _, err := db.GetBlobMeta(ctx, "missing"); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("GetBlobMeta expected ErrNotFound, got %v", err)
	}
}

func TestValidationErrors(t *testing.T) {
	ctx := context.Background()
	db, err := history.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	if err := db.RecordMachine(ctx, history.Machine{}); err == nil {
		t.Fatal("expected error for empty machine ID")
	}
	if err := db.SaveCommit(ctx, shared.Commit{ID: "bad"}); err == nil {
		t.Fatal("expected error for invalid commit")
	}
	if err := db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "bad"}); err == nil {
		t.Fatal("expected error for invalid checkpoint")
	}
	if err := db.SaveBlobMeta(ctx, history.BlobMeta{SHA256: "", Size: 1}); err == nil {
		t.Fatal("expected error for empty blob sha256")
	}
	if err := db.SaveBlobMeta(ctx, history.BlobMeta{SHA256: "abc", Size: -5}); err == nil {
		t.Fatal("expected error for negative blob size")
	}
	if _, err := db.AppendEvent(ctx, "", "type", nil); err == nil {
		t.Fatal("expected error for empty event machineID")
	}
	if _, err := db.AppendEvent(ctx, "vm-1", "", nil); err == nil {
		t.Fatal("expected error for empty event type")
	}
}
