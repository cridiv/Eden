package sessiond

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/cridiv/Eden/platform/internal/virtax/pb/initpb"
	"github.com/cridiv/Eden/shared"
)

func TestApplyReloadsManifestForServiceRestart(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "app")
	if err := os.MkdirAll(app, 0o755); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(app, "eden.yaml")
	initialManifest := "files:\n  - " + filepath.ToSlash(app) + "\n" +
		"services:\n  - {name: api, start: \"echo api-base\", port: 8000}\n" +
		"test: \"echo tests-ok\"\n"
	if err := os.WriteFile(manifestPath, []byte(initialManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	updatedManifest := []byte("files:\n  - " + filepath.ToSlash(app) + "\n" +
		"services:\n  - {name: api, start: \"echo api-updated\", port: 8000}\n" +
		"test: \"echo tests-ok\"\n")
	sum := sha256.Sum256(updatedManifest)
	hash := hex.EncodeToString(sum[:])

	history := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/blobs/") {
			if strings.TrimPrefix(r.URL.Path, "/v1/blobs/") == hash {
				_, _ = w.Write(updatedManifest)
				return
			}
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(shared.APIError{Code: shared.ErrCodeNotFound, Message: "no blob"})
			return
		}
		http.NotFound(w, r)
	}))
	defer history.Close()

	cfgJSON := string(mustJSON(t, Config{
		Manifest: manifestPath,
		History:  history.URL,
		StateDir: filepath.Join(dir, "state"),
	}))
	srv := NewServer()
	srv.runner = &fakeRunner{}
	if _, err := srv.Configure(context.Background(), &initpb.ConfigureRequest{
		Config:  cfgJSON,
		Machine: "mch_test",
		Why:     initpb.Why_WHY_STARTED,
	}); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	defer srv.services.StopAll()

	plan := shared.MergePlan{
		BaseCheckpointID: "cp_base",
		Actions: []shared.MergeAction{
			{Kind: "write_file", Target: "eden.yaml", Value: map[string]any{"sha256": hash, "executable": false}},
			{Kind: "restart_service", Target: "api"},
		},
		ServicesToRestart: []string{"api"},
	}
	reqEnv, err := encodeEnvelope(shared.SessionApplyRequest{Plan: plan})
	if err != nil {
		t.Fatal(err)
	}
	respEnv, err := srv.Apply(context.Background(), reqEnv)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	var resp shared.SessionApplyResponse
	if err := json.Unmarshal(respEnv.GetJson(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Applied || resp.Error != "" {
		t.Fatalf("apply response = %+v", resp)
	}

	if _, err := os.Stat(manifestPath); err != nil {
		t.Fatalf("manifest not rewritten in workdir: %v", err)
	}
	srv.services.mu.Lock()
	svc := srv.services.services["api"]
	start := ""
	if svc != nil {
		start = svc.spec.Start
	}
	srv.services.mu.Unlock()
	if start != "echo api-updated" {
		t.Fatalf("restarted api spec = %q, want %q", start, "echo api-updated")
	}
}

func TestServiceStopKillsChildProcess(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("this process-group check uses Linux /proc")
	}

	dir := t.TempDir()
	pidFile := filepath.Join(dir, "child.pid")
	manager := newServiceManager(filepath.Join(dir, "state"), dir)
	defer manager.StopAll()

	command := "sleep 60 & echo $! > " + pidFile + "; wait"
	if err := manager.Start(shared.ServiceSpec{Name: "worker", Start: command}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	var pid string
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(pidFile)
		if err == nil && strings.TrimSpace(string(raw)) != "" {
			pid = strings.TrimSpace(string(raw))
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if pid == "" {
		t.Fatal("service child did not write its pid")
	}

	if err := manager.Stop("worker"); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	// Wait briefly for init (PID 1) to reap the killed child process on Linux.
	stopDeadline := time.Now().Add(2 * time.Second)
	var lastStat []byte
	for {
		stat, err := os.ReadFile("/proc/" + pid + "/stat")
		if os.IsNotExist(err) {
			return
		}
		if err != nil {
			t.Fatalf("inspect child process after stop: %v", err)
		}
		fields := strings.Fields(string(stat))
		if len(fields) >= 3 && fields[2] == "Z" {
			return
		}
		lastStat = stat
		if time.Now().After(stopDeadline) {
			t.Fatalf("child process still running after stop: stat=%q", lastStat)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
