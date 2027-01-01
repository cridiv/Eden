package history

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/cridiv/Eden/shared"
)

const defaultMaxBlobBytes = 32 << 20 // 32 MiB

// Server exposes the Eden history service over HTTP.
// It sits in front of DB, BlobStore, and IdentityResolver, enforcing source-IP caller authentication
// on all /v1/ endpoints.
type Server struct {
	db           *DB
	blobs        *BlobStore
	resolver     IdentityResolver
	mux          *http.ServeMux
	diffFn       func(context.Context, shared.DiffRequest) (shared.DiffResponse, error)
	mergePlanFn  func(context.Context, shared.MergePlanRequest) (shared.MergePlan, error)
	maxBlobBytes int64
}

// ServerOption configures optional Server behavior.
type ServerOption func(*Server)

// WithDiffFunc wires the diff engine handler for POST /v1/diff.
func WithDiffFunc(fn func(context.Context, shared.DiffRequest) (shared.DiffResponse, error)) ServerOption {
	return func(s *Server) {
		s.diffFn = fn
	}
}

// WithMergePlanFunc wires the merge planner handler for POST /v1/merge/plan.
func WithMergePlanFunc(fn func(context.Context, shared.MergePlanRequest) (shared.MergePlan, error)) ServerOption {
	return func(s *Server) {
		s.mergePlanFn = fn
	}
}

// WithMaxBlobBytes sets the maximum accepted size in bytes for POST /v1/blobs.
func WithMaxBlobBytes(n int64) ServerOption {
	return func(s *Server) {
		if n > 0 {
			s.maxBlobBytes = n
		}
	}
}

// NewServer constructs an HTTP Server wired to db, blobs, and resolver.
func NewServer(db *DB, blobs *BlobStore, resolver IdentityResolver, opts ...ServerOption) (*Server, error) {
	if db == nil {
		return nil, errors.New("history db is required")
	}
	if blobs == nil {
		return nil, errors.New("blob store is required")
	}
	if resolver == nil {
		return nil, errors.New("identity resolver is required")
	}

	s := &Server{
		db:           db,
		blobs:        blobs,
		resolver:     resolver,
		mux:          http.NewServeMux(),
		maxBlobBytes: defaultMaxBlobBytes,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}

	s.routes()
	return s, nil
}

// ServeHTTP dispatches incoming HTTP requests to the history service mux.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)

	s.mux.HandleFunc("POST /v1/blobs", s.handlePutBlob)
	s.mux.HandleFunc("GET /v1/blobs/{sha256}", s.handleGetBlob)

	s.mux.HandleFunc("POST /v1/commits", s.handleCreateCommit)
	s.mux.HandleFunc("GET /v1/commits", s.handleListCommits)
	s.mux.HandleFunc("GET /v1/commits/{id}", s.handleGetCommit)

	s.mux.HandleFunc("POST /v1/checkpoints", s.handleCreateCheckpoint)
	s.mux.HandleFunc("GET /v1/checkpoints/{id}", s.handleGetCheckpoint)

	s.mux.HandleFunc("POST /v1/lineage", s.handleRecordLineage)
	s.mux.HandleFunc("GET /v1/lineage/{machineId}", s.handleGetLineage)

	s.mux.HandleFunc("GET /v1/events", s.handleListEvents)

	s.mux.HandleFunc("POST /v1/diff", s.handleDiff)
	s.mux.HandleFunc("POST /v1/merge/plan", s.handleMergePlan)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if err := s.db.Ping(r.Context()); err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, "UNHEALTHY", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handlePutBlob(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authenticate(w, r, ""); !ok {
		return
	}
	defer r.Body.Close()

	data, err := io.ReadAll(io.LimitReader(r.Body, s.maxBlobBytes+1))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, shared.ErrCodeInvalidRequest, fmt.Sprintf("read blob body: %v", err))
		return
	}
	if int64(len(data)) > s.maxBlobBytes {
		writeAPIError(w, http.StatusRequestEntityTooLarge, shared.ErrCodeInvalidRequest, fmt.Sprintf("blob exceeds max size of %d bytes", s.maxBlobBytes))
		return
	}

	expected := strings.TrimSpace(r.Header.Get("X-Expected-SHA256"))
	var meta BlobMeta
	if expected != "" {
		meta, err = s.blobs.PutVerified(r.Context(), expected, data)
	} else {
		meta, err = s.blobs.Put(r.Context(), data)
	}
	if err != nil {
		if errors.Is(err, ErrInvalidHash) || errors.Is(err, ErrHashMismatch) {
			writeAPIError(w, http.StatusBadRequest, shared.ErrCodeInvalidRequest, err.Error())
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, shared.PutBlobResponse{
		SHA256: meta.SHA256,
		Size:   meta.Size,
	})
}

