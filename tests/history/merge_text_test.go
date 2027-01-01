package history_test

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cridiv/Eden/history"
)

func newTestBlobStoreWithDB(t *testing.T) (*history.BlobStore, *history.DB) {
	t.Helper()
	tmp := t.TempDir()
	db, err := history.OpenDB(filepath.Join(tmp, "eden.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	store, err := history.NewBlobStore(filepath.Join(tmp, "blobs"), db)
	if err != nil {
		_ = db.Close()
		t.Fatalf("NewBlobStore: %v", err)
	}
	return store, db
}

func TestMergeTextBlobsCleanMerge(t *testing.T) {
	ctx := context.Background()
	store, db := newTestBlobStoreWithDB(t)
	defer db.Close()

	base := []byte("line 1\nline 2\nline 3\nline 4\nline 5\n")
	forkA := []byte("line 1 (edited by A)\nline 2\nline 3\nline 4\nline 5\n")
	forkB := []byte("line 1\nline 2\nline 3\nline 4\nline 5 (edited by B)\n")

	mBase, err := store.Put(ctx, base)
	if err != nil {
		t.Fatalf("Put base: %v", err)
	}
	mA, err := store.Put(ctx, forkA)
	if err != nil {
		t.Fatalf("Put forkA: %v", err)
	}
	mB, err := store.Put(ctx, forkB)
	if err != nil {
		t.Fatalf("Put forkB: %v", err)
	}

	res, err := history.MergeTextBlobs(ctx, store, mBase.SHA256, mA.SHA256, mB.SHA256)
	if err != nil {
		t.Fatalf("MergeTextBlobs: %v", err)
	}
	if !res.Clean || res.Binary || res.ConflictCount != 0 {
		t.Fatalf("expected clean merge, got %+v", res)
	}
	if res.MergedSHA256 == "" {
		t.Fatal("expected non-empty MergedSHA256")
	}

	// Verify merged blob is stored in both BlobStore and SQLite blobs table.
	stored, err := store.Get(ctx, res.MergedSHA256)
	if err != nil {
		t.Fatalf("store.Get merged blob: %v", err)
	}
	want := []byte("line 1 (edited by A)\nline 2\nline 3\nline 4\nline 5 (edited by B)\n")
	if !bytes.Equal(stored, want) {
		t.Fatalf("merged content mismatch:\ngot:  %q\nwant: %q", stored, want)
	}
	if exists, err := db.HasBlobMeta(ctx, res.MergedSHA256); err != nil || !exists {
		t.Fatalf("expected merged blob meta in SQLite: exists=%v err=%v", exists, err)
	}
}

func TestMergeTextBlobsConflict(t *testing.T) {
	ctx := context.Background()
	store, db := newTestBlobStoreWithDB(t)
	defer db.Close()

	baseFix := loadFixture(t, "base.json")
	conflictFix := loadFixture(t, "conflict.json")

	baseBytes := []byte(baseFix.Blobs["9f2a000000000000000000000000000000000000000000000000000000000001"])
	aBytes := []byte(conflictFix.Blobs["ca1100000000000000000000000000000000000000000000000000000000000a"])
	bBytes := []byte(conflictFix.Blobs["cb1100000000000000000000000000000000000000000000000000000000000b"])

	mBase, _ := store.Put(ctx, baseBytes)
	mA, _ := store.Put(ctx, aBytes)
	mB, _ := store.Put(ctx, bBytes)

	res, err := history.MergeTextBlobs(ctx, store, mBase.SHA256, mA.SHA256, mB.SHA256)
	if err != nil {
		t.Fatalf("MergeTextBlobs: %v", err)
	}
	if res.Clean || res.Binary {
		t.Fatalf("expected text conflict, got %+v", res)
	}
	if res.ConflictCount != 1 {
		t.Fatalf("expected ConflictCount=1, got %d", res.ConflictCount)
	}
	for _, needle := range []string{"<<<<<<< fork-a", "=======", ">>>>>>> fork-b", "chargeWithFee", "chargeWithDiscount"} {
		if !strings.Contains(res.Preview, needle) {
			t.Fatalf("conflict preview missing %q:\n%s", needle, res.Preview)
		}
	}
}

func TestMergeTextBlobsIdenticalChanges(t *testing.T) {
	ctx := context.Background()
	store, db := newTestBlobStoreWithDB(t)
	defer db.Close()

	base := []byte("const retries = 0;\n")
	same := []byte("const retries = 3;\n")

	mBase, _ := store.Put(ctx, base)
	mA, _ := store.Put(ctx, same)
	mB, _ := store.Put(ctx, same)

	res, err := history.MergeTextBlobs(ctx, store, mBase.SHA256, mA.SHA256, mB.SHA256)
	if err != nil {
		t.Fatalf("MergeTextBlobs: %v", err)
	}
	if !res.Clean || !bytes.Equal(res.MergedBytes, same) {
		t.Fatalf("expected clean identical merge, got %+v", res)
	}
}

func TestMergeTextBlobsBinarySkipped(t *testing.T) {
	ctx := context.Background()
	store, db := newTestBlobStoreWithDB(t)
	defer db.Close()

	base := []byte{0x89, 0x50, 0x4e, 0x47, 0x00, 0x01}
	a := []byte{0x89, 0x50, 0x4e, 0x47, 0x00, 0x02}
	b := []byte{0x89, 0x50, 0x4e, 0x47, 0x00, 0x03}

	mBase, _ := store.Put(ctx, base)
	mA, _ := store.Put(ctx, a)
	mB, _ := store.Put(ctx, b)

	res, err := history.MergeTextBlobs(ctx, store, mBase.SHA256, mA.SHA256, mB.SHA256)
	if err != nil {
		t.Fatalf("MergeTextBlobs: %v", err)
	}
	if res.Clean || !res.Binary || res.Preview != "" {
		t.Fatalf("expected binary skip, got %+v", res)
	}
}

func TestMergeTextBlobsMissingBlob(t *testing.T) {
	ctx := context.Background()
	store, db := newTestBlobStoreWithDB(t)
	defer db.Close()

	missing := strings.Repeat("0", 64)
	mA, _ := store.Put(ctx, []byte("hello\n"))
	mB, _ := store.Put(ctx, []byte("world\n"))

	if _, err := history.MergeTextBlobs(ctx, store, missing, mA.SHA256, mB.SHA256); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestMergeTextBlobsAddAddEmptyBase(t *testing.T) {
	ctx := context.Background()
	store, db := newTestBlobStoreWithDB(t)
	defer db.Close()

	mA, _ := store.Put(ctx, []byte("export const a = 1;\n"))
	mB, _ := store.Put(ctx, []byte("export const b = 2;\n"))

	res, err := history.MergeTextBlobs(ctx, store, "", mA.SHA256, mB.SHA256)
	if err != nil {
		t.Fatalf("MergeTextBlobs add/add: %v", err)
	}
	if res.Clean || res.ConflictCount != 1 {
		t.Fatalf("expected add/add conflict with count=1, got %+v", res)
	}
}
