package history_test

import (
	"bytes"
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cridiv/Eden/history"
	"github.com/cridiv/Eden/shared"
)

func actionKinds(actions []shared.MergeAction) []string {
	out := make([]string, len(actions))
	for i, a := range actions {
		out[i] = a.Kind
	}
	return out
}

func TestCompareThreeWayCleanFixtures(t *testing.T) {
	ctx := context.Background()
	store, db := newTestBlobStoreWithDB(t)
	defer db.Close()

	base := loadFixture(t, "base.json")
	forkA := loadFixture(t, "fork-a.json")
	forkB := loadFixture(t, "fork-b.json")

	var baseSvcs []shared.ServiceSpec
	for _, s := range base.Commits[0].Changes.Services {
		if s.After != nil {
			baseSvcs = append(baseSvcs, *s.After)
		}
	}

	res, err := history.CompareThreeWay(ctx, store, forkA.Commits, forkB.Commits, baseSvcs...)
	if err != nil {
		t.Fatalf("CompareThreeWay: %v", err)
	}
	if len(res.Conflicts) != 0 {
		t.Fatalf("expected 0 conflicts, got %+v", res.Conflicts)
	}

	// Verify MigrationsInOrder matches fork-b expected plan.
	var migPaths []string
	for _, m := range res.MigrationsInOrder {
		migPaths = append(migPaths, m.Path)
	}
	if !reflect.DeepEqual(migPaths, forkB.Expected.MigrationsInOrder) {
		t.Fatalf("MigrationsInOrder = %v, want %v", migPaths, forkB.Expected.MigrationsInOrder)
	}

	// Verify ServicesToRestart matches fork-b expected plan.
	if !reflect.DeepEqual(res.ServicesToRestart, forkB.Expected.ServicesToRestart) {
		t.Fatalf("ServicesToRestart = %v, want %v", res.ServicesToRestart, forkB.Expected.ServicesToRestart)
	}

	// Verify all expected action kinds are emitted.
	kinds := actionKinds(res.Actions)
	for _, want := range []string{"write_file", "install_package", "run_migration", "apply_row", "add_service", "restart_service"} {
		if !slices.Contains(kinds, want) {
			t.Fatalf("actions missing %q: got %v", want, kinds)
		}
	}
}

func TestCompareThreeWayConflictFixture(t *testing.T) {
	ctx := context.Background()
	store, db := newTestBlobStoreWithDB(t)
	defer db.Close()

	base := loadFixture(t, "base.json")
	conflict := loadFixture(t, "conflict.json")

	// First test with raw fixture placeholder hashes (not in BlobStore) -> falls back to file conflict cleanly.
	rawRes, err := history.CompareThreeWay(ctx, store, conflict.Commits[:1], conflict.Commits[1:2])
	if err != nil {
		t.Fatalf("CompareThreeWay raw fixture: %v", err)
	}
	rawKinds := make([]string, len(rawRes.Conflicts))
	for i, c := range rawRes.Conflicts {
		rawKinds[i] = string(c.Kind)
	}
	for _, want := range conflict.Expected.ConflictKinds {
		if !slices.Contains(rawKinds, want) {
			t.Fatalf("raw conflicts missing %q: got %v", want, rawKinds)
		}
	}

	// Now store real blobs and remap hashes so git merge-file produces a conflict preview.
	mBase, _ := store.Put(ctx, []byte(base.Blobs["9f2a000000000000000000000000000000000000000000000000000000000001"]))
	mA, _ := store.Put(ctx, []byte(conflict.Blobs["ca1100000000000000000000000000000000000000000000000000000000000a"]))
	mB, _ := store.Put(ctx, []byte(conflict.Blobs["cb1100000000000000000000000000000000000000000000000000000000000b"]))

	commitA := conflict.Commits[0]
	commitA.Changes.Files = []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, Before: &mBase.SHA256, After: &mA.SHA256}}
	commitB := conflict.Commits[1]
	commitB.Changes.Files = []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, Before: &mBase.SHA256, After: &mB.SHA256}}

	res, err := history.CompareThreeWay(ctx, store, []shared.Commit{commitA}, []shared.Commit{commitB})
	if err != nil {
		t.Fatalf("CompareThreeWay with real blobs: %v", err)
	}
	if len(res.Conflicts) != 5 {
		t.Fatalf("expected 5 conflicts, got %d: %+v", len(res.Conflicts), res.Conflicts)
	}

	foundPreview := false
	for _, c := range res.Conflicts {
		if c.Kind == shared.ConflictFile && strings.Contains(c.Preview, "<<<<<<< fork-a") && strings.Contains(c.Preview, ">>>>>>> fork-b") {
			foundPreview = true
		}
		if c.Kind == shared.ConflictServicePort && c.Target == "port:9000" {
			if c.A != "metrics" || c.B != "admin" {
				t.Fatalf("service_port conflict A/B = %v/%v, want metrics/admin", c.A, c.B)
			}
		}
	}
	if !foundPreview {
		t.Fatalf("expected file conflict preview with git markers, got %+v", res.Conflicts)
	}
	if len(res.ServicesToRestart) != 0 {
		t.Fatalf("conflicting port services must not be scheduled for restart, got %v", res.ServicesToRestart)
	}
}