func (s *Server) handleGetBlob(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authenticate(w, r, ""); !ok {
		return
	}
	sha := r.PathValue("sha256")
	data, err := s.blobs.Get(r.Context(), sha)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidHash):
			writeAPIError(w, http.StatusBadRequest, shared.ErrCodeInvalidRequest, err.Error())
		case errors.Is(err, ErrNotFound):
			writeAPIError(w, http.StatusNotFound, shared.ErrCodeNotFound, "blob not found")
		case errors.Is(err, ErrHashMismatch):
			writeAPIError(w, http.StatusInternalServerError, "INTEGRITY_ERROR", err.Error())
		default:
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		}
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleCreateCommit(w http.ResponseWriter, r *http.Request) {
	var req shared.CreateCommitRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	callerID, ok := s.authenticate(w, r, req.Commit.MachineID)
	if !ok {
		return
	}
	if req.Commit.MachineID == "" {
		req.Commit.MachineID = callerID
	}

	if err := s.db.SaveCommit(r.Context(), req.Commit); err != nil {
		writeAPIError(w, http.StatusBadRequest, shared.ErrCodeInvalidRequest, err.Error())
		return
	}
	_, _ = s.db.AppendEvent(r.Context(), callerID, "commit.saved", map[string]string{
		"commitId": req.Commit.ID,
	})
	writeJSON(w, http.StatusCreated, map[string]any{"commit": req.Commit})
}

