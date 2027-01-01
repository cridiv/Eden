package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	sessiondpb "github.com/cridiv/Eden/platform/internal/sessiond/pb"
	"github.com/cridiv/Eden/shared"
)

type fakeVx struct {
	machines    map[string]string
	calls       []string
	captureName string
	forkID      string
	forkErr     error
	pointID     string
	captureErr  error
	closed      bool
}

func (f *fakeVx) ResolveMachine(_ context.Context, nameOrID string) (string, error) {
	id, ok := f.machines[nameOrID]
	if !ok {
		return "", fmt.Errorf("unknown machine %q", nameOrID)
	}
	return id, nil
}

func (f *fakeVx) CapturePoint(_ context.Context, machineID, name string) (string, error) {
	f.calls = append(f.calls, "capture:"+machineID)
	f.captureName = name
	if f.captureErr != nil {
		return "", f.captureErr
	}
	return f.pointID, nil
}

func (f *fakeVx) Fork(_ context.Context, pointID, name string) (string, error) {
	f.calls = append(f.calls, fmt.Sprintf("fork:%s:%s", pointID, name))
	if f.forkErr != nil {
		return f.forkID, f.forkErr
	}
	return f.forkID, nil
}

func (f *fakeVx) Close() error {
	f.closed = true
	return nil
}

type mergeFake struct {
	*fakeVx

	plan         shared.MergePlan
	planErr      error
	planRespErr  string
	planRespCode string
	basePoint    string
	cpErr        error
	cpRespErr    string
	apply        shared.SessionApplyResponse
	applyErr     error
	tests        shared.SessionRunTestsResponse
	testsErr     error
	seal         shared.Checkpoint
	sealErr      error
	statuses     map[string]shared.SessionStatusResponse
	requests     map[string][]byte
}

func ptrString(s string) *string { return &s }

func newMergeFake() *mergeFake {
	f := &mergeFake{
		fakeVx: &fakeVx{
			machines: map[string]string{
				"fork-a": "mch_a",
				"fork-b": "mch_b",
				"merged": "mch_merged",
			},
			forkID:  "mch_merged",
			pointID: "pnt_merged",
		},
		plan: shared.MergePlan{
			BaseCheckpointID: "cp_base",
			ForkA:            "mch_a",
			ForkB:            "mch_b",
			Actions:          []shared.MergeAction{{Kind: "write_file", Target: "/app/src/checkout.js"}},
			ServicesToRestart: []string{
				"api",
			},
		},
		basePoint: "pnt_base",
		apply:     shared.SessionApplyResponse{Applied: true, RestartedServices: []string{"api"}},
		tests:     shared.SessionRunTestsResponse{Status: shared.TestPassed, Output: "$ npm test\nok\n"},
		statuses:  map[string]shared.SessionStatusResponse{},
		requests:  map[string][]byte{},
	}
	return f
}

