package history_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/cridiv/Eden/history"
	"github.com/cridiv/Eden/history/pgcapture"
	"github.com/cridiv/Eden/shared"
)

func uploadBlobHTTP(t *testing.T, srv http.Handler, addr string, data []byte) string {
	t.Helper()
	rec := doRequest(t, srv, http.MethodPost, "/v1/blobs", addr, data, "application/octet-stream")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /v1/blobs status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out shared.PutBlobResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode PutBlobResponse: %v", err)
	}
	return out.SHA256
}

func postCommitHTTP(t *testing.T, srv http.Handler, addr string, c shared.Commit) {
	t.Helper()
	rec := doRequest(t, srv, http.MethodPost, "/v1/commits", addr, mustJSON(t, shared.CreateCommitRequest{Commit: c}), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/commits %s status=%d body=%s", c.ID, rec.Code, rec.Body.String())
	}
}

func postCheckpointHTTP(t *testing.T, srv http.Handler, addr string, cp shared.Checkpoint) {
	t.Helper()
	rec := doRequest(t, srv, http.MethodPost, "/v1/checkpoints", addr, mustJSON(t, shared.CreateCheckpointRequest{Checkpoint: cp}), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/checkpoints %s status=%d body=%s", cp.ID, rec.Code, rec.Body.String())
	}
}

func postLineageHTTP(t *testing.T, srv http.Handler, addr, machineID string, parentCP *string) {
	t.Helper()
	rec := doRequest(t, srv, http.MethodPost, "/v1/lineage", addr, mustJSON(t, shared.RecordLineageRequest{
		MachineID:          machineID,
		ParentCheckpointID: parentCP,
	}), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /v1/lineage %s status=%d body=%s", machineID, rec.Code, rec.Body.String())
	}
}

