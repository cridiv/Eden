package history_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cridiv/Eden/history"
)

func TestBlobStorePutGetHas(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	db, err := history.OpenDB(filepath.Join(tmp, "eden.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	blobDir := filepath.Join(tmp, "blobs")
	store, err := history.NewBlobStore(blobDir, db)
	if err != nil {
		t.Fatalf("NewBlobStore: %v", err)
	}

	cases := []struct {
		name string
		data []byte
	}{
		{name: "text file", data: []byte("export function checkout(order) {\n  return order.total;\n}\n")},
		{name: "empty file", data: []byte{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expected := history.ComputeSHA256(tc.data)

			exists, err := store.Has(ctx, expected)
			if err != nil {
				t.Fatalf("Has before Put: %v", err)
			}
			if exists {
				t.Fatal("expected blob not to exist before Put")
			}

			meta, err := store.Put(ctx, tc.data)
			if err != nil {
				t.Fatalf("Put: %v", err)
			}
			if meta.SHA256 != expected {
				t.Fatalf("expected sha256 %s, got %s", expected, meta.SHA256)
			}
			if meta.Size != int64(len(tc.data)) {
				t.Fatalf("expected size %d, got %d", len(tc.data), meta.Size)
			}

			// Verify sharded path on disk: <root>/<aa>/<sha256>
			sharded := filepath.Join(blobDir, expected[:2], expected)
			if _, err := os.Stat(sharded); err != nil {
				t.Fatalf("expected sharded blob file at %s: %v", sharded, err)
			}

			exists, err = store.Has(ctx, expected)
			if err != nil {
				t.Fatalf("Has after Put: %v", err)
			}
			if !exists {
				t.Fatal("expected blob to exist after Put")
			}

			got, err := store.Get(ctx, expected)
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if !bytes.Equal(got, tc.data) {
				t.Fatalf("blob bytes mismatch: got %q, want %q", got, tc.data)
			}

			// Verify SQLite metadata matches.
			dbMeta, err := db.GetBlobMeta(ctx, expected)
			if err != nil {
				t.Fatalf("db.GetBlobMeta: %v", err)
			}
			if dbMeta.SHA256 != expected || dbMeta.Size != int64(len(tc.data)) {
				t.Fatalf("unexpected db blob meta: %+v", dbMeta)
			}
		})
	}
}

func TestBlobStoreIdempotent(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	db, err := history.OpenDB(filepath.Join(tmp, "eden.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	blobDir := filepath.Join(tmp, "blobs")
	store, err := history.NewBlobStore(blobDir, db)
	if err != nil {
		t.Fatalf("NewBlobStore: %v", err)
	}

	data := []byte("same content written twice")
	meta1, err := store.Put(ctx, data)
	if err != nil {
		t.Fatalf("Put first: %v", err)
	}

	sharded := filepath.Join(blobDir, meta1.SHA256[:2], meta1.SHA256)
	info1, err := os.Stat(sharded)
	if err != nil {
		t.Fatalf("Stat first: %v", err)
	}

	time.Sleep(15 * time.Millisecond)

	meta2, err := store.Put(ctx, data)
	if err != nil {
		t.Fatalf("Put second: %v", err)
	}
	if meta2.SHA256 != meta1.SHA256 || meta2.Size != meta1.Size {
		t.Fatalf("idempotent Put mismatch: first=%+v second=%+v", meta1, meta2)
	}

	info2, err := os.Stat(sharded)
	if err != nil {
		t.Fatalf("Stat second: %v", err)
	}
	if !info1.ModTime().Equal(info2.ModTime()) {
		t.Fatalf("expected existing blob file not to be rewritten: modTime changed from %v to %v", info1.ModTime(), info2.ModTime())
	}
}

func TestBlobStorePutVerified(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	db, err := history.OpenDB(filepath.Join(tmp, "eden.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	blobDir := filepath.Join(tmp, "blobs")
	store, err := history.NewBlobStore(blobDir, db)
	if err != nil {
		t.Fatalf("NewBlobStore: %v", err)
	}

	data := []byte("verified payload")
	validUpper := strings.ToUpper(history.ComputeSHA256(data))
	meta, err := store.PutVerified(ctx, validUpper, data)
	if err != nil {
		t.Fatalf("PutVerified valid uppercase: %v", err)
	}
	if meta.SHA256 != strings.ToLower(validUpper) {
		t.Fatalf("expected lowercase sha256, got %s", meta.SHA256)
	}

	// Mismatched hash must fail without creating file or DB metadata.
	badData := []byte("tampered payload")
	wrongHash := strings.Repeat("a", 64)
	if _, err := store.PutVerified(ctx, wrongHash, badData); !errors.Is(err, history.ErrHashMismatch) {
		t.Fatalf("expected ErrHashMismatch, got %v", err)
	}
	badHash := history.ComputeSHA256(badData)
	if exists, err := store.Has(ctx, badHash); err != nil || exists {
		t.Fatalf("expected tampered blob not to be stored: exists=%v err=%v", exists, err)
	}
	if exists, err := db.HasBlobMeta(ctx, badHash); err != nil || exists {
		t.Fatalf("expected tampered blob meta not to be saved: exists=%v err=%v", exists, err)
	}

	// Malformed hash must fail with ErrInvalidHash.
	if _, err := store.PutVerified(ctx, "not-a-hash", data); !errors.Is(err, history.ErrInvalidHash) {
		t.Fatalf("expected ErrInvalidHash, got %v", err)
	}
}

func TestBlobStoreMissingAndInvalid(t *testing.T) {
	ctx := context.Background()
	store, err := history.NewBlobStore(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("NewBlobStore: %v", err)
	}

	missing := strings.Repeat("0", 64)
	if _, err := store.Get(ctx, missing); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("Get missing expected ErrNotFound, got %v", err)
	}
	exists, err := store.Has(ctx, missing)
	if err != nil {
		t.Fatalf("Has missing: %v", err)
	}
	if exists {
		t.Fatal("expected Has missing to return false")
	}

	invalidHashes := []string{
		"",
		"short",
		"../../etc/passwd",
		strings.Repeat("z", 64),
		strings.Repeat("a", 63),
	}
	for _, h := range invalidHashes {
		if _, err := store.Get(ctx, h); !errors.Is(err, history.ErrInvalidHash) {
			t.Fatalf("Get(%q) expected ErrInvalidHash, got %v", h, err)
		}
		if _, err := store.Has(ctx, h); !errors.Is(err, history.ErrInvalidHash) {
			t.Fatalf("Has(%q) expected ErrInvalidHash, got %v", h, err)
		}
		if _, err := store.PutVerified(ctx, h, []byte("x")); !errors.Is(err, history.ErrInvalidHash) {
			t.Fatalf("PutVerified(%q) expected ErrInvalidHash, got %v", h, err)
		}
	}
}

func TestBlobStoreDetectsTamperedFile(t *testing.T) {
	ctx := context.Background()
	blobDir := t.TempDir()
	store, err := history.NewBlobStore(blobDir, nil)
	if err != nil {
		t.Fatalf("NewBlobStore: %v", err)
	}

	data := []byte("original bytes")
	meta, err := store.Put(ctx, data)
	if err != nil {
		t.Fatalf("Put: %v", err)
	}

	// Overwrite the stored file on disk to simulate corruption or tampering.
	sharded := filepath.Join(blobDir, meta.SHA256[:2], meta.SHA256)
	if err := os.WriteFile(sharded, []byte("corrupted bytes"), 0o644); err != nil {
		t.Fatalf("overwrite blob: %v", err)
	}

	if _, err := store.Get(ctx, meta.SHA256); !errors.Is(err, history.ErrHashMismatch) {
		t.Fatalf("Get tampered blob expected ErrHashMismatch, got %v", err)
	}
}

func TestBlobStorePersistenceAcrossRestart(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "eden.db")
	blobDir := filepath.Join(tmp, "blobs")

	db, err := history.OpenDB(dbPath)
	if err != nil {
		t.Fatalf("OpenDB (initial): %v", err)
	}
	store, err := history.NewBlobStore(blobDir, db)
	if err != nil {
		t.Fatalf("NewBlobStore (initial): %v", err)
	}

	data := []byte("ALTER TABLE orders ADD COLUMN retry_count INTEGER NOT NULL DEFAULT 0;\n")
	meta, err := store.Put(ctx, data)
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Reopen DB and BlobStore to simulate a service restart.
	db, err = history.OpenDB(dbPath)
	if err != nil {
		t.Fatalf("OpenDB (reopen): %v", err)
	}
	defer db.Close()

	store, err = history.NewBlobStore(blobDir, db)
	if err != nil {
		t.Fatalf("NewBlobStore (reopen): %v", err)
	}

	exists, err := store.Has(ctx, meta.SHA256)
	if err != nil || !exists {
		t.Fatalf("expected blob to exist after restart: exists=%v err=%v", exists, err)
	}
	got, err := store.Get(ctx, meta.SHA256)
	if err != nil {
		t.Fatalf("Get after restart: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("blob bytes mismatch after restart: got %q, want %q", got, data)
	}
	dbMeta, err := db.GetBlobMeta(ctx, meta.SHA256)
	if err != nil {
		t.Fatalf("db.GetBlobMeta after restart: %v", err)
	}
	if dbMeta.Size != int64(len(data)) {
		t.Fatalf("expected db blob size %d, got %d", len(data), dbMeta.Size)
	}
}
