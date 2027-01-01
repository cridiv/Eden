// Package capture snapshots tracked files, packages, services, and migrations
// into shared.ChangeSet values.
package capture

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/cridiv/Eden/shared"
)

// FileSnapshot is the tracked state of one file in a captured snapshot.
type FileSnapshot struct {
	Hash       string          `json:"hash"`
	Kind       shared.FileKind `json:"kind"`
	Executable bool            `json:"executable,omitempty"`
}

// MigrationSnapshot is the tracked state of one migration file.
type MigrationSnapshot struct {
	Hash     string `json:"hash"`
	OrderKey string `json:"orderKey"`
}

// Snapshot is the full captured state of a machine at one moment. It is
// stored as the baseline in sessiond state.
type Snapshot struct {
	Files      map[string]FileSnapshot       `json:"files,omitempty"`
	Packages   map[string]string             `json:"packages,omitempty"`
	Lockfiles  map[string]string             `json:"lockfiles,omitempty"`
	Services   map[string]shared.ServiceSpec `json:"services,omitempty"`
	Migrations map[string]MigrationSnapshot  `json:"migrations,omitempty"`
}

// Scanner captures snapshots for a manifest.
type Scanner struct {
	Manifest shared.Manifest
}

// NewScanner returns a Scanner for the given manifest.
func NewScanner(manifest shared.Manifest) *Scanner {
	return &Scanner{Manifest: manifest}
}

// LoadManifest reads and validates an eden.yaml file.
func LoadManifest(path string) (shared.Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return shared.Manifest{}, fmt.Errorf("read manifest %s: %w", path, err)
	}
	manifest, err := shared.ParseManifest(data)
	if err != nil {
		return shared.Manifest{}, fmt.Errorf("load manifest %s: %w", path, err)
	}
	return manifest, nil
}

// Scan walks the manifest's tracked paths and returns the current snapshot
// plus the bytes of every tracked regular file, keyed by relative path.
func (s *Scanner) Scan() (Snapshot, map[string][]byte, error) {
	files, contents, err := scanFiles(s.Manifest.Files)
	if err != nil {
		return Snapshot{}, nil, err
	}

	snap := Snapshot{
		Files:      files,
		Packages:   map[string]string{},
		Lockfiles:  map[string]string{},
		Services:   map[string]shared.ServiceSpec{},
		Migrations: map[string]MigrationSnapshot{},
	}
	if err := scanPackages(contents, snap.Packages, snap.Lockfiles); err != nil {
		return Snapshot{}, nil, err
	}
	scanMigrations(contents, snap.Migrations)
	for _, spec := range s.Manifest.Services {
		snap.Services[spec.Name] = spec
	}
	return snap, contents, nil
}

