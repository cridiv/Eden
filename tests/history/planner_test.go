package history_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/cridiv/Eden/history"
	"github.com/cridiv/Eden/shared"
)

func newWiredTestServer(t *testing.T, dataDir string, resolver history.IdentityResolver) (*history.Server, *history.DB, *history.BlobStore) {
	t.Helper()
	db, err := history.OpenDB(dataDir + "/eden.db")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	blobs, err := history.NewBlobStore(dataDir+"/blobs", db)
	if err != nil {
		_ = db.Close()
		t.Fatalf("NewBlobStore: %v", err)
	}
	planner, err := history.NewPlanner(db, blobs)
	if err != nil {
		_ = db.Close()
		t.Fatalf("NewPlanner: %v", err)
	}
	srv, err := history.NewServer(
		db,
		blobs,
		resolver,
		history.WithDiffFunc(planner.Diff),
		history.WithMergePlanFunc(planner.PlanMerge),
	)
	if err != nil {
		_ = db.Close()
		t.Fatalf("NewServer: %v", err)
	}
	return srv, db, blobs
}

func seedFixturesViaHTTP(t *testing.T, srv http.Handler, base, forkA, forkB shared.Fixture) {
	t.Helper()
	ips := map[string]string{
		"vm-base":    "10.0.0.1:5000",
		"vm-agent-a": "10.0.0.2:5000",
		"vm-agent-b": "10.0.0.3:5000",
	}

	for _, f := range []shared.Fixture{base, forkA, forkB} {
		for _, c := range f.Commits {
			addr := ips[c.MachineID]
			rec := doRequest(t, srv, http.MethodPost, "/v1/commits", addr, mustJSON(t, shared.CreateCommitRequest{Commit: c}), "application/json")
			if rec.Code != http.StatusCreated {
				t.Fatalf("POST commit %s status=%d body=%s", c.ID, rec.Code, rec.Body.String())
			}
		}
		for _, cp := range f.Checkpoints {
			addr := ips[cp.MachineID]
			rec := doRequest(t, srv, http.MethodPost, "/v1/checkpoints", addr, mustJSON(t, shared.CreateCheckpointRequest{Checkpoint: cp}), "application/json")
			if rec.Code != http.StatusCreated {
				t.Fatalf("POST checkpoint %s status=%d body=%s", cp.ID, rec.Code, rec.Body.String())
			}
		}
	}
}

func TestPlannerCleanMergeEndToEndHTTP(t *testing.T) {
	resolver := history.NewStaticResolver(map[string]string{
		"10.0.0.1": "vm-base",
		"10.0.0.2": "vm-agent-a",
		"10.0.0.3": "vm-agent-b",
	})
	srv, db, _ := newWiredTestServer(t, t.TempDir(), resolver)
	defer db.Close()

	base := loadFixture(t, "base.json")
	forkA := loadFixture(t, "fork-a.json")
	forkB := loadFixture(t, "fork-b.json")
	seedFixturesViaHTTP(t, srv, base, forkA, forkB)

	// 1. POST /v1/diff
	diffRec := doRequest(t, srv, http.MethodPost, "/v1/diff", "10.0.0.2:6000", mustJSON(t, shared.DiffRequest{
		A: "vm-agent-a",
		B: "vm-agent-b",
	}), "application/json")
	if diffRec.Code != http.StatusOK {
		t.Fatalf("POST /v1/diff status=%d body=%s", diffRec.Code, diffRec.Body.String())
	}
	var diffResp shared.DiffResponse
	if err := json.Unmarshal(diffRec.Body.Bytes(), &diffResp); err != nil {
		t.Fatalf("decode DiffResponse: %v", err)
	}
	if diffResp.BaseCheckpointID != "cp-base" {
		t.Fatalf("diff base = %q, want cp-base", diffResp.BaseCheckpointID)
	}
	if len(diffResp.Conflicts) != 0 {
		t.Fatalf("expected 0 diff conflicts, got %+v", diffResp.Conflicts)
	}
	if len(diffResp.OnlyA.Files) != 1 || diffResp.OnlyA.Files[0].Path != "src/checkout.js" {
		t.Fatalf("unexpected OnlyA files: %+v", diffResp.OnlyA.Files)
	}
	if len(diffResp.OnlyB.Packages) != 1 || diffResp.OnlyB.Packages[0].Name != "nodemailer" {
		t.Fatalf("unexpected OnlyB packages: %+v", diffResp.OnlyB.Packages)
	}

	// 2. POST /v1/merge/plan
	planRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.0.2:6001", mustJSON(t, shared.MergePlanRequest{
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
	if plan.BaseCheckpointID != "cp-base" || len(plan.Conflicts) != 0 {
		t.Fatalf("unexpected plan header: base=%q conflicts=%+v", plan.BaseCheckpointID, plan.Conflicts)
	}
	if !reflect.DeepEqual(plan.ServicesToRestart, forkB.Expected.ServicesToRestart) {
		t.Fatalf("ServicesToRestart = %v, want %v", plan.ServicesToRestart, forkB.Expected.ServicesToRestart)
	}
	var migPaths []string
	for _, m := range plan.MigrationsInOrder {
		migPaths = append(migPaths, m.Path)
	}
	if !reflect.DeepEqual(migPaths, forkB.Expected.MigrationsInOrder) {
		t.Fatalf("MigrationsInOrder = %v, want %v", migPaths, forkB.Expected.MigrationsInOrder)
	}
	kinds := actionKinds(plan.Actions)
	for _, want := range []string{"write_file", "install_package", "run_migration", "apply_row", "add_service", "restart_service"} {
		if !slices.Contains(kinds, want) {
			t.Fatalf("plan actions missing %q: got %v", want, kinds)
		}
	}
}

