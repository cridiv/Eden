package capture

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

func scanPackages(contents map[string][]byte, packages map[string]string, lockfiles map[string]string) error {
	for _, rel := range slices.Sorted(maps.Keys(contents)) {
		data := contents[rel]
		base := filepath.Base(rel)
		if base != "package-lock.json" && base != "npm-shrinkwrap.json" {
			continue
		}
		lockfiles[rel] = sha256Hex(data)
		versions, err := parseNPMLock(data)
		if err != nil {
			return fmt.Errorf("parse %s: %w", rel, err)
		}
		for name, version := range versions {
			packages["npm:"+name] = version
		}
	}
	return nil
}

type npmLock struct {
	Packages     map[string]npmPackage `json:"packages"`
	Dependencies map[string]npmPackage `json:"dependencies"`
}

type npmPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

func parseNPMLock(data []byte) (map[string]string, error) {
	var lock npmLock
	if err := json.Unmarshal(data, &lock); err != nil {
		return nil, err
	}
	out := map[string]string{}

	// lockfileVersion 2/3: "packages" keys look like node_modules/name or
	// node_modules/a/node_modules/b. Process deeper nested entries first so the
	// shallowest (top-level) entry always wins deterministically.
	keys := make([]string, 0, len(lock.Packages))
	for k := range lock.Packages {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		da := strings.Count(a, "node_modules/")
		db := strings.Count(b, "node_modules/")
		if da != db {
			return db - da
		}
		return strings.Compare(a, b)
	})
	for _, key := range keys {
		pkg := lock.Packages[key]
		if key == "" || pkg.Version == "" {
			continue
		}
		name := pkg.Name
		if idx := strings.LastIndex(key, "node_modules/"); idx >= 0 {
			name = key[idx+len("node_modules/"):]
		}
		if name == "" {
			continue
		}
		out[name] = pkg.Version
	}

	// lockfileVersion 1 fallback.
	if len(out) == 0 {
		for name, pkg := range lock.Dependencies {
			if name != "" && pkg.Version != "" {
				out[name] = pkg.Version
			}
		}
	}
	return out, nil
}
