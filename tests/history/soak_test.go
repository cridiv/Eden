package history_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/cridiv/Eden/history"
	"github.com/cridiv/Eden/shared"
)

// TestRepeatedMergeConflictAndCrashSoak runs 50 end-to-end merge trials against
// a real historyd HTTP handler (SQLite WAL + SHA-256 BlobStore + whoIs +
// git merge-file + atomic transactional DB apply):
//   - 20 clean 3-way parallel merges (code + migration + live rows + services)
//   - 15 multi-kind conflicts (row_update, row_delete_update, row_pk_collision,
//     overlapping file edits, duplicate service port) caught & resolved
//   -  8 mid-merge server crashes (abrupt DB/server close & reopen on same dir)
//   -  7 mid-apply DB crash / atomic rollback trials (DDL + partial rows rolled back)
func TestRepeatedMergeConflictAndCrashSoak(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()

	// Pre-map IPs for all 50 trials so whoIs verifies real caller addresses.
	ipMap := map[string]string{}
	ipFor := func(idx int) string {
		// 10.<hi>.<lo>.1
		return fmt.Sprintf("10.%d.%d.1", idx/200+1, idx%200+1)
	}
	nextIP := 0
	allocVM := func(machineID string) string {
		ip := ipFor(nextIP)
		nextIP++
		ipMap[ip] = machineID
		return ip + ":4000"
	}

	type vmTriple struct {
		baseID, aID, bID       string
		baseAddr, aAddr, bAddr string
	}
	cleanVMs := make([]vmTriple, 20)
	for i := range cleanVMs {
		b, a, c := fmt.Sprintf("vm-clean-base-%02d", i), fmt.Sprintf("vm-clean-a-%02d", i), fmt.Sprintf("vm-clean-b-%02d", i)
		cleanVMs[i] = vmTriple{b, a, c, allocVM(b), allocVM(a), allocVM(c)}
	}
	conflictVMs := make([]vmTriple, 15)
	for i := range conflictVMs {
		b, a, c := fmt.Sprintf("vm-cf-base-%02d", i), fmt.Sprintf("vm-cf-a-%02d", i), fmt.Sprintf("vm-cf-b-%02d", i)
		conflictVMs[i] = vmTriple{b, a, c, allocVM(b), allocVM(a), allocVM(c)}
	}
	crashVMs := make([]vmTriple, 8)
	for i := range crashVMs {
		b, a, c := fmt.Sprintf("vm-crash-base-%02d", i), fmt.Sprintf("vm-crash-a-%02d", i), fmt.Sprintf("vm-crash-b-%02d", i)
		crashVMs[i] = vmTriple{b, a, c, allocVM(b), allocVM(a), allocVM(c)}
	}

	resolver := history.NewStaticResolver(ipMap)
	srv, db, blobs := newWiredTestServer(t, dataDir, resolver)
	defer func() {
		if db != nil {
			_ = db.Close()
		}
	}()

	newSQLiteAppDB := func() *sql.DB {
		t.Helper()
		appDB, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := appDB.ExecContext(ctx, `
			CREATE TABLE orders (id INTEGER PRIMARY KEY, customer TEXT NOT NULL, total INTEGER NOT NULL, status TEXT NOT NULL);
			INSERT INTO orders (id, customer, total, status) VALUES (1, 'alice', 4200, 'pending');
		`); err != nil {
			t.Fatal(err)
		}
		return appDB
	}

	var (
		planDurations  []time.Duration
		cleanPassed    int
		conflictPassed int
		crashPassed    int
		rollbackPassed int
	)

	// -------------------------------------------------------------------------
	// 1. 20 Clean 3-way parallel merges (git merge-file + DDL + row + service)
	// -------------------------------------------------------------------------
	for i, vm := range cleanVMs {
		cpBase := fmt.Sprintf("cp-clean-base-%02d", i)
		cpA := fmt.Sprintf("cp-clean-a-%02d", i)
		cpB := fmt.Sprintf("cp-clean-b-%02d", i)
		cBase := fmt.Sprintf("c-clean-base-%02d", i)
		now := time.Now().UTC()

		baseCode := []byte(fmt.Sprintf("const trial = %d;\nconst retries = 0;\nfunction pay(x) {\n  return charge(x);\n}\n", i))
		codeA := []byte(fmt.Sprintf("const trial = %d;\nconst retries = 3;\nfunction pay(x) {\n  return charge(x);\n}\n", i))
		codeB := []byte(fmt.Sprintf("const trial = %d;\nconst retries = 0;\nfunction pay(x) {\n  return chargeWithEmail(x);\n}\n", i))
		migSQL := []byte(fmt.Sprintf("ALTER TABLE orders ADD COLUMN retry_%d INTEGER NOT NULL DEFAULT 0;\n", i))

		baseSHA := uploadBlobHTTP(t, srv, vm.baseAddr, baseCode)
		port8000 := 8000
		apiSpec := shared.ServiceSpec{Name: "api", Start: "npm start", Port: &port8000}
		postCommitHTTP(t, srv, vm.baseAddr, shared.Commit{
			ID: cBase, MachineID: vm.baseID, Actor: "setup", Why: "base", Tests: shared.TestPassed, CreatedAt: now,
			Changes: shared.ChangeSet{
				Files:    []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, After: &baseSHA}},
				Services: []shared.ServiceChange{{Name: "api", Action: shared.ServiceAdded, After: &apiSpec}},
			},
		})
		postCheckpointHTTP(t, srv, vm.baseAddr, shared.Checkpoint{
			ID: cpBase, CommitID: cBase, MachineID: vm.baseID, PointID: fmt.Sprintf("pt-cb-%02d", i), Complete: true, CreatedAt: now,
		})

		// Fork A: edits line 2 of checkout.js + adds SQL migration
		postLineageHTTP(t, srv, vm.aAddr, vm.aID, &cpBase)
		shaA := uploadBlobHTTP(t, srv, vm.aAddr, codeA)
		migSHA := uploadBlobHTTP(t, srv, vm.aAddr, migSQL)
		postCommitHTTP(t, srv, vm.aAddr, shared.Commit{
			ID: fmt.Sprintf("c-clean-a-%02d", i), MachineID: vm.aID, Parent: &cBase, Actor: "agent-a", Why: "add retry",
			Tests: shared.TestPassed, CreatedAt: now.Add(time.Second),
			Changes: shared.ChangeSet{
				Files: []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, Before: &baseSHA, After: &shaA}},
				Database: shared.DatabaseChanges{
					Migrations: []shared.MigrationChange{{Path: fmt.Sprintf("migrations/004_retry_%d.sql", i), Hash: migSHA, OrderKey: "004"}},
				},
			},
		})
		postCheckpointHTTP(t, srv, vm.aAddr, shared.Checkpoint{
			ID: cpA, CommitID: fmt.Sprintf("c-clean-a-%02d", i), MachineID: vm.aID, PointID: fmt.Sprintf("pt-ca-%02d", i), ParentCheckpointID: &cpBase, Complete: true, CreatedAt: now.Add(time.Second),
		})

		// Fork B: edits line 4 of checkout.js + inserts bob row + adds worker service
		postLineageHTTP(t, srv, vm.bAddr, vm.bID, &cpBase)
		shaB := uploadBlobHTTP(t, srv, vm.bAddr, codeB)
		workerSpec := shared.ServiceSpec{Name: "worker", Start: "npm run worker"}
		rowID := 10 + i
		postCommitHTTP(t, srv, vm.bAddr, shared.Commit{
			ID: fmt.Sprintf("c-clean-b-%02d", i), MachineID: vm.bID, Parent: &cBase, Actor: "agent-b", Why: "add worker + row",
			Tests: shared.TestPassed, CreatedAt: now.Add(2 * time.Second),
			Changes: shared.ChangeSet{
				Files:    []shared.FileChange{{Path: "src/checkout.js", Kind: shared.FileKindGit, Before: &baseSHA, After: &shaB}},
				Services: []shared.ServiceChange{{Name: "worker", Action: shared.ServiceAdded, After: &workerSpec}},
				Database: shared.DatabaseChanges{Rows: []shared.RowChange{{
					Table: "orders", PK: map[string]any{"id": rowID}, Op: shared.RowOpInsert,
					After: map[string]any{"id": rowID, "customer": "bob", "total": 2500 + i, "status": "pending"},
				}}},
			},
		})
		postCheckpointHTTP(t, srv, vm.bAddr, shared.Checkpoint{
			ID: cpB, CommitID: fmt.Sprintf("c-clean-b-%02d", i), MachineID: vm.bID, PointID: fmt.Sprintf("pt-cb2-%02d", i), ParentCheckpointID: &cpBase, Complete: true, CreatedAt: now.Add(2 * time.Second),
		})

		t0 := time.Now()
		planRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", vm.aAddr, mustJSON(t, shared.MergePlanRequest{
			ForkA: cpA, ForkB: cpB,
		}), "application/json")
		planDurations = append(planDurations, time.Since(t0))
		if planRec.Code != http.StatusOK {
			t.Fatalf("clean trial %d: merge plan status=%d body=%s", i, planRec.Code, planRec.Body.String())
		}
		var plan shared.MergePlan
		if err := json.Unmarshal(planRec.Body.Bytes(), &plan); err != nil {
			t.Fatal(err)
		}
		if len(plan.Conflicts) != 0 {
			t.Fatalf("clean trial %d: unexpected conflicts: %+v", i, plan.Conflicts)
		}

		var mergedCodeSHA string
		var rows []shared.RowChange
		for _, act := range plan.Actions {
			if act.Kind == "write_file" && act.Target == "src/checkout.js" {
				mergedCodeSHA = act.Value.(map[string]any)["sha256"].(string)
			}
			if act.Kind == "apply_row" {
				raw, _ := json.Marshal(act.Value)
				var rc shared.RowChange
				if err := json.Unmarshal(raw, &rc); err != nil {
					t.Fatal(err)
				}
				rows = append(rows, rc)
			}
		}
		dlRec := doRequest(t, srv, http.MethodGet, "/v1/blobs/"+mergedCodeSHA, vm.aAddr, nil, "")
		if dlRec.Code != http.StatusOK {
			t.Fatalf("clean trial %d: GET merged blob status=%d", i, dlRec.Code)
		}
		mergedText := dlRec.Body.String()
		if !strings.Contains(mergedText, "retries = 3") || !strings.Contains(mergedText, "chargeWithEmail") {
			t.Fatalf("clean trial %d: merged file missing changes:\n%s", i, mergedText)
		}

		appDB := newSQLiteAppDB()
		scripts, err := history.LoadMigrationScripts(ctx, blobs, plan.MigrationsInOrder)
		if err != nil {
			t.Fatalf("clean trial %d: LoadMigrationScripts: %v", i, err)
		}
		if err := history.ApplyDBMerge(ctx, history.NewSQLDBRunner(appDB, history.DialectQuestionMark), scripts, rows); err != nil {
			t.Fatalf("clean trial %d: ApplyDBMerge: %v", i, err)
		}
		var count int
		if err := appDB.QueryRow(`SELECT COUNT(*) FROM orders`).Scan(&count); err != nil || count != 2 {
			t.Fatalf("clean trial %d: row count=%d err=%v, want 2", i, count, err)
		}
		_ = appDB.Close()
		cleanPassed++
	}

	// -------------------------------------------------------------------------
	// 2. 15 Conflict trials across 5 conflict kinds (catch + resolve cleanly)
	// -------------------------------------------------------------------------
	kinds := []shared.ConflictKind{
		shared.ConflictRowUpdate,
		shared.ConflictRowDeleteUpdate,
		shared.ConflictRowPKCollision,
		shared.ConflictFile,
		shared.ConflictServicePort,
	}
	for i, vm := range conflictVMs {
		wantKind := kinds[i%len(kinds)]
		cpBase := fmt.Sprintf("cp-cf-base-%02d", i)
		cpA := fmt.Sprintf("cp-cf-a-%02d", i)
		cpB := fmt.Sprintf("cp-cf-b-%02d", i)
		cBase := fmt.Sprintf("c-cf-base-%02d", i)
		now := time.Now().UTC()

		baseSHA := uploadBlobHTTP(t, srv, vm.baseAddr, []byte("line1=base\nline2=same\n"))
		postCommitHTTP(t, srv, vm.baseAddr, shared.Commit{
			ID: cBase, MachineID: vm.baseID, Actor: "setup", Why: "base", Tests: shared.TestPassed, CreatedAt: now,
			Changes: shared.ChangeSet{Files: []shared.FileChange{{Path: "app.txt", Kind: shared.FileKindGit, After: &baseSHA}}},
		})
		postCheckpointHTTP(t, srv, vm.baseAddr, shared.Checkpoint{
			ID: cpBase, CommitID: cBase, MachineID: vm.baseID, PointID: fmt.Sprintf("pt-cfb-%02d", i), Complete: true, CreatedAt: now,
		})

		var csA, csB shared.ChangeSet
		switch wantKind {
		case shared.ConflictRowUpdate:
			csA.Database.Rows = []shared.RowChange{{Table: "orders", PK: map[string]any{"id": 1}, Op: shared.RowOpUpdate, Before: map[string]any{"status": "pending"}, After: map[string]any{"status": "paid"}}}
			csB.Database.Rows = []shared.RowChange{{Table: "orders", PK: map[string]any{"id": 1}, Op: shared.RowOpUpdate, Before: map[string]any{"status": "pending"}, After: map[string]any{"status": "cancelled"}}}
		case shared.ConflictRowDeleteUpdate:
			csA.Database.Rows = []shared.RowChange{{Table: "orders", PK: map[string]any{"id": 1}, Op: shared.RowOpDelete, Before: map[string]any{"id": 1, "status": "pending"}}}
			csB.Database.Rows = []shared.RowChange{{Table: "orders", PK: map[string]any{"id": 1}, Op: shared.RowOpUpdate, Before: map[string]any{"status": "pending"}, After: map[string]any{"status": "shipped"}}}
		case shared.ConflictRowPKCollision:
			csA.Database.Rows = []shared.RowChange{{Table: "orders", PK: map[string]any{"id": 99}, Op: shared.RowOpInsert, After: map[string]any{"id": 99, "customer": "a"}}}
			csB.Database.Rows = []shared.RowChange{{Table: "orders", PK: map[string]any{"id": 99}, Op: shared.RowOpInsert, After: map[string]any{"id": 99, "customer": "b"}}}
		case shared.ConflictFile:
			shaA := uploadBlobHTTP(t, srv, vm.aAddr, []byte("line1=from-A\nline2=same\n"))
			shaB := uploadBlobHTTP(t, srv, vm.bAddr, []byte("line1=from-B\nline2=same\n"))
			csA.Files = []shared.FileChange{{Path: "app.txt", Kind: shared.FileKindGit, Before: &baseSHA, After: &shaA}}
			csB.Files = []shared.FileChange{{Path: "app.txt", Kind: shared.FileKindGit, Before: &baseSHA, After: &shaB}}
		case shared.ConflictServicePort:
			p := 9090
			sA := shared.ServiceSpec{Name: "svc-a", Start: "node a.js", Port: &p}
			sB := shared.ServiceSpec{Name: "svc-b", Start: "node b.js", Port: &p}
			csA.Services = []shared.ServiceChange{{Name: "svc-a", Action: shared.ServiceAdded, After: &sA}}
			csB.Services = []shared.ServiceChange{{Name: "svc-b", Action: shared.ServiceAdded, After: &sB}}
		}

		postLineageHTTP(t, srv, vm.aAddr, vm.aID, &cpBase)
		postCommitHTTP(t, srv, vm.aAddr, shared.Commit{
			ID: fmt.Sprintf("c-cf-a-%02d", i), MachineID: vm.aID, Parent: &cBase, Actor: "a", Why: "change a", Tests: shared.TestPassed, CreatedAt: now.Add(time.Second), Changes: csA,
		})
		postCheckpointHTTP(t, srv, vm.aAddr, shared.Checkpoint{
			ID: cpA, CommitID: fmt.Sprintf("c-cf-a-%02d", i), MachineID: vm.aID, PointID: fmt.Sprintf("pt-cfa-%02d", i), ParentCheckpointID: &cpBase, Complete: true, CreatedAt: now.Add(time.Second),
		})

		postLineageHTTP(t, srv, vm.bAddr, vm.bID, &cpBase)
		postCommitHTTP(t, srv, vm.bAddr, shared.Commit{
			ID: fmt.Sprintf("c-cf-b-%02d", i), MachineID: vm.bID, Parent: &cBase, Actor: "b", Why: "change b", Tests: shared.TestPassed, CreatedAt: now.Add(2 * time.Second), Changes: csB,
		})
		postCheckpointHTTP(t, srv, vm.bAddr, shared.Checkpoint{
			ID: cpB, CommitID: fmt.Sprintf("c-cf-b-%02d", i), MachineID: vm.bID, PointID: fmt.Sprintf("pt-cfb2-%02d", i), ParentCheckpointID: &cpBase, Complete: true, CreatedAt: now.Add(2 * time.Second),
		})

		t0 := time.Now()
		dryRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", vm.aAddr, mustJSON(t, shared.MergePlanRequest{
			ForkA: cpA, ForkB: cpB,
		}), "application/json")
		planDurations = append(planDurations, time.Since(t0))
		if dryRec.Code != http.StatusOK {
			t.Fatalf("conflict trial %d: status=%d body=%s", i, dryRec.Code, dryRec.Body.String())
		}
		var dry shared.MergePlan
		if err := json.Unmarshal(dryRec.Body.Bytes(), &dry); err != nil {
			t.Fatal(err)
		}
		if len(dry.Conflicts) != 1 || dry.Conflicts[0].Kind != wantKind {
			t.Fatalf("conflict trial %d: got %+v, want single conflict of kind %s", i, dry.Conflicts, wantKind)
		}

		choice := "a"
		if i%2 == 1 {
			choice = "b"
		}
		resRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", vm.aAddr, mustJSON(t, shared.MergePlanRequest{
			ForkA: cpA, ForkB: cpB,
			Resolutions: []shared.ConflictResolution{{ConflictID: dry.Conflicts[0].ID, Choice: choice}},
		}), "application/json")
		if resRec.Code != http.StatusOK {
			t.Fatalf("conflict trial %d resolve: status=%d body=%s", i, resRec.Code, resRec.Body.String())
		}
		var resolved shared.MergePlan
		if err := json.Unmarshal(resRec.Body.Bytes(), &resolved); err != nil {
			t.Fatal(err)
		}
		if len(resolved.Conflicts) != 0 {
			t.Fatalf("conflict trial %d: unresolved conflicts remain: %+v", i, resolved.Conflicts)
		}
		conflictPassed++
	}

	// -------------------------------------------------------------------------
	// 3. 8 Mid-merge server crash & recovery trials (stop & reopen twice mid-flow)
	// -------------------------------------------------------------------------
	for i, vm := range crashVMs {
		cpBase := fmt.Sprintf("cp-crash-base-%02d", i)
		cpA := fmt.Sprintf("cp-crash-a-%02d", i)
		cpB := fmt.Sprintf("cp-crash-b-%02d", i)
		cBase := fmt.Sprintf("c-cr-base-%02d", i)
		now := time.Now().UTC()

		baseSHA := uploadBlobHTTP(t, srv, vm.baseAddr, []byte("a=1\nmid=ok\nb=2\n"))
		postCommitHTTP(t, srv, vm.baseAddr, shared.Commit{
			ID: cBase, MachineID: vm.baseID, Actor: "setup", Why: "base", Tests: shared.TestPassed, CreatedAt: now,
			Changes: shared.ChangeSet{Files: []shared.FileChange{{Path: "cfg.env", Kind: shared.FileKindGit, After: &baseSHA}}},
		})
		postCheckpointHTTP(t, srv, vm.baseAddr, shared.Checkpoint{
			ID: cpBase, CommitID: cBase, MachineID: vm.baseID, PointID: fmt.Sprintf("pt-crb-%02d", i), Complete: true, CreatedAt: now,
		})

		postLineageHTTP(t, srv, vm.aAddr, vm.aID, &cpBase)
		shaA := uploadBlobHTTP(t, srv, vm.aAddr, []byte(fmt.Sprintf("a=%d\nmid=ok\nb=2\n", 10+i)))
		postCommitHTTP(t, srv, vm.aAddr, shared.Commit{
			ID: fmt.Sprintf("c-cr-a-%02d", i), MachineID: vm.aID, Parent: &cBase, Actor: "a", Why: "a edit", Tests: shared.TestPassed, CreatedAt: now.Add(time.Second),
			Changes: shared.ChangeSet{Files: []shared.FileChange{{Path: "cfg.env", Kind: shared.FileKindGit, Before: &baseSHA, After: &shaA}}},
		})
		postCheckpointHTTP(t, srv, vm.aAddr, shared.Checkpoint{
			ID: cpA, CommitID: fmt.Sprintf("c-cr-a-%02d", i), MachineID: vm.aID, PointID: fmt.Sprintf("pt-cra-%02d", i), ParentCheckpointID: &cpBase, Complete: true, CreatedAt: now.Add(time.Second),
		})

		// CRASH #1: shut down historyd & SQLite store between fork-a and fork-b commits.
		_ = db.Close()
		srv, db, blobs = newWiredTestServer(t, dataDir, resolver)

		postLineageHTTP(t, srv, vm.bAddr, vm.bID, &cpBase)
		shaB := uploadBlobHTTP(t, srv, vm.bAddr, []byte(fmt.Sprintf("a=1\nmid=ok\nb=%d\n", 20+i)))
		postCommitHTTP(t, srv, vm.bAddr, shared.Commit{
			ID: fmt.Sprintf("c-cr-b-%02d", i), MachineID: vm.bID, Parent: &cBase, Actor: "b", Why: "b edit", Tests: shared.TestPassed, CreatedAt: now.Add(2 * time.Second),
			Changes: shared.ChangeSet{Files: []shared.FileChange{{Path: "cfg.env", Kind: shared.FileKindGit, Before: &baseSHA, After: &shaB}}},
		})
		postCheckpointHTTP(t, srv, vm.bAddr, shared.Checkpoint{
			ID: cpB, CommitID: fmt.Sprintf("c-cr-b-%02d", i), MachineID: vm.bID, PointID: fmt.Sprintf("pt-crb2-%02d", i), ParentCheckpointID: &cpBase, Complete: true, CreatedAt: now.Add(2 * time.Second),
		})

		// CRASH #2: shut down historyd & SQLite store right before merge planning.
		_ = db.Close()
		srv, db, blobs = newWiredTestServer(t, dataDir, resolver)

		t0 := time.Now()
		planRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", vm.bAddr, mustJSON(t, shared.MergePlanRequest{
			ForkA: cpA, ForkB: cpB,
		}), "application/json")
		planDurations = append(planDurations, time.Since(t0))
		if planRec.Code != http.StatusOK {
			t.Fatalf("crash trial %d: status=%d body=%s", i, planRec.Code, planRec.Body.String())
		}
		var plan shared.MergePlan
		if err := json.Unmarshal(planRec.Body.Bytes(), &plan); err != nil {
			t.Fatal(err)
		}
		if len(plan.Conflicts) != 0 || len(plan.Actions) != 1 {
			t.Fatalf("crash trial %d: unexpected plan after double crash: %+v", i, plan)
		}
		mergedSHA := plan.Actions[0].Value.(map[string]any)["sha256"].(string)
		dlRec := doRequest(t, srv, http.MethodGet, "/v1/blobs/"+mergedSHA, vm.bAddr, nil, "")
		want := fmt.Sprintf("a=%d\nmid=ok\nb=%d\n", 10+i, 20+i)
		if dlRec.Body.String() != want {
			t.Fatalf("crash trial %d: merged=%q want=%q", i, dlRec.Body.String(), want)
		}
		crashPassed++
	}

	// -------------------------------------------------------------------------
	// 4. 7 Mid-apply DB failure / atomic rollback trials (DDL + partial rows)
	// -------------------------------------------------------------------------
	for i := 0; i < 7; i++ {
		appDB := newSQLiteAppDB()
		tbl := fmt.Sprintf("rb_table_%d", i)
		migMeta, err := blobs.Put(ctx, []byte(fmt.Sprintf(`CREATE TABLE %s (id INTEGER PRIMARY KEY, note TEXT NOT NULL);`, tbl)))
		if err != nil {
			t.Fatal(err)
		}
		scripts, err := history.LoadMigrationScripts(ctx, blobs, []shared.MigrationChange{
			{Path: fmt.Sprintf("migrations/09%d_rb.sql", i), Hash: migMeta.SHA256, OrderKey: fmt.Sprintf("09%d", i)},
		})
		if err != nil {
			t.Fatal(err)
		}
		err = history.ApplyDBMerge(ctx, history.NewSQLDBRunner(appDB, history.DialectQuestionMark), scripts, []shared.RowChange{
			{Table: tbl, PK: map[string]any{"id": 1}, Op: shared.RowOpInsert, After: map[string]any{"id": 1, "note": "valid-before-crash"}},
			{Table: tbl, PK: map[string]any{"id": 2}, Op: shared.RowOpInsert, After: map[string]any{"id": 2, "note": nil}}, // violates NOT NULL!
		})
		if err == nil {
			t.Fatalf("rollback trial %d: expected NOT NULL failure, got nil", i)
		}
		var tableExists int
		if err := appDB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, tbl).Scan(&tableExists); err != nil {
			t.Fatal(err)
		}
		if tableExists != 0 {
			t.Fatalf("rollback trial %d: DDL table %s leaked after failed apply!", i, tbl)
		}
		var aliceStatus string
		if err := appDB.QueryRow(`SELECT status FROM orders WHERE id = 1`).Scan(&aliceStatus); err != nil || aliceStatus != "pending" {
			t.Fatalf("rollback trial %d: base row mutated: status=%q err=%v", i, aliceStatus, err)
		}
		_ = appDB.Close()
		rollbackPassed++
	}

	sort.Slice(planDurations, func(i, j int) bool { return planDurations[i] < planDurations[j] })
	p50 := planDurations[len(planDurations)/2]
	p95 := planDurations[(len(planDurations)*95)/100]
	maxD := planDurations[len(planDurations)-1]
	total := cleanPassed + conflictPassed + crashPassed + rollbackPassed
	if total != 50 {
		t.Fatalf("expected 50 trials, got %d", total)
	}
	t.Logf("SOAK SUMMARY: %d/50 passed (%d clean 3-way merges, %d conflict+resolve, %d mid-merge server crashes, %d atomic DB rollbacks) | merge plan p50=%.2fms p95=%.2fms max=%.2fms",
		total, cleanPassed, conflictPassed, crashPassed, rollbackPassed,
		float64(p50.Microseconds())/1000.0,
		float64(p95.Microseconds())/1000.0,
		float64(maxD.Microseconds())/1000.0,
	)
}
