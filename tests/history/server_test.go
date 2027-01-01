package history_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cridiv/Eden/history"
	"github.com/cridiv/Eden/shared"
)

func newTestServer(t *testing.T, dataDir string, resolver history.IdentityResolver, opts ...history.ServerOption) (*history.Server, *history.DB) {
	t.Helper()
	db, err := history.OpenDB(filepath.Join(dataDir, "eden.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	blobs, err := history.NewBlobStore(filepath.Join(dataDir, "blobs"), db)
	if err != nil {
		_ = db.Close()
		t.Fatalf("NewBlobStore: %v", err)
	}
	srv, err := history.NewServer(db, blobs, resolver, opts...)
	if err != nil {
		_ = db.Close()
		t.Fatalf("NewServer: %v", err)
	}
	return srv, db
}

func doRequest(t *testing.T, srv http.Handler, method, target, remoteAddr string, body []byte, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req := httptest.NewRequest(method, target, r)
	req.RemoteAddr = remoteAddr
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return b
}

func decodeAPIError(t *testing.T, rec *httptest.ResponseRecorder) shared.APIError {
	t.Helper()
	var apiErr shared.APIError
	if err := json.Unmarshal(rec.Body.Bytes(), &apiErr); err != nil {
		t.Fatalf("decode APIError from %q: %v", rec.Body.String(), err)
	}
	return apiErr
}

func TestServerHealthz(t *testing.T) {
	resolver := history.NewStaticResolver(nil)
	srv, db := newTestServer(t, t.TempDir(), resolver)
	defer db.Close()

	// Unmapped IP should still be allowed on /healthz.
	rec := doRequest(t, srv, http.MethodGet, "/healthz", "10.0.0.250:1234", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode /healthz: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("expected status=ok, got %+v", body)
	}
}

func TestServerBlobUploadDownload(t *testing.T) {
	resolver := history.NewStaticResolver(map[string]string{
		"10.0.0.1": "vm-base",
	})
	srv, db := newTestServer(t, t.TempDir(), resolver)
	defer db.Close()

	content := []byte("export function checkout(order) { return order.total; }\n")
	wantHash := history.ComputeSHA256(content)

	// Upload blob.
	rec := doRequest(t, srv, http.MethodPost, "/v1/blobs", "10.0.0.1:4000", content, "application/octet-stream")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /v1/blobs status=%d body=%s", rec.Code, rec.Body.String())
	}
	var putResp shared.PutBlobResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &putResp); err != nil {
		t.Fatalf("decode PutBlobResponse: %v", err)
	}
	if putResp.SHA256 != wantHash || putResp.Size != int64(len(content)) {
		t.Fatalf("unexpected PutBlobResponse: %+v", putResp)
	}

	// Verified upload with matching hash succeeds.
	req := httptest.NewRequest(http.MethodPost, "/v1/blobs", bytes.NewReader(content))
	req.RemoteAddr = "10.0.0.1:4001"
	req.Header.Set("X-Expected-SHA256", wantHash)
	vrec := httptest.NewRecorder()
	srv.ServeHTTP(vrec, req)
	if vrec.Code != http.StatusOK {
		t.Fatalf("verified POST /v1/blobs status=%d body=%s", vrec.Code, vrec.Body.String())
	}

	// Verified upload with mismatched hash fails with 400 INVALID_REQUEST.
	badReq := httptest.NewRequest(http.MethodPost, "/v1/blobs", bytes.NewReader(content))
	badReq.RemoteAddr = "10.0.0.1:4002"
	badReq.Header.Set("X-Expected-SHA256", strings.Repeat("a", 64))
	badRec := httptest.NewRecorder()
	srv.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("mismatched POST /v1/blobs status=%d body=%s", badRec.Code, badRec.Body.String())
	}
	if err := decodeAPIError(t, badRec); err.Code != shared.ErrCodeInvalidRequest {
		t.Fatalf("expected INVALID_REQUEST, got %+v", err)
	}

	// Download blob.
	getRec := doRequest(t, srv, http.MethodGet, "/v1/blobs/"+wantHash, "10.0.0.1:4003", nil, "")
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/blobs status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	if gotCT := getRec.Header().Get("Content-Type"); gotCT != "application/octet-stream" {
		t.Fatalf("expected application/octet-stream, got %q", gotCT)
	}
	if !bytes.Equal(getRec.Body.Bytes(), content) {
		t.Fatalf("downloaded blob mismatch: got %q, want %q", getRec.Body.Bytes(), content)
	}

	// Missing blob returns 404 NOT_FOUND.
	missRec := doRequest(t, srv, http.MethodGet, "/v1/blobs/"+strings.Repeat("0", 64), "10.0.0.1:4004", nil, "")
	if missRec.Code != http.StatusNotFound {
		t.Fatalf("missing GET /v1/blobs status=%d body=%s", missRec.Code, missRec.Body.String())
	}
	if err := decodeAPIError(t, missRec); err.Code != shared.ErrCodeNotFound {
		t.Fatalf("expected NOT_FOUND, got %+v", err)
	}

	// Malformed hash returns 400 INVALID_REQUEST.
	invalidRec := doRequest(t, srv, http.MethodGet, "/v1/blobs/not-a-hash", "10.0.0.1:4005", nil, "")
	if invalidRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid GET /v1/blobs status=%d body=%s", invalidRec.Code, invalidRec.Body.String())
	}
	if err := decodeAPIError(t, invalidRec); err.Code != shared.ErrCodeInvalidRequest {
		t.Fatalf("expected INVALID_REQUEST, got %+v", err)
	}
}

