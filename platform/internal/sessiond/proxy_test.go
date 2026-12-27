package sessiond

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"eden/shared"
)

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
	var diffResp shared.DiffResponse
	if err := json.Unmarshal(diffEnv.GetJson(), &diffResp); err != nil {
		t.Fatal(err)
	}
	if diffResp.BaseCheckpointID != wantDiff.BaseCheckpointID {
		t.Fatalf("diff = %+v", diffResp)
	}

	planReq, _ := encodeEnvelope(shared.MergePlanRequest{ForkA: "mch_a", ForkB: "mch_b"})
	planEnv, err := srv.MergePlan(context.Background(), planReq)
	if err != nil {
		t.Fatalf("MergePlan: %v", err)
	}
	var plan shared.MergePlan
	if err := json.Unmarshal(planEnv.GetJson(), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.BaseCheckpointID != "cp-base" || len(plan.ServicesToRestart) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
}