func (f *mergeFake) CallGuest(_ context.Context, machineID, _ string, method string, payload []byte) ([]byte, error) {
	f.calls = append(f.calls, fmt.Sprintf("sessiond:%s@%s", method, machineID))
	var env sessiondpb.Envelope
	if err := proto.Unmarshal(payload, &env); err != nil {
		return nil, err
	}
	f.requests[method] = env.GetJson()

	var (
		resp any
		err  error
	)
	switch method {
	case sessiondpb.Sessiond_Status_FullMethodName:
		if st, ok := f.statuses[machineID]; ok {
			resp = st
		} else {
			resp = shared.SessionStatusResponse{MachineID: machineID}
		}
	case sessiondpb.Sessiond_MergePlan_FullMethodName:
		if f.planErr != nil {
			return nil, f.planErr
		}
		if f.planRespErr != "" {
			resp = shared.SessionMergePlanResponse{Error: f.planRespErr, Code: f.planRespCode}
		} else {
			resp = shared.SessionMergePlanResponse{Plan: f.plan}
		}
	case sessiondpb.Sessiond_Checkpoint_FullMethodName:
		if f.cpErr != nil {
			return nil, f.cpErr
		}
		var req shared.SessionCheckpointRequest
		if err := json.Unmarshal(env.GetJson(), &req); err != nil {
			return nil, err
		}
		if f.cpRespErr != "" {
			resp = shared.SessionCheckpointResponse{Error: f.cpRespErr, Code: shared.ErrCodeNotFound}
		} else {
			resp = shared.SessionCheckpointResponse{Checkpoint: shared.Checkpoint{
				ID:        req.CheckpointID,
				CommitID:  "c_base",
				MachineID: "mch_base",
				PointID:   f.basePoint,
				Complete:  true,
			}}
		}
	case sessiondpb.Sessiond_Apply_FullMethodName:
		if f.applyErr != nil {
			return nil, f.applyErr
		}
		resp = f.apply
	case sessiondpb.Sessiond_RunTests_FullMethodName:
		if f.testsErr != nil {
			return nil, f.testsErr
		}
		resp = f.tests
	case sessiondpb.Sessiond_Seal_FullMethodName:
		if f.sealErr != nil {
			return nil, f.sealErr
		}
		var req shared.SessionSealRequest
		if err := json.Unmarshal(env.GetJson(), &req); err != nil {
			return nil, err
		}
		cp := f.seal
		if cp.ID == "" {
			cp = shared.Checkpoint{
				ID:        "cp_merged",
				CommitID:  "c_merged",
				MachineID: machineID,
				PointID:   req.PointID,
				Complete:  true,
			}
		}
		resp = shared.SessionSealResponse{Checkpoint: cp}
	default:
		err = fmt.Errorf("fake: unexpected sessiond method %s", method)
	}
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return nil, err
	}
	return proto.Marshal(&sessiondpb.Envelope{Json: data})
}

func sessiondCall(method, machineID string) string {
	return fmt.Sprintf("sessiond:%s@%s", method, machineID)
}

func assertCalls(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("calls mismatch:\n got: %v\nwant: %v", got, want)
	}
}

func defaultMergeOptions() mergeOptions {
	return mergeOptions{RefA: "fork-a", RefB: "fork-b", Into: "merged"}
}

func TestMergeFlowSuccess(t *testing.T) {
	f := newMergeFake()
	var out bytes.Buffer

	if err := mergeFlow(context.Background(), f, defaultMergeOptions(), &out); err != nil {
		t.Fatalf("mergeFlow: %v", err)
	}

	wantCalls := []string{
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_b"),
		sessiondCall(sessiondpb.Sessiond_MergePlan_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Checkpoint_FullMethodName, "mch_a"),
		"fork:pnt_base:merged",
		sessiondCall(sessiondpb.Sessiond_Apply_FullMethodName, "mch_merged"),
		sessiondCall(sessiondpb.Sessiond_RunTests_FullMethodName, "mch_merged"),
		"capture:mch_merged",
		sessiondCall(sessiondpb.Sessiond_Seal_FullMethodName, "mch_merged"),
	}
	assertCalls(t, f.calls, wantCalls)
	if !strings.HasPrefix(f.captureName, "eden-merge-") {
		t.Fatalf("capture point name = %q", f.captureName)
	}

	var cpReq shared.SessionCheckpointRequest
	if err := json.Unmarshal(f.requests[sessiondpb.Sessiond_Checkpoint_FullMethodName], &cpReq); err != nil {
		t.Fatalf("decode checkpoint request: %v", err)
	}
	if cpReq.CheckpointID != "cp_base" {
		t.Fatalf("checkpoint request = %+v", cpReq)
	}

	var applyReq shared.SessionApplyRequest
	if err := json.Unmarshal(f.requests[sessiondpb.Sessiond_Apply_FullMethodName], &applyReq); err != nil {
		t.Fatalf("decode apply request: %v", err)
	}
	if len(applyReq.Plan.Actions) != 1 || applyReq.Plan.Actions[0].Kind != "write_file" || applyReq.Plan.Actions[0].Target != "/app/src/checkout.js" {
		t.Fatalf("apply plan = %+v", applyReq.Plan)
	}
	if applyReq.Plan.BaseCheckpointID != "cp_base" {
		t.Fatalf("apply plan base = %q", applyReq.Plan.BaseCheckpointID)
	}

	var sealReq shared.SessionSealRequest
	if err := json.Unmarshal(f.requests[sessiondpb.Sessiond_Seal_FullMethodName], &sealReq); err != nil {
		t.Fatalf("decode seal request: %v", err)
	}
	if sealReq.PointID != "pnt_merged" {
		t.Fatalf("seal pointId = %q", sealReq.PointID)
	}
	if !strings.Contains(sealReq.Why, "merge fork-a and fork-b into merged") {
		t.Fatalf("seal why = %q", sealReq.Why)
	}

	text := out.String()
	for _, want := range []string{
		"base checkpoint cp_base",
		"actions: 1",
		"forked merged as mch_merged",
		"checkpoint cp_merged",
		"commit     c_merged",
		"point      pnt_merged",
		"merged fork-a and fork-b into merged (mch_merged)",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("output missing %q:\n%s", want, text)
		}
	}
}

