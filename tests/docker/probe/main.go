package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/cridiv/Eden/history"
	"github.com/cridiv/Eden/history/pgcapture"
	"github.com/cridiv/Eden/shared"
)

var (
	baseCode = []byte("const currency = 'USD';\nconst retries = 0;\nfunction pay(order) {\n  return charge(order.total);\n}\n")
	codeA    = []byte("const currency = 'USD';\nconst retries = 3;\nfunction pay(order) {\n  return charge(order.total);\n}\n")
	codeB    = []byte("const currency = 'USD';\nconst retries = 0;\nfunction pay(order) {\n  return chargeWithReceipt(order.total);\n}\n")
	migSQL   = []byte("ALTER TABLE orders ADD COLUMN retry_count INTEGER NOT NULL DEFAULT 0;\n")
)

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		log.Fatalf("usage: eden-probe <seed-base|spoof-test|fork-a|fork-b|verify-merge|conflict-a|conflict-b|verify-conflicts|verify-rollback>")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	historyURL := strings.TrimRight(os.Getenv("EDEN_HISTORY_URL"), "/")
	dsn := os.Getenv("DATABASE_URL")

	start := time.Now()
	var err error
	switch os.Args[1] {
	case "seed-base":
		err = runSeedBase(ctx, historyURL)
	case "spoof-test":
		err = runSpoofTest(ctx, historyURL)
	case "fork-a":
		err = runForkA(ctx, historyURL)
	case "fork-b":
		err = runForkB(ctx, historyURL, dsn)
	case "verify-merge":
		err = runVerifyMerge(ctx, historyURL, dsn)
	case "conflict-a":
		err = runConflictA(ctx, historyURL, dsn)
	case "conflict-b":
		err = runConflictB(ctx, historyURL, dsn)
	case "verify-conflicts":
		err = runVerifyConflicts(ctx, historyURL, dsn)
	case "verify-rollback":
		err = runVerifyRollback(ctx, dsn)
	case "soak-batch":
		if len(os.Args) != 4 {
			log.Fatalf("usage: eden-probe soak-batch <start> <end>")
		}
		lo, e1 := strconv.Atoi(os.Args[2])
		hi, e2 := strconv.Atoi(os.Args[3])
		if e1 != nil || e2 != nil || lo < 1 || hi < lo {
			log.Fatalf("invalid soak-batch range: %v %v", os.Args[2], os.Args[3])
		}
		err = runSoakBatch(ctx, historyURL, dsn, lo, hi)
	default:
		err = fmt.Errorf("unknown subcommand %q", os.Args[1])
	}
	elapsed := time.Since(start)
	if err != nil {
		log.Fatalf("FAIL [%s] (%s): %v", os.Args[1], fmtMS(elapsed), err)
	}
	log.Printf("PASS [%s] (total %s)", os.Args[1], fmtMS(elapsed))
}

func fmtMS(d time.Duration) string {
	return fmt.Sprintf("%.2fms", float64(d.Microseconds())/1000.0)
}

func runSeedBase(ctx context.Context, historyURL string) error {
	sha, err := putBlob(ctx, historyURL, baseCode)
	if err != nil {
		return err
	}
	port8000 := 8000
	apiSpec := shared.ServiceSpec{Name: "api", Start: "npm start", Port: &port8000}
	now := time.Now().UTC()

	if err := postJSON(ctx, historyURL+"/v1/commits", shared.CreateCommitRequest{
		Commit: shared.Commit{
			ID: "c-base", MachineID: "vm-base", Actor: "setup", Why: "base checkpoint",
			Tests: shared.TestPassed, CreatedAt: now,
			Changes: shared.ChangeSet{
				Files:    []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, After: &sha}},
				Services: []shared.ServiceChange{{Name: "api", Action: shared.ServiceAdded, After: &apiSpec}},
			},
		},
	}, http.StatusCreated, nil); err != nil {
		return err
	}

	return postJSON(ctx, historyURL+"/v1/checkpoints", shared.CreateCheckpointRequest{
		Checkpoint: shared.Checkpoint{
			ID: "cp-base", CommitID: "c-base", MachineID: "vm-base", PointID: "pt-base", Complete: true, CreatedAt: now,
		},
	}, http.StatusCreated, nil)
}