// Group 1: Full end-to-end clean merge across HTTP, git merge-file, pgcapture parsing, and transactional DB apply.
func TestE2ECleanMergeFullStack(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	resolver := history.NewStaticResolver(map[string]string{
		"10.0.0.1": "vm-base",
		"10.0.0.2": "vm-agent-a",
		"10.0.0.3": "vm-agent-b",
	})
	srv, db, blobs := newWiredTestServer(t, dataDir, resolver)
	defer db.Close()

	t0 := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	port8000 := 8000
	apiSpec := shared.ServiceSpec{Name: "api", Start: "npm start", Port: &port8000}
	workerSpec := shared.ServiceSpec{Name: "worker", Start: "npm run worker"}

	// 1. Base checkpoint: 5-line checkout.js + api service on 8000 + initial order row.
	baseCode := []byte("const currency = 'USD';\nconst retries = 0;\nfunction pay(order) {\n  return charge(order.total);\n}\n")
	baseCodeSHA := uploadBlobHTTP(t, srv, "10.0.0.1:4000", baseCode)

	postCommitHTTP(t, srv, "10.0.0.1:4001", shared.Commit{
		ID: "c-base", MachineID: "vm-base", Actor: "setup", Why: "base", Tests: shared.TestPassed, CreatedAt: t0,
		Changes: shared.ChangeSet{
			Files:    []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, After: &baseCodeSHA}},
			Services: []shared.ServiceChange{{Name: "api", Action: shared.ServiceAdded, After: &apiSpec}},
		},
	})
	postCheckpointHTTP(t, srv, "10.0.0.1:4002", shared.Checkpoint{
		ID: "cp-base", CommitID: "c-base", MachineID: "vm-base", PointID: "pt-base", Complete: true, CreatedAt: t0,
	})

	// 2. Fork A edits line 2 of checkout.js, adds migration 004_retry.sql, and restarts api.
	postLineageHTTP(t, srv, "10.0.0.2:4000", "vm-agent-a", strPtr("cp-base"))
	codeA := []byte("const currency = 'USD';\nconst retries = 3;\nfunction pay(order) {\n  return charge(order.total);\n}\n")
	codeASHA := uploadBlobHTTP(t, srv, "10.0.0.2:4001", codeA)
	migSQL := []byte("ALTER TABLE orders ADD COLUMN retry_count INTEGER NOT NULL DEFAULT 0;\n")
	migSHA := uploadBlobHTTP(t, srv, "10.0.0.2:4002", migSQL)

	postCommitHTTP(t, srv, "10.0.0.2:4003", shared.Commit{
		ID: "c-a", MachineID: "vm-agent-a", Actor: "agent-a", Why: "add retries + migration", Tests: shared.TestPassed, CreatedAt: t0.Add(time.Minute),
		Changes: shared.ChangeSet{
			Files: []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, Before: &baseCodeSHA, After: &codeASHA}},
			Database: shared.DatabaseChanges{
				Migrations: []shared.MigrationChange{{Path: "migrations/004_retry.sql", Hash: migSHA, OrderKey: "004_retry.sql"}},
			},
			Services: []shared.ServiceChange{{Name: "api", Action: shared.ServiceRestarted}},
		},
	})
	postCheckpointHTTP(t, srv, "10.0.0.2:4004", shared.Checkpoint{
		ID: "cp-a", CommitID: "c-a", MachineID: "vm-agent-a", PointID: "pt-a", ParentCheckpointID: strPtr("cp-base"), Complete: true, CreatedAt: t0.Add(time.Minute),
	})

	// 3. Fork B edits line 4 of checkout.js (non-overlapping!), installs nodemailer, adds worker,
	//    and captures a Postgres INSERT decoded by pgcapture!
	postLineageHTTP(t, srv, "10.0.0.3:4000", "vm-agent-b", strPtr("cp-base"))
	codeB := []byte("const currency = 'USD';\nconst retries = 0;\nfunction pay(order) {\n  return chargeWithReceipt(order.total);\n}\n")
	codeBSHA := uploadBlobHTTP(t, srv, "10.0.0.3:4001", codeB)

	decodedOp, err := pgcapture.ParseTestDecodingLine(`table public.jobs: INSERT: id[integer]:10 kind[text]:'welcome_email' status[text]:'queued'`)
	if err != nil {
		t.Fatalf("ParseTestDecodingLine: %v", err)
	}
	jobRow, keep, err := pgcapture.BuildRowChange(decodedOp, []string{"id"})
	if err != nil || !keep {
		t.Fatalf("BuildRowChange: keep=%v err=%v", keep, err)
	}

	ver := "6.9.15"
	postCommitHTTP(t, srv, "10.0.0.3:4002", shared.Commit{
		ID: "c-b", MachineID: "vm-agent-b", Actor: "agent-b", Why: "add email worker + receipt", Tests: shared.TestPassed, CreatedAt: t0.Add(2 * time.Minute),
		Changes: shared.ChangeSet{
			Files:    []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, Before: &baseCodeSHA, After: &codeBSHA}},
			Packages: []shared.PackageChange{{Manager: "npm", Name: "nodemailer", After: &ver}},
			Database: shared.DatabaseChanges{Rows: []shared.RowChange{jobRow}},
			Services: []shared.ServiceChange{{Name: "worker", Action: shared.ServiceAdded, After: &workerSpec}},
		},
	})
	postCheckpointHTTP(t, srv, "10.0.0.3:4003", shared.Checkpoint{
		ID: "cp-b", CommitID: "c-b", MachineID: "vm-agent-b", PointID: "pt-b", ParentCheckpointID: strPtr("cp-base"), Complete: true, CreatedAt: t0.Add(2 * time.Minute),
	})

	// 4. POST /v1/merge/plan
	planRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.0.2:4010", mustJSON(t, shared.MergePlanRequest{
		ForkA: "vm-agent-a",
		ForkB: "vm-agent-b",
	}), "application/json")
	if planRec.Code != http.StatusOK {
		t.Fatalf("POST /v1/merge/plan status=%d body=%s", planRec.Code, planRec.Body.String())
	}
	var plan shared.MergePlan
	if err := json.Unmarshal(planRec.Body.Bytes(), &plan); err != nil {
		t.Fatalf("decode MergePlan: %v", err)
	}
	if len(plan.Conflicts) != 0 {
		t.Fatalf("expected 0 conflicts, got %+v", plan.Conflicts)
	}

	// 5. Download auto-merged checkout.js via GET /v1/blobs/{sha} and verify BOTH edits are present.
	var mergedFileSHA string
	var rowChanges []shared.RowChange
	for _, act := range plan.Actions {
		switch act.Kind {
		case "write_file":
			if act.Target == "src/checkout.js" {
				mergedFileSHA = act.Value.(map[string]any)["sha256"].(string)
			}
		case "apply_row":
			raw, _ := json.Marshal(act.Value)
			var rc shared.RowChange
			if err := json.Unmarshal(raw, &rc); err != nil {
				t.Fatalf("decode apply_row: %v", err)
			}
			rowChanges = append(rowChanges, rc)
		}
	}
	if mergedFileSHA == "" {
		t.Fatalf("expected merged write_file action for src/checkout.js in %+v", plan.Actions)
	}
	dlRec := doRequest(t, srv, http.MethodGet, "/v1/blobs/"+mergedFileSHA, "10.0.0.2:4011", nil, "")
	if dlRec.Code != http.StatusOK {
		t.Fatalf("GET merged blob status=%d body=%s", dlRec.Code, dlRec.Body.String())
	}
	wantMerged := []byte("const currency = 'USD';\nconst retries = 3;\nfunction pay(order) {\n  return chargeWithReceipt(order.total);\n}\n")
	if !bytes.Equal(dlRec.Body.Bytes(), wantMerged) {
		t.Fatalf("merged checkout.js mismatch:\ngot:  %q\nwant: %q", dlRec.Body.Bytes(), wantMerged)
	}

	// 6. Execute migrations + rows on a real copy of base DB via ApplyDBMerge.
	appDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open app sqlite: %v", err)
	}
	defer appDB.Close()
	if _, err := appDB.ExecContext(ctx, `
		CREATE TABLE orders (id INTEGER PRIMARY KEY, status TEXT NOT NULL, total INTEGER NOT NULL);
		CREATE TABLE jobs (id INTEGER PRIMARY KEY, kind TEXT NOT NULL, status TEXT NOT NULL);
		INSERT INTO orders (id, status, total) VALUES (1, 'pending', 4200);
	`); err != nil {
		t.Fatalf("seed appDB: %v", err)
	}

	scripts, err := history.LoadMigrationScripts(ctx, blobs, plan.MigrationsInOrder)
	if err != nil {
		t.Fatalf("LoadMigrationScripts: %v", err)
	}
	if err := history.ApplyDBMerge(ctx, history.NewSQLDBRunner(appDB, history.DialectQuestionMark), scripts, rowChanges); err != nil {
		t.Fatalf("ApplyDBMerge: %v", err)
	}

	var retryCount int
	if err := appDB.QueryRowContext(ctx, `SELECT retry_count FROM orders WHERE id = 1`).Scan(&retryCount); err != nil || retryCount != 0 {
		t.Fatalf("expected orders.retry_count=0 from migration, got %d (err=%v)", retryCount, err)
	}
	var kind string
	if err := appDB.QueryRowContext(ctx, `SELECT kind FROM jobs WHERE id = 10`).Scan(&kind); err != nil || kind != "welcome_email" {
		t.Fatalf("expected jobs #10 welcome_email, got %q (err=%v)", kind, err)
	}
}