func TestMergeFlowDryRunDoesNotFork(t *testing.T) {
	f := newMergeFake()
	opts := defaultMergeOptions()
	opts.DryRun = true
	var out bytes.Buffer

	if err := mergeFlow(context.Background(), f, opts, &out); err != nil {
		t.Fatalf("mergeFlow dry-run: %v", err)
	}
	assertCalls(t, f.calls, []string{
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_b"),
		sessiondCall(sessiondpb.Sessiond_MergePlan_FullMethodName, "mch_a"),
	})
	if !strings.Contains(out.String(), "actions: 1") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestMergeFlowUnresolvedConflicts(t *testing.T) {
	f := newMergeFake()
	f.plan.Conflicts = []shared.Conflict{{
		ID:     "cf-file-1",
		Kind:   shared.ConflictFile,
		Target: "src/checkout.js",
	}}
	var out bytes.Buffer

	err := mergeFlow(context.Background(), f, defaultMergeOptions(), &out)
	if err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("err = %v, want conflict error", err)
	}
	assertCalls(t, f.calls, []string{
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_b"),
		sessiondCall(sessiondpb.Sessiond_MergePlan_FullMethodName, "mch_a"),
	})
	if !strings.Contains(out.String(), "cf-file-1") {
		t.Fatalf("output missing conflict id: %s", out.String())
	}
}

func TestMergeFlowResolutionsAreSent(t *testing.T) {
	f := newMergeFake()
	opts := defaultMergeOptions()
	opts.Resolutions = []shared.ConflictResolution{{ConflictID: "cf-file-1", Choice: "a"}}
	var out bytes.Buffer

	if err := mergeFlow(context.Background(), f, opts, &out); err != nil {
		t.Fatalf("mergeFlow: %v", err)
	}
	var planReq shared.MergePlanRequest
	if err := json.Unmarshal(f.requests[sessiondpb.Sessiond_MergePlan_FullMethodName], &planReq); err != nil {
		t.Fatalf("decode merge plan request: %v", err)
	}
	if planReq.ForkA != "mch_a" || planReq.ForkB != "mch_b" || len(planReq.Resolutions) != 1 || planReq.Resolutions[0].ConflictID != "cf-file-1" {
		t.Fatalf("merge plan request = %+v", planReq)
	}
}

func TestMergeFlowBaseCheckpointWithoutPoint(t *testing.T) {
	f := newMergeFake()
	f.basePoint = ""
	var out bytes.Buffer

	err := mergeFlow(context.Background(), f, defaultMergeOptions(), &out)
	if err == nil || !strings.Contains(err.Error(), "no Virtax point") {
		t.Fatalf("err = %v, want missing point error", err)
	}
	assertCalls(t, f.calls, []string{
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_b"),
		sessiondCall(sessiondpb.Sessiond_MergePlan_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Checkpoint_FullMethodName, "mch_a"),
	})
}

