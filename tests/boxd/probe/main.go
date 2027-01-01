package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/cridiv/Eden/history"
	"github.com/cridiv/Eden/history/pgcapture"
	"github.com/cridiv/Eden/shared"
)

const (
	defaultPGDSN = "postgres://postgres:postgres@127.0.0.1:5432/eden?sslmode=disable"
	appDir       = "/app"
	pgStateDir   = "/var/lib/eden-test/pg"
)

var (
	mig004SQL = []byte("-- Fork A change: add the retry counter used by the updated checkout code.\nALTER TABLE orders ADD COLUMN IF NOT EXISTS retry_count INTEGER NOT NULL DEFAULT 0;\n")

	checkoutForkA = []byte(`'use strict';

// Fork A change: carry the order's retry_count into checkout so callers can
// retry failed charges.
function checkout(order) {
  const total = Number(order.total);
  if (!Number.isFinite(total) || total < 0) {
    throw new Error('order.total must be a non-negative number');
  }
  const retries = Number(order.retry_count ?? 0);
  if (!Number.isInteger(retries) || retries < 0) {
    throw new Error('order.retry_count must be a non-negative integer');
  }
  return { total, currency: order.currency || 'USD', retries };
}

module.exports = { checkout };
`)

	checkoutForkB = []byte(`'use strict';

// checkout computes the total for an order. It is dependency-free so it can be
// unit tested without a database.
function checkout(order) {
  const total = Number(order.total);
  if (!Number.isFinite(total) || total < 0) {
    throw new Error('order.total must be a non-negative number');
  }
  return { total, currency: order.currency || 'USD' };
}

// Fork B change: format order totals for email worker receipts.
function formatTotal(total, currency = 'USD') {
  return currency + ' ' + Number(total).toFixed(2);
}

module.exports = { checkout, formatTotal };
`)
)

func main() {
	log.SetFlags(0)
	historyURL := flag.String("history", "http://10.34.151.165:8080", "historyd base URL")
	pgDSN := flag.String("pg", defaultPGDSN, "Postgres DSN")
	flag.Parse()

	if flag.NArg() < 1 {
		log.Fatalf("usage: eden-vm-probe [-history URL] [-pg DSN] <seed-base|fork-a|fork-b|apply-merge|conflict-a|conflict-b|verify-conflicts>")
	}
	cmd := flag.Arg(0)
	baseURL := strings.TrimRight(*historyURL, "/")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	start := time.Now()
	var err error
	switch cmd {
	case "seed-base":
		err = runSeedBase(ctx, baseURL, *pgDSN)
	case "fork-a":
		err = runForkA(ctx, baseURL, *pgDSN)
	case "fork-b":
		err = runForkB(ctx, baseURL, *pgDSN)
	case "apply-merge":
		err = runApplyMerge(ctx, baseURL, *pgDSN)
	case "conflict-a":
		err = runConflictA(ctx, baseURL, *pgDSN)
	case "conflict-b":
		err = runConflictB(ctx, baseURL, *pgDSN)
	case "verify-conflicts":
		err = runVerifyConflicts(ctx, baseURL, *pgDSN)
	default:
		err = fmt.Errorf("unknown subcommand %q", cmd)
	}
	elapsed := time.Since(start)
	if err != nil {
		log.Fatalf("FAIL [%s] (%s): %v", cmd, fmtMS(elapsed), err)
	}
	log.Printf("PASS [%s] (total %s)", cmd, fmtMS(elapsed))
}

