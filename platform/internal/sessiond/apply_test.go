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
	"strings"
	"sync"
	"testing"

	"github.com/cridiv/Eden/platform/internal/virtax/pb/initpb"
	"github.com/cridiv/Eden/shared"
)

type runnerCall struct {
	dir   string
	name  string
	args  []string
	stdin string
}

type fakeRunner struct {
	mu     sync.Mutex
	calls  []runnerCall
	failOn string
}

func (f *fakeRunner) Run(_ context.Context, dir, name string, args []string, stdin []byte) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, runnerCall{dir: dir, name: name, args: append([]string(nil), args...), stdin: string(stdin)})
	failOn := f.failOn
	f.mu.Unlock()
	if failOn != "" && strings.Contains(strings.Join(append([]string{name}, args...), " "), failOn) {
		return "failed output\n", os.ErrInvalid
	}
	return "ok output\n", nil
}

func (f *fakeRunner) find(name, substr string) (runnerCall, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, call := range f.calls {
		joined := call.name + " " + strings.Join(call.args, " ") + " " + call.stdin
		if call.name == name && strings.Contains(joined, substr) {
			return call, true
		}
	}
	return runnerCall{}, false
}

func TestApplyAndRunTests(t *testing.T) {
	t.Setenv("TEST_DATABASE_URL", "postgres://user:pass@localhost/db")

	newFile := []byte("export const added = true;\n")
	lockData := []byte(`{"lockfileVersion":3,"packages":{}}`)
	migrationSQL := []byte("ALTER TABLE orders ADD COLUMN retry_count INTEGER NOT NULL DEFAULT 0;\n")
	hash := func(data []byte) string {
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:])
	}
	blobs := map[string][]byte{
		hash(newFile):      newFile,
		hash(lockData):     lockData,
		hash(migrationSQL): migrationSQL,
	}

	history := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/blobs/") {
			sha := strings.TrimPrefix(r.URL.Path, "/v1/blobs/")
			data, ok := blobs[sha]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(shared.APIError{Code: shared.ErrCodeNotFound, Message: "no blob"})
				return
			}
			_, _ = w.Write(data)
			return
		}
		http.NotFound(w, r)
	}))
	defer history.Close()

	dir := t.TempDir()
	app := filepath.Join(dir, "app")
	if err := os.MkdirAll(app, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "obsolete.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(dir, "eden.yaml")
	manifestYAML := "files:\n  - " + filepath.ToSlash(app) + "\n" +
		"database:\n  postgres: {url_env: TEST_DATABASE_URL}\n" +
		"services:\n  - {name: api, start: \"echo api\", port: 8000}\n" +
		"test: \"echo tests-ok\"\n"
	if err := os.WriteFile(manifestPath, []byte(manifestYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	stateDir := filepath.Join(dir, "state")
	cfgJSON := string(mustJSON(t, Config{Manifest: manifestPath, History: history.URL, StateDir: stateDir}))

	runner := &fakeRunner{}
	srv := NewServer()
	srv.runner = runner
	if _, err := srv.Configure(context.Background(), &initpb.ConfigureRequest{
		Config:  cfgJSON,
		Machine: "mch_test",
		Why:     initpb.Why_WHY_STARTED,
	}); err != nil {
		t.Fatalf("Configure: %v", err)
	}

	plan := shared.MergePlan{
		BaseCheckpointID: "cp_base",
		Actions: []shared.MergeAction{
			{Kind: "write_file", Target: "src/new.js", Value: map[string]any{"sha256": hash(newFile), "executable": false}},
			{Kind: "delete_file", Target: "obsolete.txt"},
			{Kind: "write_lockfile", Target: "package-lock.json", Value: map[string]any{"sha256": hash(lockData)}},
			{Kind: "install_package", Target: "npm:nodemailer", Value: map[string]any{"version": "6.9.15"}},
			{Kind: "install_package", Target: "npm:left-pad", Value: map[string]any{"removed": true}},
			{Kind: "apply_row", Target: "orders", Value: shared.RowChange{
				Table: "orders",
				PK:    map[string]any{"id": 1},
				Op:    shared.RowOpUpdate,
				After: map[string]any{"id": 1, "status": "paid"},
			}},
			{Kind: "add_service", Target: "worker", Value: shared.ServiceSpec{Name: "worker", Start: "echo worker"}},
		},
		MigrationsInOrder: []shared.MigrationChange{{Path: "migrations/004_retry.sql", Hash: hash(migrationSQL), OrderKey: "004_retry.sql"}},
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
	if len(resp.MigrationsApplied) != 1 || resp.MigrationsApplied[0] != "migrations/004_retry.sql" {
		t.Fatalf("migrations applied = %v", resp.MigrationsApplied)
	}
	if !containsString(resp.RestartedServices, "api") || !containsString(resp.RestartedServices, "worker") {
		t.Fatalf("restarted services = %v", resp.RestartedServices)
	}

	data, err := os.ReadFile(filepath.Join(app, "src", "new.js"))
	if err != nil || string(data) != string(newFile) {
		t.Fatalf("write_file result = %q, err=%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(app, "obsolete.txt")); !os.IsNotExist(err) {
		t.Fatalf("delete_file did not remove obsolete.txt: %v", err)
	}
	data, err = os.ReadFile(filepath.Join(app, "package-lock.json"))
	if err != nil || string(data) != string(lockData) {
		t.Fatalf("write_lockfile result = %q, err=%v", data, err)
	}
	if call, ok := runner.find("npm", "nodemailer@6.9.15"); !ok {
		t.Fatalf("npm install not run; calls=%+v", runner.calls)
	} else if filepath.ToSlash(call.dir) != filepath.ToSlash(app) {
		t.Fatalf("npm dir = %q, want %q", call.dir, app)
	}
	if call, ok := runner.find("npm", "uninstall --no-save --no-package-lock left-pad"); !ok {
		t.Fatalf("npm uninstall not run; calls=%+v", runner.calls)
	} else if filepath.ToSlash(call.dir) != filepath.ToSlash(app) {
		t.Fatalf("npm uninstall dir = %q, want %q", call.dir, app)
	}
	if call, ok := runner.find("psql", "ALTER TABLE orders"); !ok {
		t.Fatalf("migration psql not run; calls=%+v", runner.calls)
	} else if !strings.Contains(call.stdin, "BEGIN;") || !strings.Contains(call.stdin, "COMMIT;") {
		t.Fatalf("migration stdin = %q", call.stdin)
	}
	if call, ok := runner.find("psql", `UPDATE "orders" SET "status" = 'paid' WHERE "id" = 1`); !ok {
		t.Fatalf("row psql not run; calls=%+v", runner.calls)
	} else if !strings.Contains(call.stdin, "BEGIN;") || !strings.Contains(call.stdin, "COMMIT;") {
		t.Fatalf("row stdin = %q", call.stdin)
	}
	srv.services.StopAll()

	// RunTests uses the manifest test command when no commands are given.
	testReq, _ := encodeEnvelope(shared.SessionRunTestsRequest{})
	testEnv, err := srv.RunTests(context.Background(), testReq)
	if err != nil {
		t.Fatalf("RunTests: %v", err)
	}
	var testResp shared.SessionRunTestsResponse
	if err := json.Unmarshal(testEnv.GetJson(), &testResp); err != nil {
		t.Fatal(err)
	}
	if testResp.Status != shared.TestPassed || !strings.Contains(testResp.Output, "$ echo tests-ok") {
		t.Fatalf("RunTests response = %+v", testResp)
	}
	st, _ := loadState(stateDir)
	if st.LastTests != shared.TestPassed {
		t.Fatalf("state last tests = %q", st.LastTests)
	}

	// A failing command records failed.
	runner.failOn = "npm test"
	failReq, _ := encodeEnvelope(shared.SessionRunTestsRequest{Commands: []string{"npm test"}})
	failEnv, err := srv.RunTests(context.Background(), failReq)
	if err != nil {
		t.Fatalf("RunTests fail: %v", err)
	}
	var failResp shared.SessionRunTestsResponse
	if err := json.Unmarshal(failEnv.GetJson(), &failResp); err != nil {
		t.Fatal(err)
	}
	if failResp.Status != shared.TestFailed {
		t.Fatalf("failing RunTests status = %q", failResp.Status)
	}
	st, _ = loadState(stateDir)
	if st.LastTests != shared.TestFailed {
		t.Fatalf("state last tests after fail = %q", st.LastTests)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