func TestPlannerUntrackedGate(t *testing.T) {
	resolver := history.NewStaticResolver(map[string]string{
		"10.0.0.1": "vm-base",
		"10.0.0.2": "vm-agent-a",
		"10.0.0.3": "vm-agent-b",
	})
	srv, db, _ := newWiredTestServer(t, t.TempDir(), resolver)
	defer db.Close()

	seedFixturesViaHTTP(t, srv, loadFixture(t, "base.json"), loadFixture(t, "fork-a.json"), loadFixture(t, "fork-b.json"))

	untracked := []shared.UntrackedItem{{
		MachineID: "vm-agent-a",
		Kind:      "file",
		Target:    "src/scratch.js",
		Detail:    "modified after last commit",
	}}

	// Blocked when IgnoreUntracked is false.
	blocked := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.0.2:6000", mustJSON(t, shared.MergePlanRequest{
		ForkA:      "vm-agent-a",
		ForkB:      "vm-agent-b",
		UntrackedA: untracked,
	}), "application/json")
	if blocked.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for untracked changes, got %d: %s", blocked.Code, blocked.Body.String())
	}
	if apiErr := decodeAPIError(t, blocked); apiErr.Code != shared.ErrCodeUntrackedChanges {
		t.Fatalf("expected UNTRACKED_CHANGES, got %+v", apiErr)
	}

	// Allowed when IgnoreUntracked is true.
	allowed := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.0.2:6001", mustJSON(t, shared.MergePlanRequest{
		ForkA:           "vm-agent-a",
		ForkB:           "vm-agent-b",
		UntrackedA:      untracked,
		IgnoreUntracked: true,
	}), "application/json")
	if allowed.Code != http.StatusOK {
		t.Fatalf("expected 200 OK when ignoring untracked, got %d: %s", allowed.Code, allowed.Body.String())
	}
	var plan shared.MergePlan
	if err := json.Unmarshal(allowed.Body.Bytes(), &plan); err != nil {
		t.Fatalf("decode MergePlan: %v", err)
	}
	if len(plan.Untracked) != 1 || plan.Untracked[0].Target != "src/scratch.js" {
		t.Fatalf("expected untracked echoed in plan, got %+v", plan.Untracked)
	}
}

