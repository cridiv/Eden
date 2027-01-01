package capture

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cridiv/Eden/shared"
)

func TestScanAndDiff(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "app")
	if err := os.MkdirAll(filepath.Join(app, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(app, "migrations"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "src", "checkout.js"), []byte("export function checkout(order) {\n  return charge(order.total);\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "migrations", "001_init.sql"), []byte("CREATE TABLE orders (id integer primary key, status text);\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	port := 8000
	baseManifest := shared.Manifest{
		Files:    []string{app},
		Services: []shared.ServiceSpec{{Name: "api", Start: "npm start", Port: &port}},
	}

	scanner := NewScanner(baseManifest)
	baseline, _, err := scanner.Scan()
	if err != nil {
		t.Fatalf("baseline Scan: %v", err)
	}

	// Fork work: edit code, add a migration, install an npm package, add a worker.
	checkout := "export function checkout(order) {\n  const retries = order.retry_count ?? 0;\n  return charge(order.total, { retries });\n}\n"
	if err := os.WriteFile(filepath.Join(app, "src", "checkout.js"), []byte(checkout), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "migrations", "004_retry.sql"), []byte("ALTER TABLE orders ADD COLUMN retry_count INTEGER NOT NULL DEFAULT 0;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lock := `{"lockfileVersion":3,"packages":{"":{"name":"demo"},"node_modules/nodemailer":{"version":"6.9.15"}}}`
	if err := os.WriteFile(filepath.Join(app, "package-lock.json"), []byte(lock), 0o644); err != nil {
		t.Fatal(err)
	}

	nextManifest := baseManifest
	nextManifest.Services = append(nextManifest.Services, shared.ServiceSpec{Name: "worker", Start: "npm run worker"})
	nextScanner := NewScanner(nextManifest)
	current, contents, err := nextScanner.Scan()
	if err != nil {
		t.Fatalf("current Scan: %v", err)
	}

	changes, blobs, err := Diff(baseline, current, contents)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}

	if len(changes.Files) != 1 || changes.Files[0].Path != "src/checkout.js" {
		t.Fatalf("files = %+v, want only src/checkout.js", changes.Files)
	}
	if changes.Files[0].Before == nil || changes.Files[0].After == nil {
		t.Fatalf("expected before/after hashes: %+v", changes.Files[0])
	}
	if len(changes.Packages) != 1 || changes.Packages[0].Name != "nodemailer" || changes.Packages[0].After == nil || *changes.Packages[0].After != "6.9.15" {
		t.Fatalf("packages = %+v", changes.Packages)
	}
	if len(changes.Lockfiles) != 1 || changes.Lockfiles[0].Path != "package-lock.json" {
		t.Fatalf("lockfiles = %+v", changes.Lockfiles)
	}
	if len(changes.Database.Migrations) != 1 || changes.Database.Migrations[0].Path != "migrations/004_retry.sql" || changes.Database.Migrations[0].OrderKey != "004_retry.sql" {
		t.Fatalf("migrations = %+v", changes.Database.Migrations)
	}
	if len(changes.Services) != 1 || changes.Services[0].Name != "worker" || changes.Services[0].Action != shared.ServiceAdded {
		t.Fatalf("services = %+v", changes.Services)
	}
	if _, ok := blobs[changes.Database.Migrations[0].Hash]; !ok {
		t.Fatalf("migration blob missing")
	}
	if _, ok := blobs[*changes.Files[0].After]; !ok {
		t.Fatalf("file blob missing")
	}
}

func TestParseNPMLockDeterministicNestedVersions(t *testing.T) {
	lock := []byte(`{
		"lockfileVersion": 3,
		"packages": {
			"": {"name": "demo"},
			"node_modules/ms": {"version": "2.0.0"},
			"node_modules/send/node_modules/ms": {"version": "2.1.3"},
			"node_modules/a/node_modules/b/node_modules/ms": {"version": "1.0.0"}
		}
	}`)
	for i := 0; i < 50; i++ {
		versions, err := parseNPMLock(lock)
		if err != nil {
			t.Fatalf("iteration %d: parseNPMLock: %v", i, err)
		}
		if got := versions["ms"]; got != "2.0.0" {
			t.Fatalf("iteration %d: ms = %q, want top-level 2.0.0", i, got)
		}
	}
}