func runSpoofTest(ctx context.Context, historyURL string) error {
	// Called from pg-fork-a (172.28.0.12 = vm-fork-a), trying to spoof vm-base!
	var apiErr shared.APIError
	t0 := time.Now()
	status, body, err := rawPostJSON(ctx, historyURL+"/v1/commits", shared.CreateCommitRequest{
		Commit: shared.Commit{
			ID: "c-spoof", MachineID: "vm-base", Actor: "attacker", Why: "spoof attempt",
			Tests: shared.TestPassed, CreatedAt: time.Now().UTC(),
		},
	})
	if err != nil {
		return err
	}
	if status != http.StatusForbidden {
		return fmt.Errorf("expected 403 Forbidden for spoofed machineId, got %d: %s", status, string(body))
	}
	if err := json.Unmarshal(body, &apiErr); err != nil || apiErr.Code != shared.ErrCodeIdentityMismatch {
		return fmt.Errorf("expected IDENTITY_MISMATCH, got %q", string(body))
	}
	log.Printf("  [bench] whoIs spoofing rejection (TCP -> HTTP 403): %s", fmtMS(time.Since(t0)))
	return nil
}

func runForkA(ctx context.Context, historyURL string) error {
	baseSHA := history.ComputeSHA256(baseCode)
	aSHA, err := putBlob(ctx, historyURL, codeA)
	if err != nil {
		return err
	}
	migSHA, err := putBlob(ctx, historyURL, migSQL)
	if err != nil {
		return err
	}
	parent := "cp-base"
	if err := postJSON(ctx, historyURL+"/v1/lineage", shared.RecordLineageRequest{
		MachineID: "vm-fork-a", ParentCheckpointID: &parent,
	}, http.StatusCreated, nil); err != nil {
		return err
	}

	now := time.Now().UTC()
	if err := postJSON(ctx, historyURL+"/v1/commits", shared.CreateCommitRequest{
		Commit: shared.Commit{
			ID: "c-a", MachineID: "vm-fork-a", Actor: "agent-a", Why: "add retries and migration",
			Tests: shared.TestPassed, CreatedAt: now,
			Changes: shared.ChangeSet{
				Files: []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, Before: &baseSHA, After: &aSHA}},
				Database: shared.DatabaseChanges{
					Migrations: []shared.MigrationChange{{Path: "migrations/004_retry.sql", Hash: migSHA, OrderKey: "004_retry.sql"}},
				},
				Services: []shared.ServiceChange{{Name: "api", Action: shared.ServiceRestarted}},
			},
		},
	}, http.StatusCreated, nil); err != nil {
		return err
	}

	return postJSON(ctx, historyURL+"/v1/checkpoints", shared.CreateCheckpointRequest{
		Checkpoint: shared.Checkpoint{
			ID: "cp-a", CommitID: "c-a", MachineID: "vm-fork-a", PointID: "pt-a",
			ParentCheckpointID: &parent, Complete: true, CreatedAt: now,
		},
	}, http.StatusCreated, nil)
}