// Group 2: All 7 conflict kinds over HTTP + partial resolution + custom resolution.
func TestE2EAllConflictKindsAndResolutions(t *testing.T) {
	resolver := history.NewStaticResolver(map[string]string{
		"10.0.0.1": "vm-base",
		"10.0.0.2": "vm-a",
		"10.0.0.3": "vm-b",
	})
	srv, db, _ := newWiredTestServer(t, t.TempDir(), resolver)
	defer db.Close()

	t0 := time.Date(2026, 12, 27, 11, 0, 0, 0, time.UTC)
	port8000, port9000 := 8000, 9000
	apiSpec := shared.ServiceSpec{Name: "api", Start: "npm start", Port: &port8000}
	metricsSpec := shared.ServiceSpec{Name: "metrics", Start: "npm run metrics", Port: &port9000}
	adminSpec := shared.ServiceSpec{Name: "admin", Start: "npm run admin", Port: &port9000}

	// Base blobs
	codeBase := uploadBlobHTTP(t, srv, "10.0.0.1:4000", []byte("return charge(total);\n"))
	binBase := uploadBlobHTTP(t, srv, "10.0.0.1:4001", []byte{0x89, 0x50, 0x00, 0x01})
	cfgBase := uploadBlobHTTP(t, srv, "10.0.0.1:4002", []byte("mode=dev\n"))

	postCommitHTTP(t, srv, "10.0.0.1:4003", shared.Commit{
		ID: "c0", MachineID: "vm-base", Actor: "setup", Why: "base", Tests: shared.TestPassed, CreatedAt: t0,
		Changes: shared.ChangeSet{
			Files: []shared.FileChange{
				{Path: "src/checkout.js", Kind: shared.FileKindGit, After: &codeBase},
				{Path: "assets/logo.bin", Kind: shared.FileKindGit, After: &binBase},
				{Path: "etc/app.conf", Kind: shared.FileKindOther, After: &cfgBase},
			},
			Services: []shared.ServiceChange{{Name: "api", Action: shared.ServiceAdded, After: &apiSpec}},
		},
	})
	postCheckpointHTTP(t, srv, "10.0.0.1:4004", shared.Checkpoint{
		ID: "cp-0", CommitID: "c0", MachineID: "vm-base", PointID: "pt-0", Complete: true, CreatedAt: t0,
	})

	// Fork A blobs & changes
	codeA := uploadBlobHTTP(t, srv, "10.0.0.2:4000", []byte("return chargeWithFee(total);\n"))
	binA := uploadBlobHTTP(t, srv, "10.0.0.2:4001", []byte{0x89, 0x50, 0x00, 0x0a})
	cfgA := uploadBlobHTTP(t, srv, "10.0.0.2:4002", []byte("mode=prod-a\n"))
	migA := uploadBlobHTTP(t, srv, "10.0.0.2:4003", []byte("ALTER TABLE orders ADD COLUMN a INT;\n"))

	postCommitHTTP(t, srv, "10.0.0.2:4004", shared.Commit{
		ID: "ca", MachineID: "vm-a", Parent: strPtr("c0"), Actor: "a", Why: "fork a", Tests: shared.TestPassed, CreatedAt: t0.Add(time.Minute),
		Changes: shared.ChangeSet{
			Files: []shared.FileChange{
				{Path: "src/checkout.js", Kind: shared.FileKindGit, Before: &codeBase, After: &codeA},
				{Path: "assets/logo.bin", Kind: shared.FileKindGit, Before: &binBase, After: &binA},
				{Path: "etc/app.conf", Kind: shared.FileKindOther, Before: &cfgBase, After: &cfgA},
			},
			Packages: []shared.PackageChange{
				{Manager: "npm", Name: "express", Before: strPtr("4.18.0"), After: strPtr("4.20.0")},
				{Manager: "npm", Name: "lodash", Before: strPtr("4.17.20"), After: nil}, // deleted on A
			},
			Database: shared.DatabaseChanges{
				Migrations: []shared.MigrationChange{{Path: "migrations/005_col.sql", Hash: migA, OrderKey: "005_col.sql"}},
				Rows: []shared.RowChange{
					{Table: "orders", PK: map[string]any{"id": 1}, Op: shared.RowOpUpdate, Before: map[string]any{"id": 1, "status": "pending"}, After: map[string]any{"id": 1, "status": "paid"}},
					{Table: "orders", PK: map[string]any{"id": 2}, Op: shared.RowOpInsert, After: map[string]any{"id": 2, "total": 1500}},
					{Table: "orders", PK: map[string]any{"id": 3}, Op: shared.RowOpDelete, Before: map[string]any{"id": 3, "status": "old"}},
				},
			},
			Services: []shared.ServiceChange{{Name: "metrics", Action: shared.ServiceAdded, After: &metricsSpec}},
		},
	})
	postCheckpointHTTP(t, srv, "10.0.0.2:4005", shared.Checkpoint{
		ID: "cp-a", CommitID: "ca", MachineID: "vm-a", PointID: "pt-a", ParentCheckpointID: strPtr("cp-0"), Complete: true, CreatedAt: t0.Add(time.Minute),
	})

	// Fork B blobs & changes
	codeB := uploadBlobHTTP(t, srv, "10.0.0.3:4000", []byte("return chargeWithDiscount(total);\n"))
	binB := uploadBlobHTTP(t, srv, "10.0.0.3:4001", []byte{0x89, 0x50, 0x00, 0x0b})
	cfgB := uploadBlobHTTP(t, srv, "10.0.0.3:4002", []byte("mode=prod-b\n"))
	migB := uploadBlobHTTP(t, srv, "10.0.0.3:4003", []byte("ALTER TABLE orders ADD COLUMN b INT;\n"))

	postCommitHTTP(t, srv, "10.0.0.3:4004", shared.Commit{
		ID: "cb", MachineID: "vm-b", Parent: strPtr("c0"), Actor: "b", Why: "fork b", Tests: shared.TestPassed, CreatedAt: t0.Add(time.Minute),
		Changes: shared.ChangeSet{
			Files: []shared.FileChange{
				{Path: "src/checkout.js", Kind: shared.FileKindGit, Before: &codeBase, After: &codeB},
				{Path: "assets/logo.bin", Kind: shared.FileKindGit, Before: &binBase, After: &binB},
				{Path: "etc/app.conf", Kind: shared.FileKindOther, Before: &cfgBase, After: &cfgB},
			},
			Packages: []shared.PackageChange{
				{Manager: "npm", Name: "express", Before: strPtr("4.18.0"), After: strPtr("5.0.0")},
				{Manager: "npm", Name: "lodash", Before: strPtr("4.17.20"), After: strPtr("4.17.21")}, // updated on B
			},
			Database: shared.DatabaseChanges{
				Migrations: []shared.MigrationChange{{Path: "migrations/005_col.sql", Hash: migB, OrderKey: "005_col.sql"}},
				Rows: []shared.RowChange{
					{Table: "orders", PK: map[string]any{"id": 1}, Op: shared.RowOpUpdate, Before: map[string]any{"id": 1, "status": "pending"}, After: map[string]any{"id": 1, "status": "cancelled"}},
					{Table: "orders", PK: map[string]any{"id": 2}, Op: shared.RowOpInsert, After: map[string]any{"id": 2, "total": 9900}},
					{Table: "orders", PK: map[string]any{"id": 3}, Op: shared.RowOpUpdate, Before: map[string]any{"id": 3, "status": "old"}, After: map[string]any{"id": 3, "status": "renewed"}},
				},
			},
			Services: []shared.ServiceChange{{Name: "admin", Action: shared.ServiceAdded, After: &adminSpec}},
		},
	})
	postCheckpointHTTP(t, srv, "10.0.0.3:4005", shared.Checkpoint{
		ID: "cp-b", CommitID: "cb", MachineID: "vm-b", PointID: "pt-b", ParentCheckpointID: strPtr("cp-0"), Complete: true, CreatedAt: t0.Add(time.Minute),
	})

	// Dry-run: verify all 7 distinct conflict kinds are present (10 total conflicts).
	dryRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.0.2:4010", mustJSON(t, shared.MergePlanRequest{
		ForkA: "vm-a",
		ForkB: "vm-b",
	}), "application/json")
	if dryRec.Code != http.StatusOK {
		t.Fatalf("dry-run status=%d body=%s", dryRec.Code, dryRec.Body.String())
	}
	var dry shared.MergePlan
	_ = json.Unmarshal(dryRec.Body.Bytes(), &dry)
	if len(dry.Conflicts) != 10 {
		t.Fatalf("expected 10 total conflicts, got %d: %+v", len(dry.Conflicts), dry.Conflicts)
	}

	seenKinds := map[shared.ConflictKind]bool{}
	for _, c := range dry.Conflicts {
		seenKinds[c.Kind] = true
		if c.Target == "src/checkout.js" && !strings.Contains(c.Preview, "<<<<<<< fork-a") {
			t.Fatalf("expected git conflict preview on src/checkout.js, got %q", c.Preview)
		}
		if (c.Target == "assets/logo.bin" || c.Target == "etc/app.conf") && c.Preview != "" {
			t.Fatalf("expected empty preview on binary/non-git %s, got %q", c.Target, c.Preview)
		}
	}
	for _, k := range []shared.ConflictKind{
		shared.ConflictFile,
		shared.ConflictPackage,
		shared.ConflictServicePort,
		shared.ConflictRowUpdate,
		shared.ConflictRowPKCollision,
		shared.ConflictRowDeleteUpdate,
		shared.ConflictMigration,
	} {
		if !seenKinds[k] {
			t.Fatalf("missing expected conflict kind %q in %+v", k, seenKinds)
		}
	}

	// Partial resolution: resolve 3 conflicts, verify 7 remain.
	partialRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.0.2:4011", mustJSON(t, shared.MergePlanRequest{
		ForkA: "vm-a",
		ForkB: "vm-b",
		Resolutions: []shared.ConflictResolution{
			{ConflictID: dry.Conflicts[0].ID, Choice: "a"},
			{ConflictID: dry.Conflicts[1].ID, Choice: "b"},
			{ConflictID: dry.Conflicts[2].ID, Choice: "base"},
		},
	}), "application/json")
	var partial shared.MergePlan
	_ = json.Unmarshal(partialRec.Body.Bytes(), &partial)
	if len(partial.Conflicts) != 7 {
		t.Fatalf("expected 7 remaining conflicts after resolving 3 of 10, got %d", len(partial.Conflicts))
	}

	// Full resolution mixing a, b, base, and custom (hand-merged checkout.js + custom order #1).
	customCheckoutSHA := uploadBlobHTTP(t, srv, "10.0.0.2:4012", []byte("return chargeWithFeeAndDiscount(total);\n"))
	var fullRes []shared.ConflictResolution
	for _, c := range dry.Conflicts {
		switch {
		case c.Target == "src/checkout.js":
			fullRes = append(fullRes, shared.ConflictResolution{ConflictID: c.ID, Choice: "custom", Custom: customCheckoutSHA})
		case c.Kind == shared.ConflictRowUpdate:
			fullRes = append(fullRes, shared.ConflictResolution{ConflictID: c.ID, Choice: "custom", Custom: map[string]any{"id": 1, "status": "manual_review"}})
		case c.Kind == shared.ConflictPackage && c.Target == "npm:express":
			fullRes = append(fullRes, shared.ConflictResolution{ConflictID: c.ID, Choice: "custom", Custom: "4.21.0"})
		case c.Kind == shared.ConflictRowPKCollision:
			fullRes = append(fullRes, shared.ConflictResolution{ConflictID: c.ID, Choice: "base"})
		default:
			fullRes = append(fullRes, shared.ConflictResolution{ConflictID: c.ID, Choice: "a"})
		}
	}

	fullRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.0.2:4013", mustJSON(t, shared.MergePlanRequest{
		ForkA:       "vm-a",
		ForkB:       "vm-b",
		Resolutions: fullRes,
	}), "application/json")
	if fullRec.Code != http.StatusOK {
		t.Fatalf("full resolution status=%d body=%s", fullRec.Code, fullRec.Body.String())
	}
	var fullPlan shared.MergePlan
	_ = json.Unmarshal(fullRec.Body.Bytes(), &fullPlan)
	if len(fullPlan.Conflicts) != 0 {
		t.Fatalf("expected 0 remaining conflicts, got %+v", fullPlan.Conflicts)
	}
	if !slices.Contains(fullPlan.ServicesToRestart, "metrics") {
		t.Fatalf("expected metrics in ServicesToRestart, got %v", fullPlan.ServicesToRestart)
	}
}

