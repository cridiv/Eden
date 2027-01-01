package capture

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/cridiv/Eden/shared"
)

func scanFiles(roots []string) (map[string]FileSnapshot, map[string][]byte, error) {
	files := map[string]FileSnapshot{}
	contents := map[string][]byte{}

	for _, root := range roots {
		if root == "" {
			continue
		}
		info, err := os.Stat(root)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, nil, fmt.Errorf("stat tracked path %s: %w", root, err)
		}
		if !info.IsDir() {
			if err := addFile(root, root, filepath.Base(root), files, contents); err != nil {
				return nil, nil, err
			}
			continue
		}

		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				name := d.Name()
				if path != root && (name == ".git" || name == "node_modules") {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 || !d.Type().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			return addFile(root, path, filepath.ToSlash(rel), files, contents)
		})
		if err != nil {
			return nil, nil, fmt.Errorf("walk %s: %w", root, err)
		}
	}
	return files, contents, nil
}

func addFile(root, fullPath, rel string, files map[string]FileSnapshot, contents map[string][]byte) error {
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", fullPath, err)
	}
	info, err := os.Stat(fullPath)
	if err != nil {
		return fmt.Errorf("stat %s: %w", fullPath, err)
	}
	kind := shared.FileKindOther
	if isInsideGit(root, fullPath) {
		kind = shared.FileKindGit
	}
	files[rel] = FileSnapshot{
		Hash:       sha256Hex(data),
		Kind:       kind,
		Executable: info.Mode()&0o111 != 0,
	}
	contents[rel] = data
	return nil
}

func isInsideGit(root, fullPath string) bool {
	rootDir := root
	if info, err := os.Stat(root); err == nil && !info.IsDir() {
		rootDir = filepath.Dir(root)
	}
	dir := filepath.Dir(fullPath)
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		if dir == rootDir {
			return false
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

func scanMigrations(contents map[string][]byte, migrations map[string]MigrationSnapshot) {
	for rel, data := range contents {
		if !isMigrationPath(rel) {
			continue
		}
		migrations[rel] = MigrationSnapshot{
			Hash:     sha256Hex(data),
			OrderKey: filepath.Base(rel),
		}
	}
}

func isMigrationPath(rel string) bool {
	if !strings.HasSuffix(strings.ToLower(rel), ".sql") {
		return false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i := 0; i < len(parts)-1; i++ {
		if parts[i] == "migrations" {
			return true
		}
	}
	return false
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