func fmtMS(d time.Duration) string {
	return fmt.Sprintf("%.2fms", float64(d.Microseconds())/1000.0)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func runSeedBase(ctx context.Context, historyURL, pgDSN string) error {
	initSQL, err := os.ReadFile(filepath.Join(appDir, "migrations/001_init.sql"))
	if err != nil {
		return fmt.Errorf("read 001_init.sql: %w", err)
	}
	checkoutBytes, err := os.ReadFile(filepath.Join(appDir, "src/checkout.js"))
	if err != nil {
		return fmt.Errorf("read checkout.js: %w", err)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(appDir, "eden.yaml"))
	if err != nil {
		return fmt.Errorf("read eden.yaml: %w", err)
	}

	conn, err := pgx.Connect(ctx, pgDSN)
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	defer conn.Close(ctx)

	var walLevel string
	if err := conn.QueryRow(ctx, "SHOW wal_level").Scan(&walLevel); err != nil {
		return fmt.Errorf("show wal_level: %w", err)
	}
	if walLevel != "logical" {
		return fmt.Errorf("expected wal_level=logical, got %q", walLevel)
	}

	if _, err := conn.Exec(ctx, string(initSQL)); err != nil {
		return fmt.Errorf("exec 001_init.sql: %w", err)
	}
	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY);
		TRUNCATE TABLE orders, schema_migrations;
		INSERT INTO schema_migrations (version) VALUES ('001_init');
		INSERT INTO orders (id, customer, total_cents, status) VALUES (1, 'alice', 4200, 'pending');
		SELECT setval(pg_get_serial_sequence('orders', 'id'), 1);
	`); err != nil {
		return fmt.Errorf("seed orders: %w", err)
	}

	checkoutSHA, err := putBlob(ctx, historyURL, checkoutBytes)
	if err != nil {
		return err
	}
	initSHA, err := putBlob(ctx, historyURL, initSQL)
	if err != nil {
		return err
	}
	if _, err := putBlob(ctx, historyURL, manifestBytes); err != nil {
		return err
	}

	port8000 := 8000
	apiSpec := shared.ServiceSpec{Name: "api", Start: "npm start", Port: &port8000}
	now := time.Now().UTC()

	if err := postJSON(ctx, historyURL+"/v1/commits", shared.CreateCommitRequest{
		Commit: shared.Commit{
			ID: "c-base", MachineID: "hard-ridge", Actor: "setup", Why: "base demo app + postgres",
			Tests: shared.TestPassed, CreatedAt: now,
			Changes: shared.ChangeSet{
				Files: []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, After: &checkoutSHA}},
				Database: shared.DatabaseChanges{
					Migrations: []shared.MigrationChange{{Path: "migrations/001_init.sql", Hash: initSHA, OrderKey: "001"}},
				},
				Services: []shared.ServiceChange{{Name: "api", Action: shared.ServiceAdded, After: &apiSpec}},
			},
		},
	}, http.StatusCreated, nil); err != nil {
		return err
	}

	if err := postJSON(ctx, historyURL+"/v1/checkpoints", shared.CreateCheckpointRequest{
		Checkpoint: shared.Checkpoint{
			ID: "cp-base", CommitID: "c-base", MachineID: "hard-ridge", PointID: "boxd-hard-ridge",
			Complete: true, CreatedAt: now,
		},
	}, http.StatusCreated, nil); err != nil {
		return err
	}
	log.Printf("  seeded base (wal_level=%s, checkout=%s, orders#1=alice/pending)", walLevel, checkoutSHA[:12])
	return nil
}

func runForkA(ctx context.Context, historyURL, pgDSN string) error {
	baseCP := "cp-base"
	if err := postJSON(ctx, historyURL+"/v1/lineage", shared.RecordLineageRequest{
		MachineID: "eden-fork-a", ParentCheckpointID: &baseCP,
	}, http.StatusCreated, nil); err != nil {
		return err
	}

	// Spoofing check over real inter-VM TCP: eden-fork-a pretending to be hard-ridge!
	tSpoof := time.Now()
	status, body, err := rawPostJSON(ctx, historyURL+"/v1/commits", shared.CreateCommitRequest{
		Commit: shared.Commit{
			ID: "c-spoof", MachineID: "hard-ridge", Actor: "attacker", Why: "spoof test",
			Tests: shared.TestPassed, CreatedAt: time.Now().UTC(),
		},
	})
	if err != nil {
		return err
	}
	if status != http.StatusForbidden {
		return fmt.Errorf("spoof expected HTTP 403, got %d: %s", status, string(body))
	}
	var apiErr shared.APIError
	if err := json.Unmarshal(body, &apiErr); err != nil || apiErr.Code != shared.ErrCodeIdentityMismatch {
		return fmt.Errorf("spoof expected %s, got %s", shared.ErrCodeIdentityMismatch, string(body))
	}
	log.Printf("  [bench] real inter-VM whoIs spoofing block (403 IDENTITY_MISMATCH): %s", fmtMS(time.Since(tSpoof)))

	// Compute base checkout SHA before editing /app/src/checkout.js.
	origCheckout, err := os.ReadFile(filepath.Join(appDir, "src/checkout.js"))
	if err != nil {
		return fmt.Errorf("read base checkout.js: %w", err)
	}
	baseSHA := sha256Hex(origCheckout)

	// Apply migration 004_retry.sql on Fork A's own local Postgres.
	migPath := filepath.Join(appDir, "migrations/004_retry.sql")
	if err := os.WriteFile(migPath, mig004SQL, 0o644); err != nil {
		return fmt.Errorf("write 004_retry.sql: %w", err)
	}
	conn, err := pgx.Connect(ctx, pgDSN)
	if err != nil {
		return fmt.Errorf("connect fork-a postgres: %w", err)
	}
	if _, err := conn.Exec(ctx, string(mig004SQL)); err != nil {
		_ = conn.Close(ctx)
		return fmt.Errorf("run 004_retry.sql on fork-a: %w", err)
	}
	_ = conn.Close(ctx)

	if err := os.WriteFile(filepath.Join(appDir, "src/checkout.js"), checkoutForkA, 0o644); err != nil {
		return fmt.Errorf("write fork-a checkout.js: %w", err)
	}

	forkASHA, err := putBlob(ctx, historyURL, checkoutForkA)
	if err != nil {
		return err
	}
	migSHA, err := putBlob(ctx, historyURL, mig004SQL)
	if err != nil {
		return err
	}

	parent := "c-base"
	now := time.Now().UTC()
	if err := postJSON(ctx, historyURL+"/v1/commits", shared.CreateCommitRequest{
		Commit: shared.Commit{
			ID: "c-fork-a", MachineID: "eden-fork-a", Parent: &parent, Actor: "agent-a",
			Why: "add retry_count migration and checkout support", Ran: "psql -f migrations/004_retry.sql",
			Tests: shared.TestPassed, CreatedAt: now,
			Changes: shared.ChangeSet{
				Files: []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, Before: &baseSHA, After: &forkASHA}},
				Database: shared.DatabaseChanges{
					Migrations: []shared.MigrationChange{{Path: "migrations/004_retry.sql", Hash: migSHA, OrderKey: "004"}},
				},
			},
		},
	}, http.StatusCreated, nil); err != nil {
		return err
	}

	return postJSON(ctx, historyURL+"/v1/checkpoints", shared.CreateCheckpointRequest{
		Checkpoint: shared.Checkpoint{
			ID: "cp-fork-a", CommitID: "c-fork-a", MachineID: "eden-fork-a", PointID: "boxd-fork-a",
			ParentCheckpointID: &baseCP, Complete: true, CreatedAt: now,
		},
	}, http.StatusCreated, nil)
}

func runForkB(ctx context.Context, historyURL, pgDSN string) error {
	baseCP := "cp-base"
	if err := postJSON(ctx, historyURL+"/v1/lineage", shared.RecordLineageRequest{
		MachineID: "eden-fork-b", ParentCheckpointID: &baseCP,
	}, http.StatusCreated, nil); err != nil {
		return err
	}

	// Verify Option A untouched-fork lineage fix live before Fork B commits anything!
	var diffResp shared.DiffResponse
	tDiff := time.Now()
	if err := postJSON(ctx, historyURL+"/v1/diff", shared.DiffRequest{
		A: "eden-fork-a", B: "eden-fork-b",
	}, http.StatusOK, &diffResp); err != nil {
		return fmt.Errorf("untouched fork diff failed: %w", err)
	}
	if diffResp.BaseCheckpointID != "cp-base" || len(diffResp.OnlyA.Database.Migrations) != 1 || len(diffResp.OnlyA.Files) != 1 {
		return fmt.Errorf("unexpected untouched fork diff: %+v", diffResp)
	}
	log.Printf("  [bench] untouched-fork diff (eden-fork-a vs empty eden-fork-b -> base=cp-base): %s", fmtMS(time.Since(tDiff)))

	// Start pgcapture and isolate Fork B on its own replication slot.
	cap, err := pgcapture.Start(ctx, pgDSN, pgStateDir)
	if err != nil {
		return fmt.Errorf("pgcapture.Start: %w", err)
	}
	defer cap.Close()

	tReset := time.Now()
	if _, err := cap.ResetForFork(ctx); err != nil {
		return fmt.Errorf("pgcapture.ResetForFork: %w", err)
	}
	log.Printf("  [bench] pgcapture.ResetForFork (slot %s): %s", cap.SlotName(), fmtMS(time.Since(tReset)))

	tBound := time.Now()
	baseLSN, err := cap.Boundary(ctx)
	if err != nil {
		return fmt.Errorf("pgcapture.Boundary: %w", err)
	}
	log.Printf("  [bench] pgcapture.Boundary (LSN %s): %s", baseLSN, fmtMS(time.Since(tBound)))

	conn, err := pgx.Connect(ctx, pgDSN)
	if err != nil {
		return fmt.Errorf("connect fork-b postgres: %w", err)
	}
	defer conn.Close(ctx)

	if _, err := conn.Exec(ctx, `
		UPDATE orders SET status = 'processing' WHERE id = 1;
		INSERT INTO orders (id, customer, total_cents, status) VALUES (10, 'bob', 2500, 'pending');
		INSERT INTO schema_migrations (version) VALUES ('002_ignored');
	`); err != nil {
		return fmt.Errorf("fork-b sql writes: %w", err)
	}

	tSince := time.Now()
	rows, nextLSN, err := cap.Since(ctx, baseLSN)
	if err != nil {
		return fmt.Errorf("pgcapture.Since: %w", err)
	}
	log.Printf("  [bench] pgcapture.Since (captured %d rows, skipped schema_migrations): %s", len(rows), fmtMS(time.Since(tSince)))

	if len(rows) != 2 {
		return fmt.Errorf("expected exactly 2 captured rows (skipping schema_migrations), got %d: %+v", len(rows), rows)
	}
	for _, r := range rows {
		if r.Table == "schema_migrations" {
			return fmt.Errorf("internal table schema_migrations should have been skipped: %+v", r)
		}
	}
	if err := cap.Advance(ctx, nextLSN); err != nil {
		return fmt.Errorf("pgcapture.Advance: %w", err)
	}

	origCheckout, err := os.ReadFile(filepath.Join(appDir, "src/checkout.js"))
	if err != nil {
		return fmt.Errorf("read base checkout.js: %w", err)
	}
	baseSHA := sha256Hex(origCheckout)

	if err := os.WriteFile(filepath.Join(appDir, "src/checkout.js"), checkoutForkB, 0o644); err != nil {
		return fmt.Errorf("write fork-b checkout.js: %w", err)
	}
	forkBSHA, err := putBlob(ctx, historyURL, checkoutForkB)
	if err != nil {
		return err
	}

	pkgVer := "6.9.15"
	workerSpec := shared.ServiceSpec{Name: "worker", Start: "npm run worker"}
	parent := "c-base"
	now := time.Now().UTC()

	if err := postJSON(ctx, historyURL+"/v1/commits", shared.CreateCommitRequest{
		Commit: shared.Commit{
			ID: "c-fork-b", MachineID: "eden-fork-b", Parent: &parent, Actor: "agent-b",
			Why: "add email worker, formatTotal helper, and process order #1 + #10",
			Tests: shared.TestPassed, CreatedAt: now,
			Changes: shared.ChangeSet{
				Files:    []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, Before: &baseSHA, After: &forkBSHA}},
				Packages: []shared.PackageChange{{Manager: "npm", Name: "nodemailer", After: &pkgVer}},
				Database: shared.DatabaseChanges{Rows: rows},
				Services: []shared.ServiceChange{{Name: "worker", Action: shared.ServiceAdded, After: &workerSpec}},
			},
		},
	}, http.StatusCreated, nil); err != nil {
		return err
	}

	return postJSON(ctx, historyURL+"/v1/checkpoints", shared.CreateCheckpointRequest{
		Checkpoint: shared.Checkpoint{
			ID: "cp-fork-b", CommitID: "c-fork-b", MachineID: "eden-fork-b", PointID: "boxd-fork-b",
			ParentCheckpointID: &baseCP, Complete: true, CreatedAt: now,
		},
	}, http.StatusCreated, nil)
}

func runApplyMerge(ctx context.Context, historyURL, pgDSN string) error {
	var plan shared.MergePlan
	tPlan := time.Now()
	if err := postJSON(ctx, historyURL+"/v1/merge/plan", shared.MergePlanRequest{
		ForkA: "eden-fork-a", ForkB: "eden-fork-b",
	}, http.StatusOK, &plan); err != nil {
		return fmt.Errorf("merge plan: %w", err)
	}
	log.Printf("  [bench] POST /v1/merge/plan (inter-VM + git merge-file): %s", fmtMS(time.Since(tPlan)))

	if plan.BaseCheckpointID != "cp-base" {
		return fmt.Errorf("expected base cp-base, got %q", plan.BaseCheckpointID)
	}
	if len(plan.Conflicts) != 0 {
		return fmt.Errorf("expected 0 conflicts, got %+v", plan.Conflicts)
	}

	// Build local temp BlobStore to hold downloaded migration scripts for ApplyDBMergePostgres.
	tmpDir, err := os.MkdirTemp("", "eden-merge-blobs-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	localDB, err := history.OpenDB(filepath.Join(tmpDir, "local.db"))
	if err != nil {
		return err
	}
	defer localDB.Close()
	localBlobs, err := history.NewBlobStore(filepath.Join(tmpDir, "blobs"), localDB)
	if err != nil {
		return err
	}

	var (
		migrations []shared.MigrationChange
		rowChanges []shared.RowChange
		mergedCode []byte
	)
	for _, a := range plan.Actions {
		switch a.Kind {
		case "write_file":
			raw, _ := json.Marshal(a.Value)
			var val struct {
				SHA256 string `json:"sha256"`
			}
			if err := json.Unmarshal(raw, &val); err != nil {
				return err
			}
			data, err := getBlob(ctx, historyURL, val.SHA256)
			if err != nil {
				return err
			}
			dest := filepath.Join(appDir, a.Target)
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(dest, data, 0o644); err != nil {
				return err
			}
			if a.Target == "src/checkout.js" {
				mergedCode = data
			}
		case "run_migration":
			raw, _ := json.Marshal(a.Value)
			var mc shared.MigrationChange
			if err := json.Unmarshal(raw, &mc); err != nil {
				return err
			}
			data, err := getBlob(ctx, historyURL, mc.Hash)
			if err != nil {
				return err
			}
			if _, err := localBlobs.PutVerified(ctx, mc.Hash, data); err != nil {
				return err
			}
			dest := filepath.Join(appDir, a.Target)
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(dest, data, 0o644); err != nil {
				return err
			}
			migrations = append(migrations, mc)
		case "apply_row":
			raw, _ := json.Marshal(a.Value)
			var rc shared.RowChange
			if err := json.Unmarshal(raw, &rc); err != nil {
				return err
			}
			rowChanges = append(rowChanges, rc)
		}
	}

	mergedStr := string(mergedCode)
	if !strings.Contains(mergedStr, "retry_count") || !strings.Contains(mergedStr, "formatTotal") {
		return fmt.Errorf("auto-merged src/checkout.js missing Fork A or Fork B changes:\n%s", mergedStr)
	}
	log.Printf("  verified auto-merged src/checkout.js contains BOTH retry_count (Fork A) and formatTotal (Fork B)")

	tApply := time.Now()
	if err := history.ApplyDBMergePostgres(ctx, pgDSN, localBlobs, migrations, rowChanges); err != nil {
		return fmt.Errorf("ApplyDBMergePostgres: %w", err)
	}
	log.Printf("  [bench] ApplyDBMergePostgres (%d migration, %d rows in 1 tx): %s", len(migrations), len(rowChanges), fmtMS(time.Since(tApply)))

	conn, err := pgx.Connect(ctx, pgDSN)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	var status1 string
	var retries1 int
	if err := conn.QueryRow(ctx, "SELECT status, retry_count FROM orders WHERE id = 1").Scan(&status1, &retries1); err != nil {
		return fmt.Errorf("verify order #1: %w", err)
	}
	var cust10, status10 string
	var total10, retries10 int
	if err := conn.QueryRow(ctx, "SELECT customer, total_cents, status, retry_count FROM orders WHERE id = 10").Scan(&cust10, &total10, &status10, &retries10); err != nil {
		return fmt.Errorf("verify order #10: %w", err)
	}
	if status1 != "processing" || retries1 != 0 || cust10 != "bob" || total10 != 2500 || retries10 != 0 {
		return fmt.Errorf("unexpected merged DB state: #1=(%s,%d) #10=(%s,%d,%s,%d)", status1, retries1, cust10, total10, status10, retries10)
	}
	log.Printf("  verified merged Postgres: orders#1=(status=%s, retry_count=%d), orders#10=(customer=%s, total=%d, retry_count=%d)",
		status1, retries1, cust10, total10, retries10)
	return nil
}

func runConflictA(ctx context.Context, historyURL, pgDSN string) error {
	return captureAndCommitConflict(ctx, historyURL, pgDSN, "eden-fork-a", "c-conf-a", "cp-conf-a", "boxd-conf-a",
		"UPDATE orders SET status = 'paid' WHERE id = 1; INSERT INTO orders (id, customer, total_cents, status) VALUES (2, 'carol-a', 5000, 'pending');")
}

func runConflictB(ctx context.Context, historyURL, pgDSN string) error {
	return captureAndCommitConflict(ctx, historyURL, pgDSN, "eden-fork-b", "c-conf-b", "cp-conf-b", "boxd-conf-b",
		"UPDATE orders SET status = 'cancelled' WHERE id = 1; INSERT INTO orders (id, customer, total_cents, status) VALUES (2, 'carol-b', 9900, 'pending');")
}

func captureAndCommitConflict(ctx context.Context, historyURL, pgDSN, machineID, commitID, cpID, pointID, sqlStmts string) error {
	cap, err := pgcapture.Start(ctx, pgDSN, pgStateDir)
	if err != nil {
		return err
	}
	defer cap.Close()
	if _, err := cap.ResetForFork(ctx); err != nil {
		return err
	}
	baseLSN, err := cap.Boundary(ctx)
	if err != nil {
		return err
	}

	conn, err := pgx.Connect(ctx, pgDSN)
	if err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, sqlStmts); err != nil {
		_ = conn.Close(ctx)
		return err
	}
	_ = conn.Close(ctx)

	rows, nextLSN, err := cap.Since(ctx, baseLSN)
	if err != nil {
		return err
	}
	if len(rows) != 2 {
		return fmt.Errorf("%s expected 2 conflict rows, got %d: %+v", machineID, len(rows), rows)
	}
	_ = cap.Advance(ctx, nextLSN)

	parent := "c-base"
	baseCP := "cp-base"
	now := time.Now().UTC()
	if err := postJSON(ctx, historyURL+"/v1/commits", shared.CreateCommitRequest{
		Commit: shared.Commit{
			ID: commitID, MachineID: machineID, Parent: &parent, Actor: machineID,
			Why: "conflicting order edits", Tests: shared.TestPassed, CreatedAt: now,
			Changes: shared.ChangeSet{Database: shared.DatabaseChanges{Rows: rows}},
		},
	}, http.StatusCreated, nil); err != nil {
		return err
	}
	return postJSON(ctx, historyURL+"/v1/checkpoints", shared.CreateCheckpointRequest{
		Checkpoint: shared.Checkpoint{
			ID: cpID, CommitID: commitID, MachineID: machineID, PointID: pointID,
			ParentCheckpointID: &baseCP, Complete: true, CreatedAt: now,
		},
	}, http.StatusCreated, nil)
}

func runVerifyConflicts(ctx context.Context, historyURL, pgDSN string) error {
	var plan shared.MergePlan
	tConf := time.Now()
	if err := postJSON(ctx, historyURL+"/v1/merge/plan", shared.MergePlanRequest{
		ForkA: "cp-conf-a", ForkB: "cp-conf-b",
	}, http.StatusOK, &plan); err != nil {
		return err
	}
	log.Printf("  [bench] POST /v1/merge/plan (detect 2 live conflicts across VMs): %s", fmtMS(time.Since(tConf)))

	var updID, pkID string
	for _, c := range plan.Conflicts {
		switch c.Kind {
		case shared.ConflictRowUpdate:
			updID = c.ID
		case shared.ConflictRowPKCollision:
			pkID = c.ID
		}
	}
	if updID == "" || pkID == "" {
		return fmt.Errorf("expected row_update and row_pk_collision conflicts, got %+v", plan.Conflicts)
	}
	log.Printf("  detected live conflicts: %s and %s", updID, pkID)

	var resolved shared.MergePlan
	if err := postJSON(ctx, historyURL+"/v1/merge/plan", shared.MergePlanRequest{
		ForkA: "cp-conf-a", ForkB: "cp-conf-b",
		Resolutions: []shared.ConflictResolution{
			{ConflictID: updID, Choice: "a"},
			{ConflictID: pkID, Choice: "b"},
		},
	}, http.StatusOK, &resolved); err != nil {
		return err
	}
	if len(resolved.Conflicts) != 0 {
		return fmt.Errorf("expected 0 remaining conflicts after resolution, got %+v", resolved.Conflicts)
	}

	var rows []shared.RowChange
	for _, a := range resolved.Actions {
		if a.Kind != "apply_row" {
			continue
		}
		raw, _ := json.Marshal(a.Value)
		var rc shared.RowChange
		if err := json.Unmarshal(raw, &rc); err != nil {
			return err
		}
		rows = append(rows, rc)
	}

	if err := history.ApplyDBMergePostgres(ctx, pgDSN, nil, nil, rows); err != nil {
		return fmt.Errorf("apply resolved conflict rows: %w", err)
	}

	conn, err := pgx.Connect(ctx, pgDSN)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	var status1 string
	var total2 int
	if err := conn.QueryRow(ctx, "SELECT status FROM orders WHERE id = 1").Scan(&status1); err != nil {
		return err
	}
	if err := conn.QueryRow(ctx, "SELECT total_cents FROM orders WHERE id = 2").Scan(&total2); err != nil {
		return err
	}
	if status1 != "paid" || total2 != 9900 {
		return fmt.Errorf("unexpected resolved rows: order#1=%s (want paid), order#2=%d (want 9900)", status1, total2)
	}
	log.Printf("  applied resolved conflicts to eden-merged Postgres: orders#1=%s, orders#2 total_cents=%d", status1, total2)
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
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("POST /v1/blobs returned %d: %s", resp.StatusCode, string(body))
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
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET /v1/blobs/%s returned %d: %s", sha, resp.StatusCode, string(body))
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
		return fmt.Errorf("POST %s returned %d (want %d): %s", url, status, wantStatus, string(body))
	}
	if out != nil {
		return json.Unmarshal(body, out)
	}
	return nil
}