func runForkB(ctx context.Context, historyURL, dsn string) error {
	stateDir := "/tmp/eden-pg-fork-b"
	cap, err := pgcapture.Start(ctx, dsn, stateDir)
	if err != nil {
		return fmt.Errorf("pgcapture.Start: %w", err)
	}
	defer cap.Close()

	// Verify audit_logs (no PK) produced a diagnostic warning.
	if len(cap.Warnings()) == 0 {
		return fmt.Errorf("expected warning for no-PK audit_logs table, got none")
	}

	// Prove ResetForFork creates a distinct real slot in pg_replication_slots.
	origSlot := cap.SlotName()
	tReset := time.Now()
	forkLSN, err := cap.ResetForFork(ctx)
	if err != nil {
		return fmt.Errorf("ResetForFork: %w", err)
	}
	if cap.SlotName() == origSlot {
		return fmt.Errorf("ResetForFork did not create a new slot (still %s)", origSlot)
	}
	log.Printf("  [bench] pgcapture.ResetForFork (new slot %s): %s", cap.SlotName(), fmtMS(time.Since(tReset)))

	tBound := time.Now()
	boundary, err := cap.Boundary(ctx)
	if err != nil {
		return fmt.Errorf("Boundary: %w", err)
	}
	log.Printf("  [bench] pgcapture.Boundary (before-capture LSN %s): %s", boundary, fmtMS(time.Since(tBound)))
	_ = forkLSN

	// Execute real SQL writes inside Postgres 16.
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	stmts := []string{
		`INSERT INTO schema_migrations (version) VALUES ('004_retry')`, // must be skipped!
		`INSERT INTO audit_logs (msg) VALUES ('no primary key')`,       // must be skipped!
		`INSERT INTO jobs (id, kind, status) VALUES (10, 'welcome_email', 'queued')`,
		`UPDATE orders SET status = 'processing' WHERE id = 1`,
	}
	for _, s := range stmts {
		if _, err := conn.Exec(ctx, s); err != nil {
			return fmt.Errorf("exec %q: %w", s, err)
		}
	}

	tSince := time.Now()
	rows, nextLSN, err := cap.Since(ctx, boundary)
	if err != nil {
		return fmt.Errorf("Since: %w", err)
	}
	if len(rows) != 2 {
		return fmt.Errorf("expected 2 live captured rows (jobs #10 insert + orders #1 update), got %d: %+v", len(rows), rows)
	}
	if rows[0].Table != "jobs" || rows[0].Op != shared.RowOpInsert {
		return fmt.Errorf("unexpected row[0]: %+v", rows[0])
	}
	if rows[1].Table != "orders" || rows[1].Op != shared.RowOpUpdate || rows[1].Before["status"] != "pending" || rows[1].After["status"] != "processing" {
		return fmt.Errorf("unexpected row[1]: %+v", rows[1])
	}
	log.Printf("  [bench] pgcapture.Since (logical decoding 2 rows, skipped 2 ignored tables): %s", fmtMS(time.Since(tSince)))

	baseSHA := history.ComputeSHA256(baseCode)
	bSHA, err := putBlob(ctx, historyURL, codeB)
	if err != nil {
		return err
	}
	parent := "cp-base"
	if err := postJSON(ctx, historyURL+"/v1/lineage", shared.RecordLineageRequest{
		MachineID: "vm-fork-b", ParentCheckpointID: &parent,
	}, http.StatusCreated, nil); err != nil {
		return err
	}

	ver := "6.9.15"
	workerSpec := shared.ServiceSpec{Name: "worker", Start: "npm run worker"}
	now := time.Now().UTC()
	if err := postJSON(ctx, historyURL+"/v1/commits", shared.CreateCommitRequest{
		Commit: shared.Commit{
			ID: "c-b", MachineID: "vm-fork-b", Actor: "agent-b", Why: "add email worker and rows",
			Tests: shared.TestPassed, CreatedAt: now,
			Changes: shared.ChangeSet{
				Files:    []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, Before: &baseSHA, After: &bSHA}},
				Packages: []shared.PackageChange{{Manager: "npm", Name: "nodemailer", After: &ver}},
				Database: shared.DatabaseChanges{Rows: rows},
				Services: []shared.ServiceChange{{Name: "worker", Action: shared.ServiceAdded, After: &workerSpec}},
			},
		},
	}, http.StatusCreated, nil); err != nil {
		return err
	}
	if err := postJSON(ctx, historyURL+"/v1/checkpoints", shared.CreateCheckpointRequest{
		Checkpoint: shared.Checkpoint{
			ID: "cp-b", CommitID: "c-b", MachineID: "vm-fork-b", PointID: "pt-b",
			ParentCheckpointID: &parent, Complete: true, CreatedAt: now,
		},
	}, http.StatusCreated, nil); err != nil {
		return err
	}

	return cap.Advance(ctx, nextLSN)
}