func TestServerCommitCheckpointLineagePersistence(t *testing.T) {
	dataDir := t.TempDir()
	resolver := history.NewStaticResolver(map[string]string{
		"10.0.0.1": "vm-base",
		"10.0.0.2": "vm-agent-a",
	})
	base := loadFixture(t, "base.json")
	forkA := loadFixture(t, "fork-a.json")

	srv, db := newTestServer(t, dataDir, resolver)

	// Upload base blob, commit, and checkpoint.
	baseBlob := []byte(base.Blobs["9f2a000000000000000000000000000000000000000000000000000000000001"])
	if rec := doRequest(t, srv, http.MethodPost, "/v1/blobs", "10.0.0.1:5000", baseBlob, "application/octet-stream"); rec.Code != http.StatusOK {
		t.Fatalf("POST base blob status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doRequest(t, srv, http.MethodPost, "/v1/commits", "10.0.0.1:5001", mustJSON(t, shared.CreateCommitRequest{Commit: base.Commits[0]}), "application/json"); rec.Code != http.StatusCreated {
		t.Fatalf("POST base commit status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doRequest(t, srv, http.MethodPost, "/v1/checkpoints", "10.0.0.1:5002", mustJSON(t, shared.CreateCheckpointRequest{Checkpoint: base.Checkpoints[0]}), "application/json"); rec.Code != http.StatusCreated {
		t.Fatalf("POST base checkpoint status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Fork A records lineage, commit, and checkpoint.
	parentCP := base.Checkpoints[0].ID
	if rec := doRequest(t, srv, http.MethodPost, "/v1/lineage", "10.0.0.2:6000", mustJSON(t, shared.RecordLineageRequest{
		MachineID:          "vm-agent-a",
		ParentCheckpointID: &parentCP,
	}), "application/json"); rec.Code != http.StatusCreated {
		t.Fatalf("POST fork-a lineage status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doRequest(t, srv, http.MethodPost, "/v1/commits", "10.0.0.2:6001", mustJSON(t, shared.CreateCommitRequest{Commit: forkA.Commits[0]}), "application/json"); rec.Code != http.StatusCreated {
		t.Fatalf("POST fork-a commit status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doRequest(t, srv, http.MethodPost, "/v1/checkpoints", "10.0.0.2:6002", mustJSON(t, shared.CreateCheckpointRequest{Checkpoint: forkA.Checkpoints[0]}), "application/json"); rec.Code != http.StatusCreated {
		t.Fatalf("POST fork-a checkpoint status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Close and reopen to verify persistence across restarts.
	if err := db.Close(); err != nil {
		t.Fatalf("db.Close: %v", err)
	}
	srv, db = newTestServer(t, dataDir, resolver)
	defer db.Close()

	// GET /v1/lineage/vm-agent-a
	linRec := doRequest(t, srv, http.MethodGet, "/v1/lineage/vm-agent-a", "10.0.0.2:7000", nil, "")
	if linRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/lineage/vm-agent-a status=%d body=%s", linRec.Code, linRec.Body.String())
	}
	var lin shared.LineageResponse
	if err := json.Unmarshal(linRec.Body.Bytes(), &lin); err != nil {
		t.Fatalf("decode LineageResponse: %v", err)
	}
	if lin.MachineID != "vm-agent-a" || lin.ParentCheckpointID == nil || *lin.ParentCheckpointID != parentCP || len(lin.Checkpoints) != 1 || lin.Checkpoints[0].ID != "cp-a" {
		t.Fatalf("unexpected lineage: %+v", lin)
	}

	// GET /v1/commits?machineId=... and ?machine=...
	for _, query := range []string{"/v1/commits?machineId=vm-agent-a", "/v1/commits?machine=vm-agent-a"} {
		rec := doRequest(t, srv, http.MethodGet, query, "10.0.0.2:7001", nil, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status=%d body=%s", query, rec.Code, rec.Body.String())
		}
		var out struct {
			Commits []shared.Commit `json:"commits"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode commits from %s: %v", query, err)
		}
		if len(out.Commits) != 1 || out.Commits[0].ID != "c2" {
			t.Fatalf("unexpected commits from %s: %+v", query, out.Commits)
		}
	}

	// GET /v1/commits/c2
	cRec := doRequest(t, srv, http.MethodGet, "/v1/commits/c2", "10.0.0.2:7002", nil, "")
	if cRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/commits/c2 status=%d body=%s", cRec.Code, cRec.Body.String())
	}
	var gotCommit shared.Commit
	if err := json.Unmarshal(cRec.Body.Bytes(), &gotCommit); err != nil {
		t.Fatalf("decode commit: %v", err)
	}
	if !reflect.DeepEqual(gotCommit.Changes, forkA.Commits[0].Changes) {
		t.Fatalf("commit changes mismatch: got=%+v want=%+v", gotCommit.Changes, forkA.Commits[0].Changes)
	}

	// GET /v1/checkpoints/cp-a
	cpRec := doRequest(t, srv, http.MethodGet, "/v1/checkpoints/cp-a", "10.0.0.2:7003", nil, "")
	if cpRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/checkpoints/cp-a status=%d body=%s", cpRec.Code, cpRec.Body.String())
	}
	var gotCP shared.Checkpoint
	if err := json.Unmarshal(cpRec.Body.Bytes(), &gotCP); err != nil {
		t.Fatalf("decode checkpoint: %v", err)
	}
	if gotCP.ID != "cp-a" || gotCP.PointID != "pt-a" || !gotCP.Complete {
		t.Fatalf("unexpected checkpoint: %+v", gotCP)
	}

	// GET /v1/events
	evRec := doRequest(t, srv, http.MethodGet, "/v1/events", "10.0.0.2:7004", nil, "")
	if evRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/events status=%d body=%s", evRec.Code, evRec.Body.String())
	}
	var evOut struct {
		Events []history.Event `json:"events"`
	}
	if err := json.Unmarshal(evRec.Body.Bytes(), &evOut); err != nil {
		t.Fatalf("decode events: %v", err)
	}
	if len(evOut.Events) != 5 {
		t.Fatalf("expected 5 events (2 commits, 2 checkpoints, 1 lineage), got %d", len(evOut.Events))
	}
}

func TestServerRejectsSpoofedMachineID(t *testing.T) {
	resolver := history.NewStaticResolver(map[string]string{
		"10.0.0.1": "vm-base",
		"10.0.0.2": "vm-agent-a",
	})
	base := loadFixture(t, "base.json")
	srv, db := newTestServer(t, t.TempDir(), resolver)
	defer db.Close()

	// Fork A (10.0.0.2) tries to post a commit pretending to be vm-base.
	cRec := doRequest(t, srv, http.MethodPost, "/v1/commits", "10.0.0.2:4000", mustJSON(t, shared.CreateCommitRequest{Commit: base.Commits[0]}), "application/json")
	if cRec.Code != http.StatusForbidden {
		t.Fatalf("spoofed commit status=%d body=%s", cRec.Code, cRec.Body.String())
	}
	if apiErr := decodeAPIError(t, cRec); apiErr.Code != shared.ErrCodeIdentityMismatch {
		t.Fatalf("expected IDENTITY_MISMATCH, got %+v", apiErr)
	}

	// Fork A tries to post a checkpoint pretending to be vm-base.
	cpRec := doRequest(t, srv, http.MethodPost, "/v1/checkpoints", "10.0.0.2:4001", mustJSON(t, shared.CreateCheckpointRequest{Checkpoint: base.Checkpoints[0]}), "application/json")
	if cpRec.Code != http.StatusForbidden {
		t.Fatalf("spoofed checkpoint status=%d body=%s", cpRec.Code, cpRec.Body.String())
	}
	if apiErr := decodeAPIError(t, cpRec); apiErr.Code != shared.ErrCodeIdentityMismatch {
		t.Fatalf("expected IDENTITY_MISMATCH, got %+v", apiErr)
	}

	// Fork A tries to record lineage pretending to be vm-base.
	lRec := doRequest(t, srv, http.MethodPost, "/v1/lineage", "10.0.0.2:4002", mustJSON(t, shared.RecordLineageRequest{MachineID: "vm-base"}), "application/json")
	if lRec.Code != http.StatusForbidden {
		t.Fatalf("spoofed lineage status=%d body=%s", lRec.Code, lRec.Body.String())
	}
	if apiErr := decodeAPIError(t, lRec); apiErr.Code != shared.ErrCodeIdentityMismatch {
		t.Fatalf("expected IDENTITY_MISMATCH, got %+v", apiErr)
	}

	// Unknown IP cannot upload blobs or commits.
	uBlob := doRequest(t, srv, http.MethodPost, "/v1/blobs", "10.0.0.99:4003", []byte("secret"), "application/octet-stream")
	if uBlob.Code != http.StatusUnauthorized {
		t.Fatalf("unknown IP blob status=%d body=%s", uBlob.Code, uBlob.Body.String())
	}
	uCommit := doRequest(t, srv, http.MethodPost, "/v1/commits", "10.0.0.99:4004", mustJSON(t, shared.CreateCommitRequest{Commit: base.Commits[0]}), "application/json")
	if uCommit.Code != http.StatusUnauthorized {
		t.Fatalf("unknown IP commit status=%d body=%s", uCommit.Code, uCommit.Body.String())
	}

	// Verify DB remained untouched.
	if commits, err := db.ListCommitsByMachine(context.Background(), "vm-base"); err != nil || len(commits) != 0 {
		t.Fatalf("expected 0 commits for vm-base, got %d (err=%v)", len(commits), err)
	}
}

func TestServerDiffAndMergePlanHooks(t *testing.T) {
	resolver := history.NewStaticResolver(map[string]string{
		"10.0.0.1": "vm-base",
	})

	// Without hooks -> 501 NOT_IMPLEMENTED.
	srvUnwired, db1 := newTestServer(t, t.TempDir(), resolver)
	defer db1.Close()

	dRec := doRequest(t, srvUnwired, http.MethodPost, "/v1/diff", "10.0.0.1:4000", mustJSON(t, shared.DiffRequest{A: "cp-a", B: "cp-b"}), "application/json")
	if dRec.Code != http.StatusNotImplemented {
		t.Fatalf("unwired /v1/diff status=%d body=%s", dRec.Code, dRec.Body.String())
	}
	mRec := doRequest(t, srvUnwired, http.MethodPost, "/v1/merge/plan", "10.0.0.1:4001", mustJSON(t, shared.MergePlanRequest{ForkA: "vm-a", ForkB: "vm-b"}), "application/json")
	if mRec.Code != http.StatusNotImplemented {
		t.Fatalf("unwired /v1/merge/plan status=%d body=%s", mRec.Code, mRec.Body.String())
	}

	// With hooks -> 200 on success and 409 Conflict on UNRELATED_MACHINES.
	srvWired, db2 := newTestServer(t, t.TempDir(), resolver,
		history.WithDiffFunc(func(_ context.Context, req shared.DiffRequest) (shared.DiffResponse, error) {
			return shared.DiffResponse{BaseCheckpointID: "cp-base"}, nil
		}),
		history.WithMergePlanFunc(func(_ context.Context, req shared.MergePlanRequest) (shared.MergePlan, error) {
			if req.ForkA == "unrelated" {
				return shared.MergePlan{}, shared.APIError{
					Code:    shared.ErrCodeUnrelatedMachines,
					Message: "no common base checkpoint",
				}
			}
			return shared.MergePlan{BaseCheckpointID: "cp-base", ForkA: req.ForkA, ForkB: req.ForkB}, nil
		}),
	)
	defer db2.Close()

	dOK := doRequest(t, srvWired, http.MethodPost, "/v1/diff", "10.0.0.1:4002", mustJSON(t, shared.DiffRequest{A: "cp-a", B: "cp-b"}), "application/json")
	if dOK.Code != http.StatusOK {
		t.Fatalf("wired /v1/diff status=%d body=%s", dOK.Code, dOK.Body.String())
	}

	mOK := doRequest(t, srvWired, http.MethodPost, "/v1/merge/plan", "10.0.0.1:4003", mustJSON(t, shared.MergePlanRequest{ForkA: "vm-a", ForkB: "vm-b"}), "application/json")
	if mOK.Code != http.StatusOK {
		t.Fatalf("wired /v1/merge/plan status=%d body=%s", mOK.Code, mOK.Body.String())
	}

	mConflict := doRequest(t, srvWired, http.MethodPost, "/v1/merge/plan", "10.0.0.1:4004", mustJSON(t, shared.MergePlanRequest{ForkA: "unrelated", ForkB: "vm-b"}), "application/json")
	if mConflict.Code != http.StatusConflict {
		t.Fatalf("unrelated /v1/merge/plan status=%d body=%s", mConflict.Code, mConflict.Body.String())
	}
	if apiErr := decodeAPIError(t, mConflict); apiErr.Code != shared.ErrCodeUnrelatedMachines {
		t.Fatalf("expected UNRELATED_MACHINES, got %+v", apiErr)
	}
}