func TestMergeFlowCheckpointLookupError(t *testing.T) {
	f := newMergeFake()
	f.cpErr = errors.New("unavailable: checkpoint not found")
	var out bytes.Buffer

	err := mergeFlow(context.Background(), f, defaultMergeOptions(), &out)
	if err == nil || !strings.Contains(err.Error(), "checkpoint not found") {
		t.Fatalf("err = %v", err)
	}
	assertCalls(t, f.calls, []string{
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_b"),
		sessiondCall(sessiondpb.Sessiond_MergePlan_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Checkpoint_FullMethodName, "mch_a"),
	})
}

func TestMergeFlowForkError(t *testing.T) {
	f := newMergeFake()
	f.forkID = ""
	f.forkErr = errors.New("out of disk")
	var out bytes.Buffer

	err := mergeFlow(context.Background(), f, defaultMergeOptions(), &out)
	if err == nil || !strings.Contains(err.Error(), "fork from base checkpoint cp_base") || !strings.Contains(err.Error(), "out of disk") {
		t.Fatalf("err = %v", err)
	}
	assertCalls(t, f.calls, []string{
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_b"),
		sessiondCall(sessiondpb.Sessiond_MergePlan_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Checkpoint_FullMethodName, "mch_a"),
		"fork:pnt_base:merged",
	})
}

func TestMergeFlowApplyFailureKeepsFork(t *testing.T) {
	f := newMergeFake()
	f.apply = shared.SessionApplyResponse{Applied: false, Error: "write_file /app/src/checkout.js: get blob: not found"}
	var out bytes.Buffer

	err := mergeFlow(context.Background(), f, defaultMergeOptions(), &out)
	if err == nil || !strings.Contains(err.Error(), "apply failed") || !strings.Contains(err.Error(), "mch_merged") || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v", err)
	}
	assertCalls(t, f.calls, []string{
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_b"),
		sessiondCall(sessiondpb.Sessiond_MergePlan_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Checkpoint_FullMethodName, "mch_a"),
		"fork:pnt_base:merged",
		sessiondCall(sessiondpb.Sessiond_Apply_FullMethodName, "mch_merged"),
	})
}

func TestMergeFlowApplyRPCErrorKeepsFork(t *testing.T) {
	f := newMergeFake()
	f.applyErr = errors.New("output: sessiond unavailable")
	var out bytes.Buffer

	err := mergeFlow(context.Background(), f, defaultMergeOptions(), &out)
	if err == nil || !strings.Contains(err.Error(), "apply on fork mch_merged") || !strings.Contains(err.Error(), "kept for inspection") {
		t.Fatalf("err = %v", err)
	}
	assertCalls(t, f.calls, []string{
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_b"),
		sessiondCall(sessiondpb.Sessiond_MergePlan_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Checkpoint_FullMethodName, "mch_a"),
		"fork:pnt_base:merged",
		sessiondCall(sessiondpb.Sessiond_Apply_FullMethodName, "mch_merged"),
	})
}

func TestMergeFlowTestsFailedKeepsFork(t *testing.T) {
	f := newMergeFake()
	f.tests = shared.SessionRunTestsResponse{
		Status: shared.TestFailed,
		Output: "$ npm test\n1 failing\n",
	}
	var out bytes.Buffer

	err := mergeFlow(context.Background(), f, defaultMergeOptions(), &out)
	if err == nil || !strings.Contains(err.Error(), "tests failed on fork mch_merged") {
		t.Fatalf("err = %v", err)
	}
	assertCalls(t, f.calls, []string{
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_b"),
		sessiondCall(sessiondpb.Sessiond_MergePlan_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Checkpoint_FullMethodName, "mch_a"),
		"fork:pnt_base:merged",
		sessiondCall(sessiondpb.Sessiond_Apply_FullMethodName, "mch_merged"),
		sessiondCall(sessiondpb.Sessiond_RunTests_FullMethodName, "mch_merged"),
	})
	if !strings.Contains(out.String(), "1 failing") {
		t.Fatalf("output missing test output: %s", out.String())
	}
}

