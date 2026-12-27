package sessiond

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	initpb "eden/platform/internal/virtax/pb/initpb"
	"eden/shared"
)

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
	rawCfg, err := json.Marshal(Config{Manifest: manifestPath, History: "http://169.254.169.254", StateDir: stateDir})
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