func runVerifyMerge(ctx context.Context, historyURL, dsn string) error {
	// Runs AFTER historyd container restart!
	var diffResp shared.DiffResponse
	tDiff := time.Now()
	if err := postJSON(ctx, historyURL+"/v1/diff", shared.DiffRequest{A: "vm-fork-a", B: "vm-fork-b"}, http.StatusOK, &diffResp); err != nil {
		return err
	}
	log.Printf("  [bench] POST /v1/diff (with 3-way git merge-file): %s", fmtMS(time.Since(tDiff)))
	if diffResp.BaseCheckpointID != "cp-base" || len(diffResp.Conflicts) != 0 {
		return fmt.Errorf("unexpected diff: base=%q conflicts=%+v", diffResp.BaseCheckpointID, diffResp.Conflicts)
	}

	var plan shared.MergePlan
	tPlan := time.Now()
	if err := postJSON(ctx, historyURL+"/v1/merge/plan", shared.MergePlanRequest{
		ForkA: "vm-fork-a", ForkB: "vm-fork-b",
	}, http.StatusOK, &plan); err != nil {
		return err
	}
	log.Printf("  [bench] POST /v1/merge/plan (full 3-way plan + git merge-file): %s", fmtMS(time.Since(tPlan)))
	if len(plan.Conflicts) != 0 {
		return fmt.Errorf("expected 0 conflicts, got %+v", plan.Conflicts)
	}

	// Verify git merge-file merged checkout.js cleanly and download it from historyd.
	var mergedSHA string
	var rows []shared.RowChange
	for _, act := range plan.Actions {
		switch act.Kind {
		case "write_file":
			if act.Target == "src/checkout.js" {
				mergedSHA = act.Value.(map[string]any)["sha256"].(string)
			}
		case "apply_row":
			raw, _ := json.Marshal(act.Value)
			var rc shared.RowChange
			if err := json.Unmarshal(raw, &rc); err != nil {
				return err
			}
			rows = append(rows, rc)
		}
	}
	mergedBytes, err := getBlob(ctx, historyURL, mergedSHA)
	if err != nil {
		return fmt.Errorf("get merged checkout.js: %w", err)
	}
	wantMerged := []byte("const currency = 'USD';\nconst retries = 3;\nfunction pay(order) {\n  return chargeWithReceipt(order.total);\n}\n")
	if !bytes.Equal(mergedBytes, wantMerged) {
		return fmt.Errorf("merged checkout.js mismatch:\ngot:  %q\nwant: %q", mergedBytes, wantMerged)
	}
	log.Printf("  verified git merge-file auto-merged src/checkout.js cleanly after historyd restart")

	// Download migrations from historyd and run ApplyDBMergePostgres on pg-merged!
	tmpBlobs, err := history.NewBlobStore("/tmp/eden-merge-blobs", nil)
	if err != nil {
		return err
	}
	for _, m := range plan.MigrationsInOrder {
		b, err := getBlob(ctx, historyURL, m.Hash)
		if err != nil {
			return err
		}
		if _, err := tmpBlobs.PutVerified(ctx, m.Hash, b); err != nil {
			return err
		}
	}
	tApply := time.Now()
	if err := history.ApplyDBMergePostgres(ctx, dsn, tmpBlobs, plan.MigrationsInOrder, rows); err != nil {
		return fmt.Errorf("ApplyDBMergePostgres: %w", err)
	}
	log.Printf("  [bench] ApplyDBMergePostgres (1 migration + 2 rows in 1 Postgres tx): %s", fmtMS(time.Since(tApply)))

	// Query real Postgres 16 on pg-merged to verify migration + rows applied together!
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	var status string
	var retryCount int
	if err := conn.QueryRow(ctx, `SELECT status, retry_count FROM orders WHERE id = 1`).Scan(&status, &retryCount); err != nil {
		return fmt.Errorf("query orders #1: %w", err)
	}
	if status != "processing" || retryCount != 0 {
		return fmt.Errorf("orders #1 = (%q, %d), want (processing, 0)", status, retryCount)
	}

	var jobKind, jobStatus string
	if err := conn.QueryRow(ctx, `SELECT kind, status FROM jobs WHERE id = 10`).Scan(&jobKind, &jobStatus); err != nil {
		return fmt.Errorf("query jobs #10: %w", err)
	}
	if jobKind != "welcome_email" || jobStatus != "queued" {
		return fmt.Errorf("jobs #10 = (%q, %q), want (welcome_email, queued)", jobKind, jobStatus)
	}
	log.Printf("  verified pg-merged has orders.retry_count=0, orders #1='processing', and jobs #10='welcome_email'")
	return nil
}