// Group 3: Safety gates, spoofing protection, disk corruption detection, and max blob size limit.
func TestE2ESafetyGatesAndSecurity(t *testing.T) {
	dataDir := t.TempDir()
	resolver := history.NewStaticResolver(map[string]string{
		"10.0.0.1": "vm-alpha",
		"10.0.0.2": "vm-beta",
	})
	db, err := history.OpenDB(filepath.Join(dataDir, "eden.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()
	blobs, err := history.NewBlobStore(filepath.Join(dataDir, "blobs"), db)
	if err != nil {
		t.Fatalf("NewBlobStore: %v", err)
	}
	planner, err := history.NewPlanner(db, blobs)
	if err != nil {
		t.Fatalf("NewPlanner: %v", err)
	}
	srv, err := history.NewServer(
		db,
		blobs,
		resolver,
		history.WithDiffFunc(planner.Diff),
		history.WithMergePlanFunc(planner.PlanMerge),
		history.WithMaxBlobBytes(64), // small limit for 413 test
	)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	// Oversized blob rejected with 413.
	bigRec := doRequest(t, srv, http.MethodPost, "/v1/blobs", "10.0.0.1:4000", bytes.Repeat([]byte("x"), 65), "application/octet-stream")
	if bigRec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized blob expected 413, got %d: %s", bigRec.Code, bigRec.Body.String())
	}

	// Valid blob uploaded, then tampered on disk -> GET returns 500 INTEGRITY_ERROR.
	sha := uploadBlobHTTP(t, srv, "10.0.0.1:4001", []byte("clean content"))
	diskPath := filepath.Join(dataDir, "blobs", sha[:2], sha)
	if err := os.WriteFile(diskPath, []byte("corrupted!!"), 0o644); err != nil {
		t.Fatalf("tamper blob: %v", err)
	}
	corruptRec := doRequest(t, srv, http.MethodGet, "/v1/blobs/"+sha, "10.0.0.1:4002", nil, "")
	if corruptRec.Code != http.StatusInternalServerError {
		t.Fatalf("tampered blob expected 500, got %d: %s", corruptRec.Code, corruptRec.Body.String())
	}
	if apiErr := decodeAPIError(t, corruptRec); apiErr.Code != "INTEGRITY_ERROR" {
		t.Fatalf("expected INTEGRITY_ERROR, got %+v", apiErr)
	}

	// Unmapped IP blocked with 401.
	unauthRec := doRequest(t, srv, http.MethodGet, "/v1/events", "10.0.0.99:4003", nil, "")
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown IP expected 401, got %d", unauthRec.Code)
	}
}