func TestCompareThreeWayCleanTextMerge(t *testing.T) {
	ctx := context.Background()
	store, db := newTestBlobStoreWithDB(t)
	defer db.Close()

	base, _ := store.Put(ctx, []byte("line 1\nline 2\nline 3\nline 4\nline 5\n"))
	forkA, _ := store.Put(ctx, []byte("line 1 A\nline 2\nline 3\nline 4\nline 5\n"))
	forkB, _ := store.Put(ctx, []byte("line 1\nline 2\nline 3\nline 4\nline 5 B\n"))

	now := time.Now().UTC()
	ca := shared.Commit{
		ID: "ca", MachineID: "vm-a", Actor: "a", Why: "edit line 1", Tests: shared.TestPassed, CreatedAt: now,
		Changes: shared.ChangeSet{Files: []shared.FileChange{{Path: "src/app.js", Kind: shared.FileKindGit, Before: &base.SHA256, After: &forkA.SHA256}}},
	}
	cb := shared.Commit{
		ID: "cb", MachineID: "vm-b", Actor: "b", Why: "edit line 5", Tests: shared.TestPassed, CreatedAt: now,
		Changes: shared.ChangeSet{Files: []shared.FileChange{{Path: "src/app.js", Kind: shared.FileKindGit, Before: &base.SHA256, After: &forkB.SHA256}}},
	}

	res, err := history.CompareThreeWay(ctx, store, []shared.Commit{ca}, []shared.Commit{cb})
	if err != nil {
		t.Fatalf("CompareThreeWay: %v", err)
	}
	if len(res.Conflicts) != 0 {
		t.Fatalf("expected 0 conflicts, got %+v", res.Conflicts)
	}
	if len(res.Actions) != 1 || res.Actions[0].Kind != "write_file" {
		t.Fatalf("expected single write_file action, got %+v", res.Actions)
	}

	val := res.Actions[0].Value.(map[string]any)
	mergedSHA := val["sha256"].(string)
	got, err := store.Get(ctx, mergedSHA)
	if err != nil {
		t.Fatalf("store.Get merged: %v", err)
	}
	want := []byte("line 1 A\nline 2\nline 3\nline 4\nline 5 B\n")
	if !bytes.Equal(got, want) {
		t.Fatalf("merged bytes = %q, want %q", got, want)
	}
}

