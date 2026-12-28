package history

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const binaryCheckLen = 8000

// TextMergeResult describes the outcome of a three-way text merge via git merge-file.
type TextMergeResult struct {
	Clean         bool
	Binary        bool
	MergedSHA256  string
	MergedBytes   []byte
	ConflictCount int
	Preview       string
}

// IsBinary reports whether data looks like a binary file using Git's NUL-byte heuristic
// over the first 8000 bytes.
func IsBinary(data []byte) bool {
	sample := data
	if len(sample) > binaryCheckLen {
		sample = sample[:binaryCheckLen]
	}
	return bytes.IndexByte(sample, 0) >= 0
}

// MergeTextBytes runs `git merge-file` on base, a, and b byte slices in an isolated temp directory.
// It uses no shell interpolation and leaves no temp files behind.
func MergeTextBytes(ctx context.Context, base, a, b []byte, labelA, labelBase, labelB string) (TextMergeResult, error) {
	if IsBinary(base) || IsBinary(a) || IsBinary(b) {
		return TextMergeResult{
			Clean:  false,
			Binary: true,
		}, nil
	}

	if strings.TrimSpace(labelA) == "" {
		labelA = "fork-a"
	}
	if strings.TrimSpace(labelBase) == "" {
		labelBase = "base"
	}
	if strings.TrimSpace(labelB) == "" {
		labelB = "fork-b"
	}

	tmpDir, err := os.MkdirTemp("", "eden-merge-*")
	if err != nil {
		return TextMergeResult{}, fmt.Errorf("create merge temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	basePath := filepath.Join(tmpDir, "base")
	aPath := filepath.Join(tmpDir, "a")
	bPath := filepath.Join(tmpDir, "b")

	for _, item := range []struct {
		path string
		data []byte
	}{
		{basePath, base},
		{aPath, a},
		{bPath, b},
	} {
		if err := os.WriteFile(item.path, item.data, 0o600); err != nil {
			return TextMergeResult{}, fmt.Errorf("write temp merge input %s: %w", filepath.Base(item.path), err)
		}
	}

	cmd := exec.CommandContext(
		ctx,
		"git",
		"merge-file",
		"-p",
		"-L", labelA,
		"-L", labelBase,
		"-L", labelB,
		aPath,
		basePath,
		bPath,
	)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	if err == nil {
		merged := stdout.Bytes()
		return TextMergeResult{
			Clean:        true,
			MergedSHA256: ComputeSHA256(merged),
			MergedBytes:  merged,
		}, nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code := exitErr.ExitCode()
		if code >= 1 && code <= 127 {
			return TextMergeResult{
				Clean:         false,
				ConflictCount: code,
				Preview:       stdout.String(),
			}, nil
		}
	}

	stderrText := strings.TrimSpace(stderr.String())
	if stderrText != "" {
		return TextMergeResult{}, fmt.Errorf("git merge-file failed: %w: %s", err, stderrText)
	}
	return TextMergeResult{}, fmt.Errorf("git merge-file failed: %w", err)
}

// MergeTextBlobs fetches base, a, and b blobs from store, runs a three-way text merge,
// and saves the merged bytes back to store when the merge is clean.
// An empty baseSHA is treated as an empty base file (add/add merge).
func MergeTextBlobs(ctx context.Context, blobs *BlobStore, baseSHA, aSHA, bSHA string) (TextMergeResult, error) {
	if blobs == nil {
		return TextMergeResult{}, errors.New("blob store is required")
	}

	var baseBytes []byte
	if baseSHA != "" {
		var err error
		baseBytes, err = blobs.Get(ctx, baseSHA)
		if err != nil {
			return TextMergeResult{}, fmt.Errorf("load base blob %s: %w", baseSHA, err)
		}
	}

	aBytes, err := blobs.Get(ctx, aSHA)
	if err != nil {
		return TextMergeResult{}, fmt.Errorf("load fork-a blob %s: %w", aSHA, err)
	}
	bBytes, err := blobs.Get(ctx, bSHA)
	if err != nil {
		return TextMergeResult{}, fmt.Errorf("load fork-b blob %s: %w", bSHA, err)
	}

	res, err := MergeTextBytes(ctx, baseBytes, aBytes, bBytes, "fork-a", "base", "fork-b")
	if err != nil {
		return TextMergeResult{}, err
	}

	if res.Clean {
		meta, err := blobs.Put(ctx, res.MergedBytes)
		if err != nil {
			return TextMergeResult{}, fmt.Errorf("store merged blob: %w", err)
		}
		res.MergedSHA256 = meta.SHA256
	}

	return res, nil
}