func runConflictA(ctx context.Context, historyURL, dsn string) error {
	return runLiveConflictBranch(ctx, historyURL, dsn, "/tmp/eden-pg-cf-a", "vm-fork-a", "c-cf-a", "cp-cf-a", "pt-cf-a", "paid", 1500)
}

func runConflictB(ctx context.Context, historyURL, dsn string) error {
	return runLiveConflictBranch(ctx, historyURL, dsn, "/tmp/eden-pg-cf-b", "vm-fork-b", "c-cf-b", "cp-cf-b", "pt-cf-b", "cancelled", 9900)
}

func runLiveConflictBranch(ctx context.Context, historyURL, dsn, stateDir, machineID, commitID, cpID, pointID, order1Status string, order2Total int) error {
	cap, err := pgcapture.Start(ctx, dsn, stateDir)
	if err != nil {
		return err
	}
	defer cap.Close()

	boundary, err := cap.Boundary(ctx)
	if err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	if _, err := conn.Exec(ctx, `UPDATE orders SET status = $1 WHERE id = 1`, order1Status); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, `INSERT INTO orders (id, status, total) VALUES (2, 'pending', $1)`, order2Total); err != nil {
		return err
	}

	rows, nextLSN, err := cap.Since(ctx, boundary)
	if err != nil {
		return err
	}
	if len(rows) != 2 {
		return fmt.Errorf("expected 2 conflict rows, got %d", len(rows))
	}

	parent := "cp-base"
	now := time.Now().UTC()
	if err := postJSON(ctx, historyURL+"/v1/commits", shared.CreateCommitRequest{
		Commit: shared.Commit{
			ID: commitID, MachineID: machineID, Actor: machineID, Why: "conflicting db edits",
			Tests: shared.TestPassed, CreatedAt: now,
			Changes: shared.ChangeSet{Database: shared.DatabaseChanges{Rows: rows}},
		},
	}, http.StatusCreated, nil); err != nil {
		return err
	}
	if err := postJSON(ctx, historyURL+"/v1/checkpoints", shared.CreateCheckpointRequest{
		Checkpoint: shared.Checkpoint{
			ID: cpID, CommitID: commitID, MachineID: machineID, PointID: pointID,
			ParentCheckpointID: &parent, Complete: true, CreatedAt: now,
		},
	}, http.StatusCreated, nil); err != nil {
		return err
	}
	return cap.Advance(ctx, nextLSN)
}