func TestCompareThreeWayNonGitAndBinaryConflict(t *testing.T) {
	ctx := context.Background()
	store, db := newTestBlobStoreWithDB(t)
	defer db.Close()

	bBase, _ := store.Put(ctx, []byte{0x01, 0x00, 0x02})
	bA, _ := store.Put(ctx, []byte{0x01, 0x00, 0x0a})
	bB, _ := store.Put(ctx, []byte{0x01, 0x00, 0x0b})

	tBase, _ := store.Put(ctx, []byte("a\nb\nc\nd\n"))
	tA, _ := store.Put(ctx, []byte("A\nb\nc\nd\n"))
	tB, _ := store.Put(ctx, []byte("a\nb\nc\nD\n"))

	now := time.Now().UTC()
	ca := shared.Commit{
		ID: "ca", MachineID: "vm-a", Actor: "a", Why: "edits", Tests: shared.TestPassed, CreatedAt: now,
		Changes: shared.ChangeSet{Files: []shared.FileChange{
			{Path: "assets/logo.bin", Kind: shared.FileKindGit, Before: &bBase.SHA256, After: &bA.SHA256},
			{Path: "config/app.conf", Kind: shared.FileKindOther, Before: &tBase.SHA256, After: &tA.SHA256},
		}},
	}
	cb := shared.Commit{
		ID: "cb", MachineID: "vm-b", Actor: "b", Why: "edits", Tests: shared.TestPassed, CreatedAt: now,
		Changes: shared.ChangeSet{Files: []shared.FileChange{
			{Path: "assets/logo.bin", Kind: shared.FileKindGit, Before: &bBase.SHA256, After: &bB.SHA256},
			{Path: "config/app.conf", Kind: shared.FileKindOther, Before: &tBase.SHA256, After: &tB.SHA256},
		}},
	}

	res, err := history.CompareThreeWay(ctx, store, []shared.Commit{ca}, []shared.Commit{cb})
	if err != nil {
		t.Fatalf("CompareThreeWay: %v", err)
	}
	if len(res.Conflicts) != 2 {
		t.Fatalf("expected 2 conflicts, got %+v", res.Conflicts)
	}
	for _, c := range res.Conflicts {
		if c.Kind != shared.ConflictFile || c.Preview != "" {
			t.Fatalf("expected file conflict without preview, got %+v", c)
		}
	}
}

func TestFlattenCommits(t *testing.T) {
	now := time.Now().UTC()
	h0, h1, h2 := "h0", "h1", "h2"
	spec := shared.ServiceSpec{Name: "temp", Start: "npm run temp"}

	commits := []shared.Commit{
		{
			ID: "c1", MachineID: "vm-a", Actor: "a", Why: "first", Tests: shared.TestPassed, CreatedAt: now,
			Changes: shared.ChangeSet{
				Files: []shared.FileChange{
					{Path: "edited.js", Kind: shared.FileKindGit, Before: &h0, After: &h1},
					{Path: "reverted.js", Kind: shared.FileKindGit, Before: &h0, After: &h1},
				},
				Database: shared.DatabaseChanges{
					Rows: []shared.RowChange{
						{Table: "jobs", PK: map[string]any{"id": 1}, Op: shared.RowOpInsert, After: map[string]any{"id": 1, "status": "queued"}},
						{Table: "jobs", PK: map[string]any{"id": 2}, Op: shared.RowOpInsert, After: map[string]any{"id": 2, "status": "queued"}},
						{Table: "orders", PK: map[string]any{"id": 5}, Op: shared.RowOpUpdate, Before: map[string]any{"id": 5, "s": "a"}, After: map[string]any{"id": 5, "s": "b"}},
					},
				},
				Services: []shared.ServiceChange{
					{Name: "temp", Action: shared.ServiceAdded, After: &spec},
				},
			},
		},
		{
			ID: "c2", MachineID: "vm-a", Actor: "a", Why: "second", Tests: shared.TestPassed, CreatedAt: now.Add(time.Minute),
			Changes: shared.ChangeSet{
				Files: []shared.FileChange{
					{Path: "edited.js", Kind: shared.FileKindGit, Before: &h1, After: &h2},
					{Path: "reverted.js", Kind: shared.FileKindGit, Before: &h1, After: &h0},
				},
				Database: shared.DatabaseChanges{
					Rows: []shared.RowChange{
						{Table: "jobs", PK: map[string]any{"id": 1}, Op: shared.RowOpUpdate, After: map[string]any{"id": 1, "status": "done"}},
						{Table: "jobs", PK: map[string]any{"id": 2}, Op: shared.RowOpDelete},
						{Table: "orders", PK: map[string]any{"id": 5}, Op: shared.RowOpDelete, Before: map[string]any{"id": 5, "s": "b"}},
					},
				},
				Services: []shared.ServiceChange{
					{Name: "temp", Action: shared.ServiceRemoved, Before: &spec},
				},
			},
		},
	}

	net := history.FlattenCommits(commits)

	if f, ok := net.Files["edited.js"]; !ok || *f.Before != h0 || *f.After != h2 {
		t.Fatalf("edited.js expected h0->h2, got %+v (ok=%v)", f, ok)
	}
	if _, ok := net.Files["reverted.js"]; ok {
		t.Fatal("reverted.js should have been dropped as a no-op")
	}
	if r, ok := net.Rows[history.RowKey("jobs", map[string]any{"id": 1})]; !ok || r.Op != shared.RowOpInsert || r.After["status"] != "done" {
		t.Fatalf("jobs:1 expected insert(done), got %+v (ok=%v)", r, ok)
	}
	if _, ok := net.Rows[history.RowKey("jobs", map[string]any{"id": 2})]; ok {
		t.Fatal("jobs:2 insert+delete should have been dropped as a no-op")
	}
	if r, ok := net.Rows[history.RowKey("orders", map[string]any{"id": 5})]; !ok || r.Op != shared.RowOpDelete || r.Before["s"] != "a" {
		t.Fatalf("orders:5 expected delete with original before s=a, got %+v (ok=%v)", r, ok)
	}
	if _, ok := net.Services["temp"]; ok {
		t.Fatal("service temp add+remove should have been dropped as a no-op")
	}
}

