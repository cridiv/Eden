package sessiond

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	initpb "github.com/cridiv/Eden/platform/internal/virtax/pb/initpb"
	"github.com/cridiv/Eden/shared"
)

func TestSealUploadsToHistory(t *testing.T) {
	var mu sync.Mutex
	blobs := map[string][]byte{}
	var commits []shared.Commit
	var checkpoints []shared.Checkpoint

	historyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/blobs":
			data, _ := io.ReadAll(r.Body)
			sum := sha256.Sum256(data)
			hash := hex.EncodeToString(sum[:])
			blobs[hash] = data
			_ = json.NewEncoder(w).Encode(shared.PutBlobResponse{SHA256: hash, Size: int64(len(data))})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/commits":
			var req shared.CreateCommitRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			commits = append(commits, req.Commit)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && r.URL.Path == "/v1/checkpoints":
			var req shared.CreateCheckpointRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			checkpoints = append(checkpoints, req.Checkpoint)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/lineage/"):
			_ = json.NewEncoder(w).Encode(shared.LineageResponse{MachineID: "mch_test", Checkpoints: checkpoints})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/commits":
			_ = json.NewEncoder(w).Encode(map[string]any{"commits": commits})
		default:
			http.NotFound(w, r)
		}
	}))
	defer historyServer.Close()

	dir := t.TempDir()
	app := filepath.Join(dir, "app")
	if err := os.MkdirAll(filepath.Join(app, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := []byte("export function checkout(order) {\n  return charge(order.total);\n}\n")
	if err := os.WriteFile(filepath.Join(app, "src", "checkout.js"), content, 0o644); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(dir, "eden.yaml")
	manifestYAML := "files:\n  - " + filepath.ToSlash(app) + "\n"
	if err := os.WriteFile(manifestPath, []byte(manifestYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	stateDir := filepath.Join(dir, "state")
	rawCfg, err := json.Marshal(Config{Manifest: manifestPath, History: historyServer.URL, StateDir: stateDir})
	if err != nil {
		t.Fatal(err)
	}
	cfgJSON := string(rawCfg)

	srv := NewServer()
	if _, err := srv.Configure(context.Background(), &initpb.ConfigureRequest{
		Config:  cfgJSON,
		Machine: "mch_test",
		Why:     initpb.Why_WHY_STARTED,
	}); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	hookAns, err := srv.Hook(context.Background(), &initpb.HookRequest{Moment: initpb.Hook_HOOK_BEFORE_CAPTURE})
	if err != nil {
		t.Fatalf("Hook before-capture: %v", err)
	}
	if !hookAns.GetDone() {
		t.Fatalf("before-capture did not seal")
	}

	sealEnv, err := encodeEnvelope(shared.SessionSealRequest{PointID: "pnt_1", Why: "base"})
	if err != nil {
		t.Fatal(err)
	}
	respEnv, err := srv.Seal(context.Background(), sealEnv)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	var sealResp shared.SessionSealResponse
	if err := json.Unmarshal(respEnv.GetJson(), &sealResp); err != nil {
		t.Fatalf("decode seal response: %v", err)
	}
	if !sealResp.Checkpoint.Complete || sealResp.Checkpoint.PointID != "pnt_1" || sealResp.Checkpoint.MachineID != "mch_test" {
		t.Fatalf("checkpoint = %+v", sealResp.Checkpoint)
	}

	mu.Lock()
	if len(commits) != 1 || len(checkpoints) != 1 {
		t.Fatalf("uploads: commits=%d checkpoints=%d", len(commits), len(checkpoints))
	}
	commit := commits[0]
	cp := checkpoints[0]
	sum := sha256.Sum256(content)
	hash := hex.EncodeToString(sum[:])
	if _, ok := blobs[hash]; !ok {
		t.Fatalf("blob %s not uploaded to history", hash)
	}
	mu.Unlock()

	if commit.Why != "base" || commit.MachineID != "mch_test" {
		t.Fatalf("commit = %+v", commit)
	}
	if len(commit.Changes.Files) != 1 || commit.Changes.Files[0].After == nil || *commit.Changes.Files[0].After != hash {
		t.Fatalf("commit files = %+v", commit.Changes.Files)
	}
	if cp.CommitID != commit.ID {
		t.Fatalf("checkpoint commitId = %q, want %q", cp.CommitID, commit.ID)
	}

	st, err := loadState(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Pending != nil {
		t.Fatalf("pending should be cleared after Seal")
	}
	if st.LastCheckpointID != cp.ID || st.LastCommitID != commit.ID {
		t.Fatalf("state ids not advanced: %+v", st)
	}
	if len(st.Baseline.Files) == 0 {
		t.Fatalf("baseline was not updated")
	}

	// A second Seal without a new capture creates an incomplete checkpoint
	// and does not advance the baseline or last checkpoint.
	secondEnv, _ := encodeEnvelope(shared.SessionSealRequest{PointID: "pnt_2"})
	secondRespEnv, err := srv.Seal(context.Background(), secondEnv)
	if err != nil {
		t.Fatalf("second Seal: %v", err)
	}
	var secondResp shared.SessionSealResponse
	if err := json.Unmarshal(secondRespEnv.GetJson(), &secondResp); err != nil {
		t.Fatalf("decode second seal: %v", err)
	}
	if secondResp.Checkpoint.Complete || secondResp.Checkpoint.PointID != "pnt_2" {
		t.Fatalf("second checkpoint = %+v, want incomplete pnt_2", secondResp.Checkpoint)
	}
	stAfterIncomplete, err := loadState(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if stAfterIncomplete.LastCheckpointID != cp.ID {
		t.Fatalf("incomplete seal advanced last checkpoint to %q", stAfterIncomplete.LastCheckpointID)
	}

	// History reads back the uploaded checkpoints.
	histEnv, _ := encodeEnvelope(shared.SessionHistoryRequest{MachineID: "mch_test"})
	histResp, err := srv.History(context.Background(), histEnv)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	var hist shared.SessionHistoryResponse
	if err := json.Unmarshal(histResp.GetJson(), &hist); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	if len(hist.Checkpoints) != 2 || hist.Checkpoints[0].ID != cp.ID || hist.Checkpoints[1].Complete {
		t.Fatalf("history checkpoints = %+v", hist.Checkpoints)
	}
	if len(hist.Commits) == 0 || hist.Commits[0].ID != commit.ID || hist.Commits[0].Why != "base" {
		t.Fatalf("history commits = %+v", hist.Commits)
	}

	// A fork inherits the sealed baseline from the point snapshot, so only the
	// fork's own edit is captured.
	if _, err := srv.Configure(context.Background(), &initpb.ConfigureRequest{
		Config:  cfgJSON,
		Machine: "mch_fork",
		Why:     initpb.Why_WHY_STARTED,
	}); err != nil {
		t.Fatalf("Configure fork: %v", err)
	}
	if _, err := srv.Hook(context.Background(), &initpb.HookRequest{Moment: initpb.Hook_HOOK_AFTER_START_FROM_POINT}); err != nil {
		t.Fatalf("Hook after-start-from-point: %v", err)
	}
	if err := os.WriteFile(filepath.Join(app, "src", "checkout.js"), []byte("export const changed = true;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Hook(context.Background(), &initpb.HookRequest{Moment: initpb.Hook_HOOK_BEFORE_CAPTURE}); err != nil {
		t.Fatalf("Hook fork before-capture: %v", err)
	}
	srv.mu.Lock()
	forkPending := srv.state.Pending
	parent := srv.state.ParentCheckpointID
	srv.mu.Unlock()
	if parent == nil || *parent != cp.ID {
		t.Fatalf("fork parent checkpoint = %v, want %s", parent, cp.ID)
	}
	if forkPending == nil || !forkPending.Sealed {
		t.Fatalf("fork before-capture did not seal")
	}
	if len(forkPending.Changes.Files) != 1 || forkPending.Changes.Files[0].Path != "src/checkout.js" {
		t.Fatalf("fork changes files = %+v, want only src/checkout.js", forkPending.Changes.Files)
	}
	if len(forkPending.Changes.Packages) != 0 || len(forkPending.Changes.Lockfiles) != 0 ||
		len(forkPending.Changes.Database.Migrations) != 0 || len(forkPending.Changes.Services) != 0 {
		t.Fatalf("fork should only report the edited file: %+v", forkPending.Changes)
	}
}