func runVerifyConflicts(ctx context.Context, historyURL, dsn string) error {
	tConflictPlan := time.Now()
	var dry shared.MergePlan
	if err := postJSON(ctx, historyURL+"/v1/merge/plan", shared.MergePlanRequest{
		ForkA: "cp-cf-a", ForkB: "cp-cf-b",
	}, http.StatusOK, &dry); err != nil {
		return err
	}
	log.Printf("  [bench] POST /v1/merge/plan (detecting 2 live Postgres row conflicts): %s", fmtMS(time.Since(tConflictPlan)))
	// Note: cp-cf-a and cp-cf-b have prior checkpoints cp-a/cp-b on the same machines,
	// so verify the 2 live Postgres row conflicts are both detected!
	var rowUpdID, rowPKID string
	for _, c := range dry.Conflicts {
		switch c.Kind {
		case shared.ConflictRowUpdate:
			rowUpdID = c.ID
		case shared.ConflictRowPKCollision:
			rowPKID = c.ID
		}
	}
	if rowUpdID == "" || rowPKID == "" {
		return fmt.Errorf("expected row_update and row_pk_collision conflicts, got %+v", dry.Conflicts)
	}
	log.Printf("  detected live Postgres conflicts: %s and %s", rowUpdID, rowPKID)

	// Resolve row_update -> a ("paid"), row_pk_collision -> b (total=9900).
	var resolved shared.MergePlan
	if err := postJSON(ctx, historyURL+"/v1/merge/plan", shared.MergePlanRequest{
		ForkA: "cp-cf-a", ForkB: "cp-cf-b",
		Resolutions: []shared.ConflictResolution{
			{ConflictID: rowUpdID, Choice: "a"},
			{ConflictID: rowPKID, Choice: "b"},
		},
	}, http.StatusOK, &resolved); err != nil {
		return err
	}
	if len(resolved.Conflicts) != 0 {
		return fmt.Errorf("expected 0 remaining conflicts after resolution, got %+v", resolved.Conflicts)
	}

	var rows []shared.RowChange
	for _, act := range resolved.Actions {
		if act.Kind == "apply_row" {
			raw, _ := json.Marshal(act.Value)
			var rc shared.RowChange
			if err := json.Unmarshal(raw, &rc); err != nil {
				return err
			}
			// Only apply orders rows (jobs #10 already exists from clean merge step).
			if rc.Table == "orders" {
				rows = append(rows, rc)
			}
		}
	}
	if err := history.ApplyDBMergePostgres(ctx, dsn, nil, nil, rows); err != nil {
		return fmt.Errorf("apply resolved conflicts to Postgres: %w", err)
	}

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	var st1 string
	if err := conn.QueryRow(ctx, `SELECT status FROM orders WHERE id = 1`).Scan(&st1); err != nil || st1 != "paid" {
		return fmt.Errorf("orders #1 status=%q (err=%v), want paid", st1, err)
	}
	var tot2 int
	if err := conn.QueryRow(ctx, `SELECT total FROM orders WHERE id = 2`).Scan(&tot2); err != nil || tot2 != 9900 {
		return fmt.Errorf("orders #2 total=%d (err=%v), want 9900", tot2, err)
	}
	log.Printf("  applied resolved conflicts to real Postgres: orders #1='paid', orders #2 total=9900")
	return nil
}