func TestCompareThreeWayRowDeleteUpdateMigrationAndIdentical(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	ver := "1.2.3"

	ca := shared.Commit{
		ID: "ca", MachineID: "vm-a", Actor: "a", Why: "a", Tests: shared.TestPassed, CreatedAt: now,
		Changes: shared.ChangeSet{
			Packages: []shared.PackageChange{{Manager: "npm", Name: "zod", After: &ver}},
			Database: shared.DatabaseChanges{
				Migrations: []shared.MigrationChange{{Path: "migrations/005.sql", Hash: "hashA", OrderKey: "005.sql"}},
				Rows: []shared.RowChange{
					{Table: "orders", PK: map[string]any{"id": 7}, Op: shared.RowOpDelete, Before: map[string]any{"id": 7, "status": "pending"}},
				},
			},
		},
	}
	cb := shared.Commit{
		ID: "cb", MachineID: "vm-b", Actor: "b", Why: "b", Tests: shared.TestPassed, CreatedAt: now,
		Changes: shared.ChangeSet{
			Packages: []shared.PackageChange{{Manager: "npm", Name: "zod", After: &ver}},
			Database: shared.DatabaseChanges{
				Migrations: []shared.MigrationChange{{Path: "migrations/005.sql", Hash: "hashB", OrderKey: "005.sql"}},
				Rows: []shared.RowChange{
					{Table: "orders", PK: map[string]any{"id": 7}, Op: shared.RowOpUpdate, Before: map[string]any{"id": 7, "status": "pending"}, After: map[string]any{"id": 7, "status": "shipped"}},
				},
			},
		},
	}

	res, err := history.CompareThreeWay(ctx, nil, []shared.Commit{ca}, []shared.Commit{cb})
	if err != nil {
		t.Fatalf("CompareThreeWay: %v", err)
	}

	// Identical package should be applied once with no conflict.
	if len(res.Actions) != 1 || res.Actions[0].Kind != "install_package" || res.Actions[0].Target != "npm:zod" {
		t.Fatalf("expected single install_package action for npm:zod, got %+v", res.Actions)
	}

	kinds := make([]shared.ConflictKind, len(res.Conflicts))
	for i, c := range res.Conflicts {
		kinds[i] = c.Kind
	}
	if !slices.Contains(kinds, shared.ConflictMigration) || !slices.Contains(kinds, shared.ConflictRowDeleteUpdate) {
		t.Fatalf("expected migration and row_delete_update conflicts, got %v", kinds)
	}
}