// Group 4: Restart durability + deep nested forks skipping an incomplete capture.
func TestE2ERestartAndNestedLineage(t *testing.T) {
	dataDir := t.TempDir()
	resolver := history.NewStaticResolver(map[string]string{
		"10.0.0.1": "vm-base",
		"10.0.0.2": "vm-a",
		"10.0.0.3": "vm-grandchild",
	})
	srv, db, _ := newWiredTestServer(t, dataDir, resolver)

	t0 := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	baseBlob := uploadBlobHTTP(t, srv, "10.0.0.1:4000", []byte("v0\n"))
	postCommitHTTP(t, srv, "10.0.0.1:4001", shared.Commit{
		ID: "c0", MachineID: "vm-base", Actor: "setup", Why: "base", Tests: shared.TestPassed, CreatedAt: t0,
		Changes: shared.ChangeSet{Files: []shared.FileChange{{Path: "a.txt", Kind: shared.FileKindGit, After: &baseBlob}}},
	})
	postCheckpointHTTP(t, srv, "10.0.0.1:4002", shared.Checkpoint{
		ID: "cp-base", CommitID: "c0", MachineID: "vm-base", PointID: "pt-base", Complete: true, CreatedAt: t0,
	})

	// vm-a takes cp-a1 (complete), cp-a-bad (incomplete), then cp-a2 (complete).
	a1Blob := uploadBlobHTTP(t, srv, "10.0.0.2:4000", []byte("v1\n"))
	postCommitHTTP(t, srv, "10.0.0.2:4001", shared.Commit{
		ID: "ca1", MachineID: "vm-a", Actor: "a", Why: "a1", Tests: shared.TestPassed, CreatedAt: t0.Add(time.Minute),
		Changes: shared.ChangeSet{Files: []shared.FileChange{{Path: "a.txt", Kind: shared.FileKindGit, Before: &baseBlob, After: &a1Blob}}},
	})
	postCheckpointHTTP(t, srv, "10.0.0.2:4002", shared.Checkpoint{
		ID: "cp-a1", CommitID: "ca1", MachineID: "vm-a", PointID: "pt-a1", ParentCheckpointID: strPtr("cp-base"), Complete: true, CreatedAt: t0.Add(time.Minute),
	})
	postCheckpointHTTP(t, srv, "10.0.0.2:4003", shared.Checkpoint{
		ID: "cp-a-bad", CommitID: "ca1", MachineID: "vm-a", PointID: "pt-bad", ParentCheckpointID: strPtr("cp-base"), Complete: false, CreatedAt: t0.Add(2 * time.Minute),
	})

	a2Blob := uploadBlobHTTP(t, srv, "10.0.0.2:4004", []byte("v2-from-a\n"))
	postCommitHTTP(t, srv, "10.0.0.2:4005", shared.Commit{
		ID: "ca2", MachineID: "vm-a", Parent: strPtr("ca1"), Actor: "a", Why: "a2", Tests: shared.TestPassed, CreatedAt: t0.Add(3 * time.Minute),
		Changes: shared.ChangeSet{Files: []shared.FileChange{{Path: "only-a.txt", Kind: shared.FileKindGit, After: &a2Blob}}},
	})
	postCheckpointHTTP(t, srv, "10.0.0.2:4006", shared.Checkpoint{
		ID: "cp-a2", CommitID: "ca2", MachineID: "vm-a", PointID: "pt-a2", ParentCheckpointID: strPtr("cp-base"), Complete: true, CreatedAt: t0.Add(3 * time.Minute),
	})

	// vm-grandchild forks from cp-a1.
	gcBlob := uploadBlobHTTP(t, srv, "10.0.0.3:4000", []byte("v2-from-gc\n"))
	postLineageHTTP(t, srv, "10.0.0.3:4001", "vm-grandchild", strPtr("cp-a1"))
	postCommitHTTP(t, srv, "10.0.0.3:4002", shared.Commit{
		ID: "cgc", MachineID: "vm-grandchild", Actor: "gc", Why: "gc edit", Tests: shared.TestPassed, CreatedAt: t0.Add(4 * time.Minute),
		Changes: shared.ChangeSet{Files: []shared.FileChange{{Path: "only-gc.txt", Kind: shared.FileKindGit, After: &gcBlob}}},
	})
	postCheckpointHTTP(t, srv, "10.0.0.3:4003", shared.Checkpoint{
		ID: "cp-gc", CommitID: "cgc", MachineID: "vm-grandchild", PointID: "pt-gc", ParentCheckpointID: strPtr("cp-a1"), Complete: true, CreatedAt: t0.Add(4 * time.Minute),
	})

	// Simulate full service restart mid-workflow!
	if err := db.Close(); err != nil {
		t.Fatalf("db.Close: %v", err)
	}
	srv, db, _ = newWiredTestServer(t, dataDir, resolver)
	defer db.Close()

	planRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.0.2:5000", mustJSON(t, shared.MergePlanRequest{
		ForkA: "vm-a",
		ForkB: "vm-grandchild",
	}), "application/json")
	if planRec.Code != http.StatusOK {
		t.Fatalf("POST /v1/merge/plan after restart status=%d body=%s", planRec.Code, planRec.Body.String())
	}
	var plan shared.MergePlan
	_ = json.Unmarshal(planRec.Body.Bytes(), &plan)
	if plan.BaseCheckpointID != "cp-a1" {
		t.Fatalf("expected nearest base cp-a1 (skipping incomplete cp-a-bad), got %q", plan.BaseCheckpointID)
	}
	if len(plan.Conflicts) != 0 || len(plan.Actions) != 2 {
		t.Fatalf("expected 0 conflicts and 2 write_file actions, got conflicts=%d actions=%+v", len(plan.Conflicts), plan.Actions)
	}
}