func TestMergeFlowSealFailureKeepsFork(t *testing.T) {
	f := newMergeFake()
	f.sealErr = errors.New("unavailable: history down")
	var out bytes.Buffer

	err := mergeFlow(context.Background(), f, defaultMergeOptions(), &out)
	if err == nil || !strings.Contains(err.Error(), "checkpoint on fork mch_merged") {
		t.Fatalf("err = %v", err)
	}
	assertCalls(t, f.calls, []string{
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_b"),
		sessiondCall(sessiondpb.Sessiond_MergePlan_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Checkpoint_FullMethodName, "mch_a"),
		"fork:pnt_base:merged",
		sessiondCall(sessiondpb.Sessiond_Apply_FullMethodName, "mch_merged"),
		sessiondCall(sessiondpb.Sessiond_RunTests_FullMethodName, "mch_merged"),
		"capture:mch_merged",
		sessiondCall(sessiondpb.Sessiond_Seal_FullMethodName, "mch_merged"),
	})
}

func TestMergeFlowSendsUntrackedChanges(t *testing.T) {
	f := newMergeFake()
	before, after := "aaa", "bbb"
	versionBefore, versionAfter := "1.0.0", "2.0.0"
	f.statuses["mch_a"] = shared.SessionStatusResponse{
		MachineID:        "mch_a",
		LastCheckpointID: ptrString("cp_a1"),
		PendingChanges: shared.ChangeSet{
			Files: []shared.FileChange{
				{Path: "src/new.js", After: &after},
				{Path: "src/checkout.js", Before: &before, After: &after},
				{Path: "src/old.js", Before: &before},
			},
			Packages:  []shared.PackageChange{{Manager: "npm", Name: "nodemailer", Before: &versionBefore, After: &versionAfter}},
			Lockfiles: []shared.LockfileChange{{Path: "package-lock.json", Before: &before, After: &after}},
			Database: shared.DatabaseChanges{
				Migrations: []shared.MigrationChange{{Path: "migrations/004_retry.sql", Hash: "h", OrderKey: "004_retry.sql"}},
				Rows:       []shared.RowChange{{Table: "orders", PK: map[string]any{"id": 1}, Op: shared.RowOpUpdate}},
			},
			Services: []shared.ServiceChange{{Name: "worker", Action: shared.ServiceAdded}},
		},
	}
	var out bytes.Buffer

	if err := mergeFlow(context.Background(), f, defaultMergeOptions(), &out); err != nil {
		t.Fatalf("mergeFlow: %v", err)
	}
	var req shared.MergePlanRequest
	if err := json.Unmarshal(f.requests[sessiondpb.Sessiond_MergePlan_FullMethodName], &req); err != nil {
		t.Fatalf("decode merge plan request: %v", err)
	}
	if req.ForkA != "mch_a" || req.ForkB != "mch_b" {
		t.Fatalf("forks = %q, %q", req.ForkA, req.ForkB)
	}
	if req.IgnoreUntracked {
		t.Fatalf("IgnoreUntracked = true, want false")
	}
	if len(req.UntrackedB) != 0 {
		t.Fatalf("UntrackedB = %+v, want empty", req.UntrackedB)
	}
	got := map[string]shared.UntrackedItem{}
	for _, item := range req.UntrackedA {
		if item.MachineID != "mch_a" {
			t.Fatalf("untracked item machine = %q", item.MachineID)
		}
		got[item.Kind+":"+item.Target] = item
	}
	want := map[string]string{
		"file:src/new.js":                    "added",
		"file:src/checkout.js":               "modified",
		"file:src/old.js":                    "deleted",
		"package:npm:nodemailer":             "1.0.0 -> 2.0.0",
		"lockfile:package-lock.json":         "modified",
		"migration:migrations/004_retry.sql": "004_retry.sql",
		"row:orders":                         "update",
		"service:worker":                     "added",
	}
	if len(req.UntrackedA) != len(want) {
		t.Fatalf("UntrackedA = %+v, want %d items", req.UntrackedA, len(want))
	}
	for key, detail := range want {
		item, ok := got[key]
		if !ok {
			t.Fatalf("missing untracked item %q in %+v", key, req.UntrackedA)
		}
		if item.Detail != detail {
			t.Fatalf("item %q detail = %q, want %q", key, item.Detail, detail)
		}
	}
}

