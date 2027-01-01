package shared_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/cridiv/Eden/shared"
)

func TestFixturesValid(t *testing.T) {
	files := []string{
		"base.json",
		"fork-a.json",
		"fork-b.json",
		"conflict.json",
	}

	for _, name := range files {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "..", "shared", "fixtures", name))
			if err != nil {
				t.Fatalf("read fixture %s: %v", name, err)
			}
			var f shared.Fixture
			if err := json.Unmarshal(data, &f); err != nil {
				t.Fatalf("unmarshal fixture %s: %v", name, err)
			}
			if len(f.Checkpoints) == 0 {
				t.Fatalf("fixture %s has no checkpoints", name)
			}
			if len(f.Commits) == 0 {
				t.Fatalf("fixture %s has no commits", name)
			}
			if err := f.Validate(); err != nil {
				t.Fatalf("validate fixture %s: %v", name, err)
			}
		})
	}
}

func TestParseManifest(t *testing.T) {
	raw := []byte(`
files:
  - /app
  - /etc/app
database:
  postgres: {url_env: DATABASE_URL}
services:
  - {name: api, start: "npm start", port: 8000}
  - {name: worker, start: "npm run worker"}
test: "npm test"
`)

	m, err := shared.ParseManifest(raw)
	if err != nil {
		t.Fatalf("ParseManifest returned unexpected error: %v", err)
	}
	if len(m.Files) != 2 || len(m.Services) != 2 {
		t.Fatalf("unexpected manifest counts: files=%d services=%d", len(m.Files), len(m.Services))
	}
	if m.Database.Postgres == nil || m.Database.Postgres.URLEnv != "DATABASE_URL" {
		t.Fatalf("unexpected postgres config: %+v", m.Database.Postgres)
	}
}

func TestParseManifestRejectsDuplicatePort(t *testing.T) {
	raw := []byte(`
files:
  - /app
services:
  - {name: api, start: "npm start", port: 8000}
  - {name: admin, start: "npm run admin", port: 8000}
`)

	if _, err := shared.ParseManifest(raw); err == nil {
		t.Fatal("expected error for duplicate service port, got nil")
	}
}

func TestParseManifestRejectsEmptyFiles(t *testing.T) {
	raw := []byte(`
files: []
test: "npm test"
`)

	if _, err := shared.ParseManifest(raw); err == nil {
		t.Fatal("expected error for empty files list, got nil")
	}
}