// Group 5: 10 concurrent VMs hammering blobs, commits, checkpoints, diff, merge/plan, and events under -race.
func TestE2EConcurrentVMsAndRaceSafety(t *testing.T) {
	const numVMs = 10
	entries := map[string]string{"10.0.0.1": "vm-base"}
	for i := 0; i < numVMs; i++ {
		entries[fmt.Sprintf("10.0.1.%d", i+1)] = fmt.Sprintf("vm-worker-%d", i)
	}
	resolver := history.NewStaticResolver(entries)
	srv, db, _ := newWiredTestServer(t, t.TempDir(), resolver)
	defer db.Close()

	t0 := time.Date(2026, 12, 27, 13, 0, 0, 0, time.UTC)
	sharedBlob := []byte("shared identical content across all VMs\n")
	baseSHA := uploadBlobHTTP(t, srv, "10.0.0.1:4000", sharedBlob)
	postCommitHTTP(t, srv, "10.0.0.1:4001", shared.Commit{
		ID: "c-root", MachineID: "vm-base", Actor: "setup", Why: "root", Tests: shared.TestPassed, CreatedAt: t0,
		Changes: shared.ChangeSet{Files: []shared.FileChange{{Path: "shared.txt", Kind: shared.FileKindGit, After: &baseSHA}}},
	})
	postCheckpointHTTP(t, srv, "10.0.0.1:4002", shared.Checkpoint{
		ID: "cp-root", CommitID: "c-root", MachineID: "vm-base", PointID: "pt-root", Complete: true, CreatedAt: t0,
	})

	var wg sync.WaitGroup
	errCh := make(chan error, numVMs*4)

	for i := 0; i < numVMs; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ip := fmt.Sprintf("10.0.1.%d:%d", idx+1, 5000+idx)
			mID := fmt.Sprintf("vm-worker-%d", idx)

			// Upload both the identical shared blob (tests concurrent idempotency!) and a unique blob.
			r1 := doRequest(t, srv, http.MethodPost, "/v1/blobs", ip, sharedBlob, "application/octet-stream")
			if r1.Code != http.StatusOK {
				errCh <- fmt.Errorf("%s shared blob: %d %s", mID, r1.Code, r1.Body.String())
				return
			}
			uniqueContent := []byte(fmt.Sprintf("unique output from worker %d\n", idx))
			r2 := doRequest(t, srv, http.MethodPost, "/v1/blobs", ip, uniqueContent, "application/octet-stream")
			if r2.Code != http.StatusOK {
				errCh <- fmt.Errorf("%s unique blob: %d %s", mID, r2.Code, r2.Body.String())
				return
			}
			var putResp shared.PutBlobResponse
			_ = json.Unmarshal(r2.Body.Bytes(), &putResp)

			cID := fmt.Sprintf("c-w-%d", idx)
			cpID := fmt.Sprintf("cp-w-%d", idx)

			rLin := doRequest(t, srv, http.MethodPost, "/v1/lineage", ip, mustJSON(t, shared.RecordLineageRequest{
				MachineID:          mID,
				ParentCheckpointID: strPtr("cp-root"),
			}), "application/json")
			if rLin.Code != http.StatusCreated {
				errCh <- fmt.Errorf("%s lineage: %d %s", mID, rLin.Code, rLin.Body.String())
				return
			}

			rCom := doRequest(t, srv, http.MethodPost, "/v1/commits", ip, mustJSON(t, shared.CreateCommitRequest{
				Commit: shared.Commit{
					ID: cID, MachineID: mID, Parent: strPtr("c-root"), Actor: mID, Why: "concurrent work",
					Tests: shared.TestPassed, CreatedAt: t0.Add(time.Duration(idx+1) * time.Second),
					Changes: shared.ChangeSet{Files: []shared.FileChange{{Path: fmt.Sprintf("worker_%d.txt", idx), Kind: shared.FileKindGit, After: &putResp.SHA256}}},
				},
			}), "application/json")
			if rCom.Code != http.StatusCreated {
				errCh <- fmt.Errorf("%s commit: %d %s", mID, rCom.Code, rCom.Body.String())
				return
			}

			rCP := doRequest(t, srv, http.MethodPost, "/v1/checkpoints", ip, mustJSON(t, shared.CreateCheckpointRequest{
				Checkpoint: shared.Checkpoint{
					ID: cpID, CommitID: cID, MachineID: mID, PointID: fmt.Sprintf("pt-w-%d", idx),
					ParentCheckpointID: strPtr("cp-root"), Complete: true, CreatedAt: t0.Add(time.Duration(idx+1) * time.Second),
				},
			}), "application/json")
			if rCP.Code != http.StatusCreated {
				errCh <- fmt.Errorf("%s checkpoint: %d %s", mID, rCP.Code, rCP.Body.String())
				return
			}

			rEv := doRequest(t, srv, http.MethodGet, "/v1/events?after=0&limit=50", ip, nil, "")
			if rEv.Code != http.StatusOK {
				errCh <- fmt.Errorf("%s events: %d %s", mID, rEv.Code, rEv.Body.String())
			}
		}(i)
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Fatalf("concurrent VM error: %v", err)
	}

	// Merge worker-0 and worker-9 cleanly after concurrent writes.
	planRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.1.1:9000", mustJSON(t, shared.MergePlanRequest{
		ForkA: "vm-worker-0",
		ForkB: "vm-worker-9",
	}), "application/json")
	if planRec.Code != http.StatusOK {
		t.Fatalf("concurrent merge plan status=%d body=%s", planRec.Code, planRec.Body.String())
	}
	var plan shared.MergePlan
	_ = json.Unmarshal(planRec.Body.Bytes(), &plan)
	if plan.BaseCheckpointID != "cp-root" || len(plan.Conflicts) != 0 || len(plan.Actions) != 2 {
		t.Fatalf("unexpected concurrent merge plan: base=%q conflicts=%d actions=%d", plan.BaseCheckpointID, len(plan.Conflicts), len(plan.Actions))
	}
}