func TestMergeFlowIgnoreUntrackedFlag(t *testing.T) {
	f := newMergeFake()
	after := "bbb"
	f.statuses["mch_b"] = shared.SessionStatusResponse{
		MachineID:        "mch_b",
		LastCheckpointID: ptrString("cp_b1"),
		PendingChanges:   shared.ChangeSet{Files: []shared.FileChange{{Path: "src/new.js", After: &after}}},
	}
	opts := defaultMergeOptions()
	opts.IgnoreUntracked = true
	var out bytes.Buffer

	if err := mergeFlow(context.Background(), f, opts, &out); err != nil {
		t.Fatalf("mergeFlow: %v", err)
	}
	var req shared.MergePlanRequest
	if err := json.Unmarshal(f.requests[sessiondpb.Sessiond_MergePlan_FullMethodName], &req); err != nil {
		t.Fatalf("decode merge plan request: %v", err)
	}
	if !req.IgnoreUntracked {
		t.Fatal("IgnoreUntracked = false, want true")
	}
	if len(req.UntrackedB) != 1 || req.UntrackedB[0].Target != "src/new.js" {
		t.Fatalf("UntrackedB = %+v", req.UntrackedB)
	}
}

func TestMergeFlowUntouchedForkUsesParentCheckpoint(t *testing.T) {
	f := newMergeFake()
	f.statuses["mch_a"] = shared.SessionStatusResponse{
		MachineID:          "mch_a",
		ParentCheckpointID: ptrString("cp_base"),
	}
	f.statuses["mch_b"] = shared.SessionStatusResponse{
		MachineID:        "mch_b",
		LastCheckpointID: ptrString("cp_b1"),
	}
	var out bytes.Buffer

	if err := mergeFlow(context.Background(), f, defaultMergeOptions(), &out); err != nil {
		t.Fatalf("mergeFlow: %v", err)
	}
	var req shared.MergePlanRequest
	if err := json.Unmarshal(f.requests[sessiondpb.Sessiond_MergePlan_FullMethodName], &req); err != nil {
		t.Fatalf("decode merge plan request: %v", err)
	}
	if req.ForkA != "cp_base" {
		t.Fatalf("ForkA = %q, want parent checkpoint cp_base", req.ForkA)
	}
	if req.ForkB != "mch_b" {
		t.Fatalf("ForkB = %q, want machine id mch_b", req.ForkB)
	}
}

func TestMergeFlowBothForksUntouchedUseParentCheckpoint(t *testing.T) {
	f := newMergeFake()
	f.statuses["mch_a"] = shared.SessionStatusResponse{
		MachineID:          "mch_a",
		ParentCheckpointID: ptrString("cp_base"),
	}
	f.statuses["mch_b"] = shared.SessionStatusResponse{
		MachineID:          "mch_b",
		ParentCheckpointID: ptrString("cp_base"),
	}
	opts := defaultMergeOptions()
	opts.DryRun = true
	var out bytes.Buffer

	if err := mergeFlow(context.Background(), f, opts, &out); err != nil {
		t.Fatalf("mergeFlow dry-run: %v", err)
	}
	var req shared.MergePlanRequest
	if err := json.Unmarshal(f.requests[sessiondpb.Sessiond_MergePlan_FullMethodName], &req); err != nil {
		t.Fatalf("decode merge plan request: %v", err)
	}
	if req.ForkA != "cp_base" || req.ForkB != "cp_base" {
		t.Fatalf("forks = %q, %q, want both cp_base", req.ForkA, req.ForkB)
	}
}