func (s *Server) handleListCommits(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authenticate(w, r, ""); !ok {
		return
	}
	machineID := strings.TrimSpace(r.URL.Query().Get("machineId"))
	if machineID == "" {
		machineID = strings.TrimSpace(r.URL.Query().Get("machine"))
	}
	if machineID == "" {
		writeAPIError(w, http.StatusBadRequest, shared.ErrCodeInvalidRequest, "machineId query parameter is required")
		return
	}

	commits, err := s.db.ListCommitsByMachine(r.Context(), machineID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	if commits == nil {
		commits = []shared.Commit{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"commits": commits})
}

func (s *Server) handleGetCommit(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authenticate(w, r, ""); !ok {
		return
	}
	c, err := s.db.GetCommit(r.Context(), r.PathValue("id"))
	if errors.Is(err, ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, shared.ErrCodeNotFound, "commit not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleCreateCheckpoint(w http.ResponseWriter, r *http.Request) {
	var req shared.CreateCheckpointRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	callerID, ok := s.authenticate(w, r, req.Checkpoint.MachineID)
	if !ok {
		return
	}
	if req.Checkpoint.MachineID == "" {
		req.Checkpoint.MachineID = callerID
	}

	if req.Checkpoint.ParentCheckpointID != nil {
		if err := s.db.RecordMachine(r.Context(), Machine{
			ID:                 callerID,
			ParentCheckpointID: req.Checkpoint.ParentCheckpointID,
			CreatedAt:          req.Checkpoint.CreatedAt,
		}); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
			return
		}
	}

	if err := s.db.SaveCheckpoint(r.Context(), req.Checkpoint); err != nil {
		writeAPIError(w, http.StatusBadRequest, shared.ErrCodeInvalidRequest, err.Error())
		return
	}
	_, _ = s.db.AppendEvent(r.Context(), callerID, "checkpoint.saved", map[string]any{
		"checkpointId": req.Checkpoint.ID,
		"commitId":     req.Checkpoint.CommitID,
		"pointId":      req.Checkpoint.PointID,
		"complete":     req.Checkpoint.Complete,
	})
	writeJSON(w, http.StatusCreated, map[string]any{"checkpoint": req.Checkpoint})
}

func (s *Server) handleGetCheckpoint(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authenticate(w, r, ""); !ok {
		return
	}
	cp, err := s.db.GetCheckpoint(r.Context(), r.PathValue("id"))
	if errors.Is(err, ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, shared.ErrCodeNotFound, "checkpoint not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cp)
}

func (s *Server) handleRecordLineage(w http.ResponseWriter, r *http.Request) {
	var req shared.RecordLineageRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	callerID, ok := s.authenticate(w, r, req.MachineID)
	if !ok {
		return
	}
	if req.MachineID == "" {
		req.MachineID = callerID
	}

	if err := s.db.RecordMachine(r.Context(), Machine{
		ID:                 callerID,
		ParentCheckpointID: req.ParentCheckpointID,
	}); err != nil {
		writeAPIError(w, http.StatusBadRequest, shared.ErrCodeInvalidRequest, err.Error())
		return
	}
	_, _ = s.db.AppendEvent(r.Context(), callerID, "lineage.recorded", map[string]any{
		"machineId":          callerID,
		"parentCheckpointId": req.ParentCheckpointID,
	})

	cps, err := s.db.ListCheckpointsByMachine(r.Context(), callerID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	if cps == nil {
		cps = []shared.Checkpoint{}
	}
	writeJSON(w, http.StatusCreated, shared.LineageResponse{
		MachineID:          callerID,
		ParentCheckpointID: req.ParentCheckpointID,
		Checkpoints:        cps,
	})
}

func (s *Server) handleGetLineage(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authenticate(w, r, ""); !ok {
		return
	}
	machineID := r.PathValue("machineId")
	m, err := s.db.GetMachine(r.Context(), machineID)
	if errors.Is(err, ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, shared.ErrCodeNotFound, "machine not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	cps, err := s.db.ListCheckpointsByMachine(r.Context(), machineID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	if cps == nil {
		cps = []shared.Checkpoint{}
	}
	writeJSON(w, http.StatusOK, shared.LineageResponse{
		MachineID:          m.ID,
		ParentCheckpointID: m.ParentCheckpointID,
		Checkpoints:        cps,
	})
}

func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authenticate(w, r, ""); !ok {
		return
	}
	var afterSeq int64
	if raw := strings.TrimSpace(r.URL.Query().Get("after")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			writeAPIError(w, http.StatusBadRequest, shared.ErrCodeInvalidRequest, "after must be a non-negative integer")
			return
		}
		afterSeq = n
	}
	limit := 100
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeAPIError(w, http.StatusBadRequest, shared.ErrCodeInvalidRequest, "limit must be a positive integer")
			return
		}
		limit = n
	}
	events, err := s.db.ListEvents(r.Context(), afterSeq, limit)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	if events == nil {
		events = []Event{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authenticate(w, r, ""); !ok {
		return
	}
	if s.diffFn == nil {
		writeAPIError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "diff engine not wired yet")
		return
	}
	var req shared.DiffRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	resp, err := s.diffFn(r.Context(), req)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleMergePlan(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authenticate(w, r, ""); !ok {
		return
	}
	if s.mergePlanFn == nil {
		writeAPIError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "merge planner not wired yet")
		return
	}
	var req shared.MergePlanRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	plan, err := s.mergePlanFn(r.Context(), req)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) authenticate(w http.ResponseWriter, r *http.Request, claimedMachineID string) (string, bool) {
	callerID, err := VerifyCaller(r.Context(), s.resolver, r.RemoteAddr, claimedMachineID)
	if err != nil {
		switch {
		case errors.Is(err, ErrIdentityMismatch):
			writeAPIError(w, http.StatusForbidden, shared.ErrCodeIdentityMismatch, err.Error())
		case errors.Is(err, ErrUnknownCaller):
			writeAPIError(w, http.StatusUnauthorized, shared.ErrCodeIdentityMismatch, err.Error())
		default:
			writeAPIError(w, http.StatusServiceUnavailable, "RESOLVER_UNAVAILABLE", err.Error())
		}
		return "", false
	}
	return callerID, true
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, out any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(out); err != nil {
		writeAPIError(w, http.StatusBadRequest, shared.ErrCodeInvalidRequest, fmt.Sprintf("decode request JSON: %v", err))
		return false
	}
	return true
}

func writeDomainError(w http.ResponseWriter, err error) {
	var apiErr shared.APIError
	if errors.As(err, &apiErr) {
		status := http.StatusInternalServerError
		switch apiErr.Code {
		case shared.ErrCodeUnrelatedMachines, shared.ErrCodeIncompleteCheckpoint, shared.ErrCodeUntrackedChanges:
			status = http.StatusConflict
		case shared.ErrCodeNotFound:
			status = http.StatusNotFound
		case shared.ErrCodeInvalidRequest:
			status = http.StatusBadRequest
		}
		writeJSON(w, status, apiErr)
		return
	}
	if errors.Is(err, ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, shared.ErrCodeNotFound, err.Error())
		return
	}
	writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, shared.APIError{
		Code:    code,
		Message: message,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