func runVerifyRollback(ctx context.Context, dsn string) error {
	tmpBlobs, err := history.NewBlobStore("/tmp/eden-rb-blobs", nil)
	if err != nil {
		return err
	}
	migMeta, err := tmpBlobs.Put(ctx, []byte(`CREATE TABLE rollback_check (id INTEGER PRIMARY KEY, note TEXT NOT NULL);`))
	if err != nil {
		return err
	}
	migs := []shared.MigrationChange{{Path: "migrations/009_rb.sql", Hash: migMeta.SHA256, OrderKey: "009_rb.sql"}}
	rows := []shared.RowChange{
		{Table: "rollback_check", PK: map[string]any{"id": 1}, Op: shared.RowOpInsert, After: map[string]any{"id": 1, "note": "ok"}},
		{Table: "rollback_check", PK: map[string]any{"id": 2}, Op: shared.RowOpInsert, After: map[string]any{"id": 2}}, // missing NOT NULL note
	}

	tRB := time.Now()
	err = history.ApplyDBMergePostgres(ctx, dsn, tmpBlobs, migs, rows)
	if err == nil {
		return fmt.Errorf("expected Postgres NOT NULL violation error, got nil")
	}
	log.Printf("  [bench] ApplyDBMergePostgres atomic DDL+DML rollback (SQLSTATE 23502): %s", fmtMS(time.Since(tRB)))

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	var regclass *string
	if err := conn.QueryRow(ctx, `SELECT to_regclass('public.rollback_check')::text`).Scan(&regclass); err != nil {
		return err
	}
	if regclass != nil {
		return fmt.Errorf("expected rollback_check table to be rolled back, but found %q", *regclass)
	}
	log.Printf("  verified Postgres rolled back BOTH DDL migration and earlier row atomically")
	return nil
}

