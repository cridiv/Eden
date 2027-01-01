package sessiond

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	initpb "github.com/cridiv/Eden/platform/internal/virtax/pb/initpb"
	"github.com/cridiv/Eden/shared"
)

func TestConfigureSetsConfigEnv(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "eden.yaml")
	manifestYAML := "files:\n  - " + filepath.ToSlash(dir) + "\n"
	if err := os.WriteFile(manifestPath, []byte(manifestYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	stateDir := filepath.Join(dir, "state")
	rawCfg, err := json.Marshal(Config{
		Manifest: manifestPath,
		History:  "http://127.0.0.1:1",
		StateDir: stateDir,
		Env:      map[string]string{"EDEN_TEST_DB_URL": "postgres://user:pass@127.0.0.1/db"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDEN_TEST_DB_URL", "")

	srv := NewServer()
	if _, err := srv.Configure(context.Background(), &initpb.ConfigureRequest{
		Config:  string(rawCfg),
		Machine: "mch_env",
		Why:     initpb.Why_WHY_STARTED,
	}); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if got := os.Getenv("EDEN_TEST_DB_URL"); got != "postgres://user:pass@127.0.0.1/db" {
		t.Fatalf("EDEN_TEST_DB_URL = %q, want config env value", got)
	}
}

func TestHookResolvesParentCheckpointCommit(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "eden.yaml")
	manifestYAML := "files:\n  - " + filepath.ToSlash(dir) + "\n"
	if err := os.WriteFile(manifestPath, []byte(manifestYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	history := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/checkpoints/cp_parent":
			_ = json.NewEncoder(w).Encode(shared.Checkpoint{
				ID:        "cp_parent",
				CommitID:  "c_parent",
				MachineID: "mch_base",
				PointID:   "pnt_parent",
				Complete:  true,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/lineage":
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer history.Close()

	stateDir := filepath.Join(dir, "state")
	if err := saveState(stateDir, State{
		MachineID:        "mch_fork",
		LastCommitID:     "c_stale_previous_commit",
		LastCheckpointID: "cp_parent",
	}); err != nil {
		t.Fatal(err)
	}
	rawCfg, err := json.Marshal(Config{Manifest: manifestPath, History: history.URL, StateDir: stateDir})
	if err != nil {
		t.Fatal(err)
	}

	srv := NewServer()
	if _, err := srv.Configure(context.Background(), &initpb.ConfigureRequest{
		Config:  string(rawCfg),
		Machine: "mch_fork",
		Why:     initpb.Why_WHY_STARTED,
	}); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if _, err := srv.Hook(context.Background(), &initpb.HookRequest{Moment: initpb.Hook_HOOK_AFTER_START_FROM_POINT}); err != nil {
		t.Fatalf("Hook: %v", err)
	}

	st, err := loadState(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if st.ParentCheckpointID == nil || *st.ParentCheckpointID != "cp_parent" {
		t.Fatalf("parent checkpoint = %v", st.ParentCheckpointID)
	}
	if st.LastCheckpointID != "" {
		t.Fatalf("last checkpoint = %q, want empty on fork", st.LastCheckpointID)
	}
	if st.LastCommitID != "c_parent" {
		t.Fatalf("last commit = %q, want parent checkpoint commit c_parent", st.LastCommitID)
	}
}

func TestConfigureAndStatusResolveEmptyMachineIDFromHistory(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "eden.yaml")
	manifestYAML := "files:\n  - " + filepath.ToSlash(dir) + "\n"
	if err := os.WriteFile(manifestPath, []byte(manifestYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	history := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v1/lineage" {
			_ = json.NewEncoder(w).Encode(shared.LineageResponse{MachineID: "mch_from_whois"})
			return
		}
		http.NotFound(w, r)
	}))
	defer history.Close()

	stateDir := filepath.Join(dir, "state")
	rawCfg, err := json.Marshal(Config{Manifest: manifestPath, History: history.URL, StateDir: stateDir})
	if err != nil {
		t.Fatal(err)
	}

	srv := NewServer()
	if _, err := srv.Configure(context.Background(), &initpb.ConfigureRequest{
		Config:  string(rawCfg),
		Machine: "",
		Why:     initpb.Why_WHY_STARTED,
	}); err != nil {
		t.Fatalf("Configure: %v", err)
	}

	st, err := loadState(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if st.MachineID != "mch_from_whois" {
		t.Fatalf("state.MachineID = %q, want mch_from_whois", st.MachineID)
	}

	env, err := srv.Status(context.Background(), nil)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	var statusResp shared.SessionStatusResponse
	if err := json.Unmarshal(env.GetJson(), &statusResp); err != nil {
		t.Fatalf("decode Status: %v", err)
	}
	if statusResp.MachineID != "mch_from_whois" {
		t.Fatalf("Status.MachineID = %q, want mch_from_whois", statusResp.MachineID)
	}

	// Explicit machine ID on a subsequent Configure (e.g. fork) must still overwrite it.
	if _, err := srv.Configure(context.Background(), &initpb.ConfigureRequest{
		Config:  string(rawCfg),
		Machine: "mch_fork",
		Why:     initpb.Why_WHY_CONFIG_CHANGED,
	}); err != nil {
		t.Fatalf("Configure fork: %v", err)
	}
	st, err = loadState(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if st.MachineID != "mch_fork" {
		t.Fatalf("state.MachineID after fork Configure = %q, want mch_fork", st.MachineID)
	}
}

func TestConfigureHookAndStatus(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "app")
	if err := os.MkdirAll(filepath.Join(app, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "src", "a.js"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(dir, "eden.yaml")
	manifestYAML := "files:\n  - " + filepath.ToSlash(app) + "\n"
	if err := os.WriteFile(manifestPath, []byte(manifestYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	stateDir := filepath.Join(dir, "state")
	rawCfg, err := json.Marshal(Config{Manifest: manifestPath, History: "http://127.0.0.1:1", StateDir: stateDir})
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}
	cfgJSON := string(rawCfg)
	srv := NewServer()

	if _, err := srv.Configure(context.Background(), &initpb.ConfigureRequest{
		Config:  cfgJSON,
		Machine: "mch_base",
		Why:     initpb.Why_WHY_STARTED,
	}); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	st, err := loadState(stateDir)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if st.MachineID != "mch_base" {
		t.Fatalf("machine id = %q, want mch_base", st.MachineID)
	}

	if _, err := srv.Hook(context.Background(), &initpb.HookRequest{Moment: initpb.Hook_HOOK_BEFORE_CAPTURE}); err != nil {
		t.Fatalf("Hook before-capture: %v", err)
	}
	st, _ = loadState(stateDir)
	if st.LastHook != "before-capture" {
		t.Fatalf("last hook = %q, want before-capture", st.LastHook)
	}
	if st.Pending == nil || !st.Pending.Sealed {
		t.Fatalf("before-capture did not seal pending changes")
	}
	if st.LastCheckpointID == "" {
		t.Fatalf("before-capture did not record a checkpoint id on disk")
	}
	if len(st.Baseline.Files) == 0 {
		t.Fatalf("before-capture did not advance the baseline")
	}
	baseCheckpointID := st.LastCheckpointID

	// A fork configures with its new machine id, then after-start-from-point
	// turns the inherited checkpoint into its parent.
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

	env, err := srv.Status(context.Background(), nil)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	var status shared.SessionStatusResponse
	if err := json.Unmarshal(env.GetJson(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.MachineID != "mch_fork" {
		t.Fatalf("status machine id = %q, want mch_fork", status.MachineID)
	}
	if status.ParentCheckpointID == nil || *status.ParentCheckpointID != baseCheckpointID {
		t.Fatalf("parent checkpoint = %v, want %s", status.ParentCheckpointID, baseCheckpointID)
	}
	if status.LastCheckpointID != nil {
		t.Fatalf("last checkpoint = %v, want nil on a fresh fork", *status.LastCheckpointID)
	}
}

// TestBeforeCaptureFullHookTiming measures the complete wall-clock duration of
// Virtax's before-capture hook (manifest parse, tracked tree walk, SHA-256 file
// hashing, npm lockfile parsing, migration detection, local blob staging, and
// atomic state persistence) across 50 consecutive captures so we report honest
// full-hook latency rather than only the Postgres WAL bookmark.
func TestBeforeCaptureFullHookTiming(t *testing.T) {
	dir := t.TempDir()
	appDir := filepath.Join(dir, "app")
	for _, sub := range []string{"src", "migrations"} {
		if err := os.MkdirAll(filepath.Join(appDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	manifestPath := filepath.Join(appDir, "eden.yaml")
	manifestYAML := fmt.Sprintf(
		"files:\n  - %s\nservices:\n  - {name: api, start: \"npm start\", port: 8000}\n  - {name: worker, start: \"npm run worker\"}\ntest: \"npm test\"\n",
		filepath.ToSlash(appDir),
	)
	if err := os.WriteFile(manifestPath, []byte(manifestYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "package.json"), []byte(`{"name":"eden-demo-app","version":"1.0.0","dependencies":{"express":"4.19.2","pg":"8.12.0"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// Realistic package-lock.json with 25 entries.
	lockEntries := `{"name":"eden-demo-app","version":"1.0.0","lockfileVersion":3,"packages":{"":{"name":"eden-demo-app","version":"1.0.0"}`
	for i := 0; i < 25; i++ {
		lockEntries += fmt.Sprintf(`,"node_modules/pkg-%02d":{"version":"1.%d.0"}`, i, i)
	}
	lockEntries += `}}`
	if err := os.WriteFile(filepath.Join(appDir, "package-lock.json"), []byte(lockEntries), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 4; i++ {
		mig := filepath.Join(appDir, "migrations", fmt.Sprintf("00%d_step.sql", i))
		if err := os.WriteFile(mig, []byte(fmt.Sprintf("ALTER TABLE orders ADD COLUMN col_%d INT DEFAULT 0;\n", i)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"server.js", "worker.js", "db.js", "checkout.js"} {
		body := fmt.Sprintf("// %s\nmodule.exports = { ok: true };\n", name)
		if err := os.WriteFile(filepath.Join(appDir, "src", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	stateDir := filepath.Join(dir, "state")
	rawCfg, err := json.Marshal(Config{
		Manifest: manifestPath,
		History:  "http://127.0.0.1:1",
		StateDir: stateDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	srv := NewServer()
	if _, err := srv.Configure(context.Background(), &initpb.ConfigureRequest{
		Config:  string(rawCfg),
		Machine: "mch_bench",
		Why:     initpb.Why_WHY_STARTED,
	}); err != nil {
		t.Fatalf("Configure: %v", err)
	}

	const runs = 50
	durations := make([]time.Duration, 0, runs)
	checkoutPath := filepath.Join(appDir, "src", "checkout.js")

	for i := 0; i < runs; i++ {
		updated := fmt.Sprintf("// revision %d\nfunction checkout(order) { return { total: order.total, rev: %d }; }\nmodule.exports = { checkout };\n", i, i)
		if err := os.WriteFile(checkoutPath, []byte(updated), 0o644); err != nil {
			t.Fatal(err)
		}

		t0 := time.Now()
		ans, err := srv.Hook(context.Background(), &initpb.HookRequest{Moment: initpb.Hook_HOOK_BEFORE_CAPTURE})
		elapsed := time.Since(t0)
		if err != nil || !ans.GetDone() {
			t.Fatalf("run %d: before-capture failed: ans=%+v err=%v", i, ans, err)
		}
		if elapsed >= 5*time.Second {
			t.Fatalf("run %d: before-capture took %v, exceeding Virtax 5s hook budget", i, elapsed)
		}
		durations = append(durations, elapsed)
	}

	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	p50 := durations[len(durations)/2]
	p95 := durations[(len(durations)*95)/100]
	maxD := durations[len(durations)-1]
	t.Logf("FULL before-capture hook (%d runs, file walk + SHA-256 + lockfile + migrations + blob staging + state persist): p50=%.2fms p95=%.2fms max=%.2fms (budget=5000ms)",
		runs,
		float64(p50.Microseconds())/1000.0,
		float64(p95.Microseconds())/1000.0,
		float64(maxD.Microseconds())/1000.0,
	)
}
