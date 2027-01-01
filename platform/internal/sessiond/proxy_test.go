package sessiond

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cridiv/Eden/shared"
)

func TestCheckpointProxy(t *testing.T) {
	wantCP := shared.Checkpoint{
		ID:        "cp_base",
		CommitID:  "c_base",
		MachineID: "mch_base",
		PointID:   "pnt_base",
		Complete:  true,
	}
	var gotPath string

	history := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.URL.Path != "/v1/checkpoints/cp_base" {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(shared.APIError{Code: shared.ErrCodeNotFound, Message: "checkpoint not found"})
			return
		}
		_ = json.NewEncoder(w).Encode(wantCP)
	}))
	defer history.Close()

	srv := NewServer()
	srv.cfg.History = history.URL

	reqEnv, err := encodeEnvelope(shared.SessionCheckpointRequest{CheckpointID: "cp_base"})
	if err != nil {
		t.Fatal(err)
	}
	respEnv, err := srv.Checkpoint(context.Background(), reqEnv)
	if err != nil {
		t.Fatalf("Checkpoint: %v", err)
	}
	var resp shared.SessionCheckpointResponse
	if err := json.Unmarshal(respEnv.GetJson(), &resp); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/checkpoints/cp_base" {
		t.Fatalf("history path = %q", gotPath)
	}
	if resp.Checkpoint.ID != wantCP.ID || resp.Checkpoint.PointID != wantCP.PointID || resp.Checkpoint.MachineID != wantCP.MachineID {
		t.Fatalf("checkpoint = %+v", resp.Checkpoint)
	}

	// A missing checkpoint ID is rejected before calling history.
	emptyEnv, _ := encodeEnvelope(shared.SessionCheckpointRequest{})
	if _, err := srv.Checkpoint(context.Background(), emptyEnv); err == nil {
		t.Fatal("expected error for empty checkpointId")
	}
}

func TestDiffAndMergePlanProxy(t *testing.T) {
	wantDiff := shared.DiffResponse{BaseCheckpointID: "cp-base"}
	wantPlan := shared.MergePlan{
		BaseCheckpointID:  "cp-base",
		ForkA:             "mch_a",
		ForkB:             "mch_b",
		ServicesToRestart: []string{"api"},
	}

	history := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/diff":
			var req shared.DiffRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(wantDiff)
		case "/v1/merge/plan":
			var req shared.MergePlanRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(wantPlan)
		default:
			http.NotFound(w, r)
		}
	}))
	defer history.Close()

	srv := NewServer()
	srv.cfg.History = history.URL

	diffReq, _ := encodeEnvelope(shared.DiffRequest{A: "mch_a", B: "mch_b"})
	diffEnv, err := srv.Diff(context.Background(), diffReq)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	var diffResp shared.SessionDiffResponse
	if err := json.Unmarshal(diffEnv.GetJson(), &diffResp); err != nil {
		t.Fatal(err)
	}
	if diffResp.Error != "" || diffResp.Diff.BaseCheckpointID != wantDiff.BaseCheckpointID {
		t.Fatalf("diff = %+v", diffResp)
	}

	planReq, _ := encodeEnvelope(shared.MergePlanRequest{ForkA: "mch_a", ForkB: "mch_b"})
	planEnv, err := srv.MergePlan(context.Background(), planReq)
	if err != nil {
		t.Fatalf("MergePlan: %v", err)
	}
	var planResp shared.SessionMergePlanResponse
	if err := json.Unmarshal(planEnv.GetJson(), &planResp); err != nil {
		t.Fatal(err)
	}
	if planResp.Error != "" || planResp.Plan.BaseCheckpointID != "cp-base" || len(planResp.Plan.ServicesToRestart) != 1 {
		t.Fatalf("plan = %+v", planResp)
	}
}

func TestProxyReturnsHistoryErrorsInEnvelope(t *testing.T) {
	history := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(shared.APIError{
			Code:    shared.ErrCodeUntrackedChanges,
			Message: "merge blocked: 1 untracked change(s) must be committed or ignored",
		})
	}))
	defer history.Close()

	srv := NewServer()
	srv.cfg.History = history.URL

	planReq, _ := encodeEnvelope(shared.MergePlanRequest{ForkA: "mch_a", ForkB: "mch_b"})
	planEnv, err := srv.MergePlan(context.Background(), planReq)
	if err != nil {
		t.Fatalf("MergePlan should return an envelope, not a gRPC error: %v", err)
	}
	var planResp shared.SessionMergePlanResponse
	if err := json.Unmarshal(planEnv.GetJson(), &planResp); err != nil {
		t.Fatal(err)
	}
	if planResp.Code != shared.ErrCodeUntrackedChanges || !strings.Contains(planResp.Error, "UNTRACKED_CHANGES") {
		t.Fatalf("plan error = %+v", planResp)
	}

	diffReq, _ := encodeEnvelope(shared.DiffRequest{A: "mch_a", B: "mch_b"})
	diffEnv, err := srv.Diff(context.Background(), diffReq)
	if err != nil {
		t.Fatalf("Diff should return an envelope, not a gRPC error: %v", err)
	}
	var diffResp shared.SessionDiffResponse
	if err := json.Unmarshal(diffEnv.GetJson(), &diffResp); err != nil {
		t.Fatal(err)
	}
	if diffResp.Code != shared.ErrCodeUntrackedChanges || diffResp.Error == "" {
		t.Fatalf("diff error = %+v", diffResp)
	}

	cpReq, _ := encodeEnvelope(shared.SessionCheckpointRequest{CheckpointID: "cp_missing"})
	cpEnv, err := srv.Checkpoint(context.Background(), cpReq)
	if err != nil {
		t.Fatalf("Checkpoint should return an envelope, not a gRPC error: %v", err)
	}
	var cpResp shared.SessionCheckpointResponse
	if err := json.Unmarshal(cpEnv.GetJson(), &cpResp); err != nil {
		t.Fatal(err)
	}
	if cpResp.Code != shared.ErrCodeUntrackedChanges || cpResp.Error == "" {
		t.Fatalf("checkpoint error = %+v", cpResp)
	}
}