func TestPlannerConflictResolutions(t *testing.T) {
	ctx := context.Background()
	resolver := history.NewStaticResolver(map[string]string{
		"10.0.0.1": "vm-base",
		"10.0.0.2": "vm-conflict-a",
		"10.0.0.3": "vm-conflict-b",
	})
	srv, db, blobs := newWiredTestServer(t, t.TempDir(), resolver)
	defer db.Close()

	base := loadFixture(t, "base.json")
	conflict := loadFixture(t, "conflict.json")

	// Store real blobs for checkout.js so git merge-file generates conflict markers.
	mBase, _ := blobs.Put(ctx, []byte(base.Blobs["9f2a000000000000000000000000000000000000000000000000000000000001"]))
	mA, _ := blobs.Put(ctx, []byte(conflict.Blobs["ca1100000000000000000000000000000000000000000000000000000000000a"]))
	mB, _ := blobs.Put(ctx, []byte(conflict.Blobs["cb1100000000000000000000000000000000000000000000000000000000000b"]))

	cBase := base.Commits[0]
	cBase.Changes.Files[0].After = &mBase.SHA256
	_ = db.SaveCommit(ctx, cBase)
	_ = db.SaveCheckpoint(ctx, base.Checkpoints[0])

	ca := conflict.Commits[0]
	ca.Changes.Files[0].Before = &mBase.SHA256
	ca.Changes.Files[0].After = &mA.SHA256
	_ = db.SaveCommit(ctx, ca)
	_ = db.SaveCheckpoint(ctx, conflict.Checkpoints[0])

	cb := conflict.Commits[1]
	cb.Changes.Files[0].Before = &mBase.SHA256
	cb.Changes.Files[0].After = &mB.SHA256
	_ = db.SaveCommit(ctx, cb)
	_ = db.SaveCheckpoint(ctx, conflict.Checkpoints[1])

	// First dry-run: all 5 conflicts reported.
	dryRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.0.2:7000", mustJSON(t, shared.MergePlanRequest{
		ForkA: "vm-conflict-a",
		ForkB: "vm-conflict-b",
	}), "application/json")
	if dryRec.Code != http.StatusOK {
		t.Fatalf("dry-run status=%d body=%s", dryRec.Code, dryRec.Body.String())
	}
	var dryPlan shared.MergePlan
	_ = json.Unmarshal(dryRec.Body.Bytes(), &dryPlan)
	if len(dryPlan.Conflicts) != 5 {
		t.Fatalf("expected 5 conflicts, got %d: %+v", len(dryPlan.Conflicts), dryPlan.Conflicts)
	}

	// Build resolutions for all 5 conflicts.
	var resolutions []shared.ConflictResolution
	for _, c := range dryPlan.Conflicts {
		choice := "a"
		switch c.Kind {
		case shared.ConflictPackage:
			choice = "b"
		case shared.ConflictRowPKCollision:
			choice = "base"
		}
		resolutions = append(resolutions, shared.ConflictResolution{ConflictID: c.ID, Choice: choice})
	}

	resolvedRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.0.2:7001", mustJSON(t, shared.MergePlanRequest{
		ForkA:       "vm-conflict-a",
		ForkB:       "vm-conflict-b",
		Resolutions: resolutions,
	}), "application/json")
	if resolvedRec.Code != http.StatusOK {
		t.Fatalf("resolved plan status=%d body=%s", resolvedRec.Code, resolvedRec.Body.String())
	}
	var resolved shared.MergePlan
	_ = json.Unmarshal(resolvedRec.Body.Bytes(), &resolved)
	if len(resolved.Conflicts) != 0 {
		t.Fatalf("expected 0 remaining conflicts, got %+v", resolved.Conflicts)
	}
	if !slices.Contains(resolved.ServicesToRestart, "metrics") {
		t.Fatalf("expected metrics in ServicesToRestart, got %v", resolved.ServicesToRestart)
	}

	// Check chosen actions: write_file(mA), install_package(express 5.0.0), apply_row(orders:1 paid), add_service(metrics).
	// orders:2 was resolved with "base" so only 1 apply_row should exist.
	rowActions := 0
	foundExpress5 := false
	foundCheckoutA := false
	for _, act := range resolved.Actions {
		switch act.Kind {
		case "write_file":
			val := act.Value.(map[string]any)
			if act.Target == "src/checkout.js" && val["sha256"] == mA.SHA256 {
				foundCheckoutA = true
			}
		case "install_package":
			val := act.Value.(map[string]any)
			if act.Target == "npm:express" && val["version"] == "5.0.0" {
				foundExpress5 = true
			}
		case "apply_row":
			rowActions++
		}
	}
	if !foundCheckoutA || !foundExpress5 || rowActions != 1 {
		t.Fatalf("unexpected resolved actions: checkoutA=%v express5=%v rowActions=%d actions=%+v", foundCheckoutA, foundExpress5, rowActions, resolved.Actions)
	}

	// Invalid resolution choice returns 400 INVALID_REQUEST.
	badRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.0.2:7002", mustJSON(t, shared.MergePlanRequest{
		ForkA:       "vm-conflict-a",
		ForkB:       "vm-conflict-b",
		Resolutions: []shared.ConflictResolution{{ConflictID: dryPlan.Conflicts[0].ID, Choice: "nope"}},
	}), "application/json")
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid resolution choice, got %d: %s", badRec.Code, badRec.Body.String())
	}
}

