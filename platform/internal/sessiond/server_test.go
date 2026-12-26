package sessiond

import (
	"context"
	"encoding/json"
	"testing"

	initpb "eden/platform/internal/virtax/pb/initpb"
	"eden/shared"
)

func TestConfigureHookAndStatus(t *testing.T) {
	dir := t.TempDir()
	rawCfg, err := json.Marshal(Config{Manifest: "/app/eden.yaml", History: "http://169.254.169.254", StateDir: dir})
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
	st, err := loadState(dir)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if st.MachineID != "mch_base" {
		t.Fatalf("machine id = %q, want mch_base", st.MachineID)
	}

	// Simulate the base checkpoint left on disk by a captured point.
	srv.mu.Lock()
	srv.state.LastCheckpointID = "cp-base"
	st = srv.state
	srv.mu.Unlock()
	if err := saveState(dir, st); err != nil {
		t.Fatalf("saveState: %v", err)
	}

	if _, err := srv.Hook(context.Background(), &initpb.HookRequest{Moment: initpb.Hook_HOOK_BEFORE_CAPTURE}); err != nil {
		t.Fatalf("Hook before-capture: %v", err)
	}
	st, _ = loadState(dir)
	if st.LastHook != "before-capture" {
		t.Fatalf("last hook = %q, want before-capture", st.LastHook)
	}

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
	if status.ParentCheckpointID == nil || *status.ParentCheckpointID != "cp-base" {
		t.Fatalf("parent checkpoint = %v, want cp-base", status.ParentCheckpointID)
	}
	if status.LastCheckpointID != nil {
		t.Fatalf("last checkpoint = %v, want nil on a fresh fork", *status.LastCheckpointID)
	}
}