// Group 6: Migration + row mismatch rolls back both schema change and earlier rows atomically.
func TestE2EDBMergeAtomicRollback(t *testing.T) {
	ctx := context.Background()
	appDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer appDB.Close()

	if _, err := appDB.ExecContext(ctx, `
		CREATE TABLE orders (id INTEGER PRIMARY KEY, status TEXT NOT NULL);
		INSERT INTO orders (id, status) VALUES (1, 'pending');
	`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	migrations := []history.MigrationScript{
		{
			Meta: shared.MigrationChange{Path: "migrations/005_audit.sql", Hash: "h5", OrderKey: "005_audit.sql"},
			SQL:  `CREATE TABLE audit (id INTEGER PRIMARY KEY, note TEXT NOT NULL);`,
		},
	}
	rows := []shared.RowChange{
		{Table: "audit", PK: map[string]any{"id": 1}, Op: shared.RowOpInsert, After: map[string]any{"id": 1, "note": "valid"}},
		{Table: "audit", PK: map[string]any{"id": 2}, Op: shared.RowOpInsert, After: map[string]any{"id": 2}}, // missing NOT NULL note -> fails!
	}

	if err := history.ApplyDBMerge(ctx, history.NewSQLDBRunner(appDB, history.DialectQuestionMark), migrations, rows); err == nil {
		t.Fatal("expected NOT NULL error, got nil")
	}

	// Verify the migration table itself was rolled back too (atomic DDL+DML transaction!).
	var tableCount int
	if err := appDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='audit'`).Scan(&tableCount); err != nil {
		t.Fatalf("query sqlite_master: %v", err)
	}
	if tableCount != 0 {
		t.Fatalf("expected audit table to be rolled back, found %d", tableCount)
	}
}