func TestMergeFlowPlanErrorEnvelope(t *testing.T) {
	f := newMergeFake()
	after := "bbb"
	f.statuses["mch_b"] = shared.SessionStatusResponse{
		MachineID:        "mch_b",
		LastCheckpointID: ptrString("cp_b1"),
		PendingChanges:   shared.ChangeSet{Files: []shared.FileChange{{Path: "src/new.js", After: &after}}},
	}
	f.planRespErr = "UNTRACKED_CHANGES: merge blocked: 1 untracked change(s) must be committed or ignored"
	f.planRespCode = shared.ErrCodeUntrackedChanges
	var out bytes.Buffer

	err := mergeFlow(context.Background(), f, defaultMergeOptions(), &out)
	if err == nil || !strings.Contains(err.Error(), "UNTRACKED_CHANGES") || !strings.Contains(err.Error(), "--ignore-untracked") {
		t.Fatalf("err = %v", err)
	}
	assertCalls(t, f.calls, []string{
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_b"),
		sessiondCall(sessiondpb.Sessiond_MergePlan_FullMethodName, "mch_a"),
	})
	if !strings.Contains(out.String(), "untracked file:src/new.js (added) on mch_b") {
		t.Fatalf("output missing untracked item: %q", out.String())
	}
}

func TestMergeFlowCheckpointEnvelopeError(t *testing.T) {
	f := newMergeFake()
	f.cpRespErr = "NOT_FOUND: checkpoint or machine not found"
	var out bytes.Buffer

	err := mergeFlow(context.Background(), f, defaultMergeOptions(), &out)
	if err == nil || !strings.Contains(err.Error(), "NOT_FOUND") {
		t.Fatalf("err = %v", err)
	}
	assertCalls(t, f.calls, []string{
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Status_FullMethodName, "mch_b"),
		sessiondCall(sessiondpb.Sessiond_MergePlan_FullMethodName, "mch_a"),
		sessiondCall(sessiondpb.Sessiond_Checkpoint_FullMethodName, "mch_a"),
	})
}

func TestForkRef(t *testing.T) {
	cases := []struct {
		name   string
		status shared.SessionStatusResponse
		want   string
	}{
		{name: "no checkpoints", status: shared.SessionStatusResponse{}, want: "mch_a"},
		{name: "own checkpoint", status: shared.SessionStatusResponse{LastCheckpointID: ptrString("cp_a1")}, want: "mch_a"},
		{name: "untouched fork", status: shared.SessionStatusResponse{ParentCheckpointID: ptrString("cp_base")}, want: "cp_base"},
		{name: "own checkpoint wins", status: shared.SessionStatusResponse{LastCheckpointID: ptrString("cp_a1"), ParentCheckpointID: ptrString("cp_base")}, want: "mch_a"},
	}
	for _, tc := range cases {
		if got := forkRef("mch_a", tc.status); got != tc.want {
			t.Fatalf("%s: forkRef = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestParseMergeArgs(t *testing.T) {
	opts, err := parseMergeArgs([]string{"fork-a", "fork-b", "--into", "merged", "--dry-run", "--ignore-untracked", "--resolve", "cf-file-1=b", "--machine=fork-c"})
	if err != nil {
		t.Fatalf("parseMergeArgs: %v", err)
	}
	if opts.RefA != "fork-a" || opts.RefB != "fork-b" || opts.Into != "merged" || !opts.DryRun || !opts.IgnoreUntracked || opts.ProxyRef != "fork-c" {
		t.Fatalf("opts = %+v", opts)
	}
	if len(opts.Resolutions) != 1 || opts.Resolutions[0].ConflictID != "cf-file-1" || opts.Resolutions[0].Choice != "b" {
		t.Fatalf("resolutions = %+v", opts.Resolutions)
	}
	if _, err := parseMergeArgs([]string{"fork-a", "fork-b"}); err == nil {
		t.Fatal("expected usage error without --into")
	}
}