// runSoakBatch runs repeated end-to-end merge, conflict, and atomic rollback
// trials against real historyd + real Postgres 16 (used across a hard SIGKILL
// of historyd in tests/docker/run.sh to prove crash durability).
func runSoakBatch(ctx context.Context, historyURL, dsn string, startIdx, endIdx int) error {
	var planLatencies []time.Duration
	cleanCount, conflictCount, rollbackCount := 0, 0, 0

	for i := startIdx; i <= endIdx; i++ {
		// Alternate between clean 3-way merge planning, conflict detection + resolution,
		// and real Postgres transactional apply / rollback verification.
		switch i % 3 {
		case 1:
			t0 := time.Now()
			var plan shared.MergePlan
			if err := postJSON(ctx, historyURL+"/v1/merge/plan", shared.MergePlanRequest{
				ForkA: "cp-a", ForkB: "cp-b",
			}, http.StatusOK, &plan); err != nil {
				return fmt.Errorf("trial %d clean merge plan: %w", i, err)
			}
			planLatencies = append(planLatencies, time.Since(t0))
			if len(plan.Conflicts) != 0 {
				return fmt.Errorf("trial %d: expected 0 conflicts, got %+v", i, plan.Conflicts)
			}
			// Verify merged file blob is readable and intact after any crash/restart.
			var mergedSHA string
			for _, a := range plan.Actions {
				if a.Kind == "write_file" && a.Target == "src/checkout.js" {
					if m, ok := a.Value.(map[string]any); ok {
						mergedSHA, _ = m["sha256"].(string)
					}
				}
			}
			raw, err := getBlob(ctx, historyURL, mergedSHA)
			if err != nil || !strings.Contains(string(raw), "retries = 3") || !strings.Contains(string(raw), "chargeWithReceipt") {
				return fmt.Errorf("trial %d: merged blob mismatch (err=%v): %q", i, err, string(raw))
			}
			cleanCount++

		case 2:
			t0 := time.Now()
			var dry shared.MergePlan
			if err := postJSON(ctx, historyURL+"/v1/merge/plan", shared.MergePlanRequest{
				ForkA: "cp-cf-a", ForkB: "cp-cf-b",
			}, http.StatusOK, &dry); err != nil {
				return fmt.Errorf("trial %d conflict plan: %w", i, err)
			}
			planLatencies = append(planLatencies, time.Since(t0))
			var resolutions []shared.ConflictResolution
			for _, c := range dry.Conflicts {
				resolutions = append(resolutions, shared.ConflictResolution{ConflictID: c.ID, Choice: "a"})
			}
			if len(resolutions) < 2 {
				return fmt.Errorf("trial %d: expected >=2 live Postgres conflicts, got %d", i, len(resolutions))
			}
			var resolved shared.MergePlan
			if err := postJSON(ctx, historyURL+"/v1/merge/plan", shared.MergePlanRequest{
				ForkA: "cp-cf-a", ForkB: "cp-cf-b", Resolutions: resolutions,
			}, http.StatusOK, &resolved); err != nil {
				return fmt.Errorf("trial %d resolve plan: %w", i, err)
			}
			if len(resolved.Conflicts) != 0 {
				return fmt.Errorf("trial %d: unresolved conflicts remain: %+v", i, resolved.Conflicts)
			}
			conflictCount++

		case 0:
			// Verify real Postgres atomic DDL+DML rollback on injected constraint violation.
			tmpBlobs, err := history.NewBlobStore(fmt.Sprintf("/tmp/eden-soak-rb-%d", i), nil)
			if err != nil {
				return err
			}
			tbl := fmt.Sprintf("soak_rb_%d", i)
			migMeta, err := tmpBlobs.Put(ctx, []byte(fmt.Sprintf(`CREATE TABLE %s (id INTEGER PRIMARY KEY, note TEXT NOT NULL);`, tbl)))
			if err != nil {
				return err
			}
			err = history.ApplyDBMergePostgres(ctx, dsn, tmpBlobs,
				[]shared.MigrationChange{{Path: fmt.Sprintf("migrations/9%02d_rb.sql", i), Hash: migMeta.SHA256, OrderKey: fmt.Sprintf("9%02d", i)}},
				[]shared.RowChange{
					{Table: tbl, PK: map[string]any{"id": 1}, Op: shared.RowOpInsert, After: map[string]any{"id": 1, "note": "ok"}},
					{Table: tbl, PK: map[string]any{"id": 2}, Op: shared.RowOpInsert, After: map[string]any{"id": 2, "note": nil}},
				},
			)
			if err == nil {
				return fmt.Errorf("trial %d: expected Postgres NOT NULL error, got nil", i)
			}
			conn, err := pgx.Connect(ctx, dsn)
			if err != nil {
				return err
			}
			var reg *string
			if err := conn.QueryRow(ctx, `SELECT to_regclass($1)::text`, "public."+tbl).Scan(&reg); err != nil {
				conn.Close(ctx)
				return err
			}
			conn.Close(ctx)
			if reg != nil {
				return fmt.Errorf("trial %d: table %s leaked after rollback", i, tbl)
			}
			rollbackCount++
		}
	}

	sort.Slice(planLatencies, func(i, j int) bool { return planLatencies[i] < planLatencies[j] })
	p50 := time.Duration(0)
	maxD := time.Duration(0)
	if len(planLatencies) > 0 {
		p50 = planLatencies[len(planLatencies)/2]
		maxD = planLatencies[len(planLatencies)-1]
	}
	log.Printf("  [soak %d..%d] %d/%d passed (%d clean, %d conflict+resolve, %d atomic Postgres rollbacks) | plan p50=%s max=%s",
		startIdx, endIdx, (endIdx - startIdx + 1), (endIdx - startIdx + 1),
		cleanCount, conflictCount, rollbackCount, fmtMS(p50), fmtMS(maxD))
	return nil
}

func putBlob(ctx context.Context, historyURL string, data []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, historyURL+"/v1/blobs", bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("POST /v1/blobs: %d %s", resp.StatusCode, string(body))
	}
	var out shared.PutBlobResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	return out.SHA256, nil
}

func getBlob(ctx context.Context, historyURL, sha string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, historyURL+"/v1/blobs/"+sha, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET /v1/blobs/%s: %d %s", sha, resp.StatusCode, string(body))
	}
	return body, nil
}

func rawPostJSON(ctx context.Context, url string, payload any) (int, []byte, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, body, err
}

func postJSON(ctx context.Context, url string, payload any, wantStatus int, out any) error {
	status, body, err := rawPostJSON(ctx, url, payload)
	if err != nil {
		return err
	}
	if status != wantStatus {
		return fmt.Errorf("POST %s: got status %d (want %d): %s", url, status, wantStatus, string(body))
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("decode %s: %w", url, err)
		}
	}
	return nil
}