func TestPlannerBaseServicePortCollision(t *testing.T) {
	ctx := context.Background()
	db, err := history.OpenDB(":memory:")
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	defer db.Close()

	planner, err := history.NewPlanner(db, nil)
	if err != nil {
		t.Fatalf("NewPlanner: %v", err)
	}

	t0 := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	port8000 := 8000
	baseAPI := shared.ServiceSpec{Name: "api", Start: "npm start", Port: &port8000}
	newWeb := shared.ServiceSpec{Name: "web2", Start: "npm run web2", Port: &port8000}

	_ = db.SaveCommit(ctx, shared.Commit{
		ID: "c1", MachineID: "vm-base", Actor: "setup", Why: "base", Tests: shared.TestPassed, CreatedAt: t0,
		Changes: shared.ChangeSet{Services: []shared.ServiceChange{{Name: "api", Action: shared.ServiceAdded, After: &baseAPI}}},
	})
	_ = db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-base", CommitID: "c1", MachineID: "vm-base", PointID: "pt-base", Complete: true, CreatedAt: t0})

	_ = db.SaveCommit(ctx, shared.Commit{
		ID: "c2", MachineID: "vm-a", Parent: strPtr("c1"), Actor: "a", Why: "add web2 on 8000", Tests: shared.TestPassed, CreatedAt: t0.Add(time.Minute),
		Changes: shared.ChangeSet{Services: []shared.ServiceChange{{Name: "web2", Action: shared.ServiceAdded, After: &newWeb}}},
	})
	_ = db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-a", CommitID: "c2", MachineID: "vm-a", PointID: "pt-a", ParentCheckpointID: strPtr("cp-base"), Complete: true, CreatedAt: t0.Add(time.Minute)})

	_ = db.SaveCommit(ctx, shared.Commit{
		ID: "c3", MachineID: "vm-b", Parent: strPtr("c1"), Actor: "b", Why: "noop", Tests: shared.TestPassed, CreatedAt: t0.Add(time.Minute),
	})
	_ = db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-b", CommitID: "c3", MachineID: "vm-b", PointID: "pt-b", ParentCheckpointID: strPtr("cp-base"), Complete: true, CreatedAt: t0.Add(time.Minute)})

	plan, err := planner.PlanMerge(ctx, shared.MergePlanRequest{ForkA: "vm-a", ForkB: "vm-b"})
	if err != nil {
		t.Fatalf("PlanMerge: %v", err)
	}
	if len(plan.Conflicts) != 1 || plan.Conflicts[0].Kind != shared.ConflictServicePort || plan.Conflicts[0].Target != "port:8000" {
		t.Fatalf("expected service_port conflict on port:8000 against base api, got %+v", plan.Conflicts)
	}
}

func TestPlannerErrorsOverHTTP(t *testing.T) {
	ctx := context.Background()
	resolver := history.NewStaticResolver(map[string]string{
		"10.0.0.1": "vm-x",
		"10.0.0.2": "vm-y",
	})
	srv, db, _ := newWiredTestServer(t, t.TempDir(), resolver)
	defer db.Close()

	t0 := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	_ = db.SaveCommit(ctx, shared.Commit{ID: "cx", MachineID: "vm-x", Actor: "x", Why: "x", Tests: shared.TestPassed, CreatedAt: t0})
	_ = db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-x", CommitID: "cx", MachineID: "vm-x", PointID: "pt-x", Complete: true, CreatedAt: t0})

	_ = db.SaveCommit(ctx, shared.Commit{ID: "cy", MachineID: "vm-y", Actor: "y", Why: "y", Tests: shared.TestPassed, CreatedAt: t0})
	_ = db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-y", CommitID: "cy", MachineID: "vm-y", PointID: "pt-y", Complete: true, CreatedAt: t0})
	_ = db.SaveCheckpoint(ctx, shared.Checkpoint{ID: "cp-y-inc", CommitID: "cy", MachineID: "vm-y", PointID: "pt-y2", Complete: false, CreatedAt: t0.Add(time.Minute)})

	// Unrelated machines -> 409 UNRELATED_MACHINES.
	uRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.0.1:8000", mustJSON(t, shared.MergePlanRequest{
		ForkA: "cp-x",
		ForkB: "cp-y",
	}), "application/json")
	if uRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for unrelated machines, got %d: %s", uRec.Code, uRec.Body.String())
	}
	if apiErr := decodeAPIError(t, uRec); apiErr.Code != shared.ErrCodeUnrelatedMachines {
		t.Fatalf("expected UNRELATED_MACHINES, got %+v", apiErr)
	}

	// Incomplete checkpoint -> 409 INCOMPLETE_CHECKPOINT.
	iRec := doRequest(t, srv, http.MethodPost, "/v1/merge/plan", "10.0.0.1:8001", mustJSON(t, shared.MergePlanRequest{
		ForkA: "cp-x",
		ForkB: "cp-y-inc",
	}), "application/json")
	if iRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for incomplete checkpoint, got %d: %s", iRec.Code, iRec.Body.String())
	}
	if apiErr := decodeAPIError(t, iRec); apiErr.Code != shared.ErrCodeIncompleteCheckpoint {
		t.Fatalf("expected INCOMPLETE_CHECKPOINT, got %+v", apiErr)
	}
}