// Diff compares baseline and current snapshots and returns the changes and
// any file blobs that must be uploaded, keyed by SHA-256 hash.
func Diff(baseline, current Snapshot, contents map[string][]byte) (shared.ChangeSet, map[string][]byte, error) {
	var changes shared.ChangeSet
	blobs := map[string][]byte{}

	// Files (excluding lockfiles and migrations, which have their own sections).
	filePaths := unionKeys(baseline.Files, current.Files)
	for _, path := range filePaths {
		if isSpecialTrackedPath(path) {
			continue
		}
		before, hasBefore := baseline.Files[path]
		after, hasAfter := current.Files[path]
		if hasBefore && hasAfter && before.Hash == after.Hash && before.Executable == after.Executable && before.Kind == after.Kind {
			continue
		}
		fc := shared.FileChange{Path: path}
		if hasAfter {
			fc.Kind = after.Kind
			fc.After = stringPtr(after.Hash)
			if err := addBlob(blobs, contents, path, after.Hash); err != nil {
				return shared.ChangeSet{}, nil, err
			}
			if after.Executable {
				exec := true
				fc.Executable = &exec
			}
		} else {
			fc.Kind = before.Kind
		}
		if hasBefore {
			fc.Before = stringPtr(before.Hash)
			if !hasAfter && before.Executable {
				exec := false
				fc.Executable = &exec
			}
		}
		changes.Files = append(changes.Files, fc)
	}
	sort.Slice(changes.Files, func(i, j int) bool { return changes.Files[i].Path < changes.Files[j].Path })

	// Packages.
	for _, key := range unionKeys(baseline.Packages, current.Packages) {
		before, hasBefore := baseline.Packages[key]
		after, hasAfter := current.Packages[key]
		if hasBefore && hasAfter && before == after {
			continue
		}
		manager, name, ok := splitPackageKey(key)
		if !ok {
			continue
		}
		pc := shared.PackageChange{Manager: manager, Name: name}
		if hasBefore {
			pc.Before = stringPtr(before)
		}
		if hasAfter {
			pc.After = stringPtr(after)
		}
		changes.Packages = append(changes.Packages, pc)
	}
	sort.Slice(changes.Packages, func(i, j int) bool {
		if changes.Packages[i].Manager != changes.Packages[j].Manager {
			return changes.Packages[i].Manager < changes.Packages[j].Manager
		}
		return changes.Packages[i].Name < changes.Packages[j].Name
	})

	// Lockfiles.
	for _, path := range unionKeys(baseline.Lockfiles, current.Lockfiles) {
		before, hasBefore := baseline.Lockfiles[path]
		after, hasAfter := current.Lockfiles[path]
		if hasBefore && hasAfter && before == after {
			continue
		}
		lc := shared.LockfileChange{Path: path}
		if hasBefore {
			lc.Before = stringPtr(before)
		}
		if hasAfter {
			lc.After = stringPtr(after)
			if err := addBlob(blobs, contents, path, after); err != nil {
				return shared.ChangeSet{}, nil, err
			}
		}
		changes.Lockfiles = append(changes.Lockfiles, lc)
	}
	sort.Slice(changes.Lockfiles, func(i, j int) bool { return changes.Lockfiles[i].Path < changes.Lockfiles[j].Path })

	// Migrations.
	for _, path := range unionKeys(baseline.Migrations, current.Migrations) {
		before, hasBefore := baseline.Migrations[path]
		after, hasAfter := current.Migrations[path]
		if hasBefore && hasAfter && before.Hash == after.Hash {
			continue
		}
		if !hasAfter {
			continue // removals are handled by the merge planner later
		}
		changes.Database.Migrations = append(changes.Database.Migrations, shared.MigrationChange{
			Path:     path,
			Hash:     after.Hash,
			OrderKey: after.OrderKey,
		})
		if err := addBlob(blobs, contents, path, after.Hash); err != nil {
			return shared.ChangeSet{}, nil, err
		}
	}
	sort.Slice(changes.Database.Migrations, func(i, j int) bool {
		return changes.Database.Migrations[i].Path < changes.Database.Migrations[j].Path
	})

	// Services.
	changes.Services = diffServices(baseline.Services, current.Services)
	return changes, blobs, nil
}

func addBlob(blobs map[string][]byte, contents map[string][]byte, path, hash string) error {
	data, ok := contents[path]
	if !ok {
		return fmt.Errorf("capture: missing content for %s", path)
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != hash {
		return fmt.Errorf("capture: content hash mismatch for %s", path)
	}
	blobs[hash] = data
	return nil
}

func stringPtr(s string) *string { return &s }

func unionKeys[V any](a, b map[string]V) []string {
	seen := make(map[string]struct{}, len(a)+len(b))
	for k := range a {
		seen[k] = struct{}{}
	}
	for k := range b {
		seen[k] = struct{}{}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func splitPackageKey(key string) (manager, name string, ok bool) {
	for i, r := range key {
		if r == ':' {
			return key[:i], key[i+1:], true
		}
	}
	return "", "", false
}

func isSpecialTrackedPath(rel string) bool {
	if isMigrationPath(rel) {
		return true
	}
	base := filepath.Base(rel)
	return base == "package-lock.json" || base == "npm-shrinkwrap.json"
}
