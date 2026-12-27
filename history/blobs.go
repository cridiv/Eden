package history

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	// ErrInvalidHash is returned when a SHA-256 digest string is not 64 hex characters.
	ErrInvalidHash = errors.New("invalid sha256 hash")
	// ErrHashMismatch is returned when blob bytes do not match their expected SHA-256 digest.
	ErrHashMismatch = errors.New("blob sha256 mismatch")
)

// ComputeSHA256 returns the lowercase hex-encoded SHA-256 digest of data.
func ComputeSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func normalizeSHA256(s string) (string, error) {
	if len(s) != sha256.Size*2 {
		return "", fmt.Errorf("%w: got length %d", ErrInvalidHash, len(s))
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return "", fmt.Errorf("%w: invalid character %q", ErrInvalidHash, c)
		}
	}
	return strings.ToLower(s), nil
}

// BlobStore stores file contents on disk keyed by SHA-256 digest, sharded under <root>/<aa>/<sha256>.
// When db is non-nil, it also records blob metadata in SQLite.
type BlobStore struct {
	rootDir string
	db      *DB
}

// NewBlobStore creates a BlobStore rooted at rootDir, creating the directory if needed.
func NewBlobStore(rootDir string, db *DB) (*BlobStore, error) {
	if rootDir == "" {
		return nil, errors.New("blob root directory is required")
	}
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		return nil, fmt.Errorf("create blob root dir: %w", err)
	}
	return &BlobStore{rootDir: rootDir, db: db}, nil
}

func (s *BlobStore) blobPath(digest string) string {
	return filepath.Join(s.rootDir, digest[:2], digest)
}

// Put stores data under its SHA-256 digest and records metadata in SQLite if configured.
// If the blob already exists on disk, the disk write is skipped (idempotent).
func (s *BlobStore) Put(ctx context.Context, data []byte) (BlobMeta, error) {
	digest := ComputeSHA256(data)
	target := s.blobPath(digest)
	now := time.Now().UTC()

	info, err := os.Stat(target)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return BlobMeta{}, fmt.Errorf("stat blob %s: %w", digest, err)
		}
		if err := writeAtomic(target, data); err != nil {
			return BlobMeta{}, fmt.Errorf("write blob %s: %w", digest, err)
		}
	} else {
		now = info.ModTime().UTC()
	}

	meta := BlobMeta{
		SHA256:    digest,
		Size:      int64(len(data)),
		CreatedAt: now,
	}
	if s.db != nil {
		if err := s.db.SaveBlobMeta(ctx, meta); err != nil {
			return BlobMeta{}, err
		}
	}
	return meta, nil
}

// PutVerified verifies that data matches expectedSHA256 before storing it.
func (s *BlobStore) PutVerified(ctx context.Context, expectedSHA256 string, data []byte) (BlobMeta, error) {
	expected, err := normalizeSHA256(expectedSHA256)
	if err != nil {
		return BlobMeta{}, err
	}
	actual := ComputeSHA256(data)
	if actual != expected {
		return BlobMeta{}, fmt.Errorf("%w: expected %s, got %s", ErrHashMismatch, expected, actual)
	}
	return s.Put(ctx, data)
}

// Get reads the blob for sha256 from disk and verifies its integrity before returning it.
func (s *BlobStore) Get(ctx context.Context, sha256 string) ([]byte, error) {
	digest, err := normalizeSHA256(sha256)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(s.blobPath(digest))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read blob %s: %w", digest, err)
	}
	if actual := ComputeSHA256(data); actual != digest {
		return nil, fmt.Errorf("%w: file %s has digest %s", ErrHashMismatch, digest, actual)
	}
	return data, nil
}

// Has reports whether a blob with the given SHA-256 digest exists on disk.
func (s *BlobStore) Has(ctx context.Context, sha256 string) (bool, error) {
	digest, err := normalizeSHA256(sha256)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(s.blobPath(digest))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("stat blob %s: %w", digest, err)
	}
	return true, nil
}

func writeAtomic(target string, data []byte) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create shard dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("rename temp file: %w", err)
	}
	cleanup = false
	return nil
}
