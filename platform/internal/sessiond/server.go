// Package sessiond implements the virtax-sessiond guest service.
//
// One gRPC server answers Virtax's virtax.init.Guest calls (Configure, Hook)
// and eden's eden.sessiond.Sessiond calls on the Unix socket init passes as
// the program's last argument.
package sessiond

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/cridiv/Eden/platform/internal/capture"
	sessiondpb "github.com/cridiv/Eden/platform/internal/sessiond/pb"
	initpb "github.com/cridiv/Eden/platform/internal/virtax/pb/initpb"
	"github.com/cridiv/Eden/shared"
)

// Server implements virtax.init.Guest and eden.sessiond.Sessiond.
type Server struct {
	initpb.UnimplementedGuestServer
	sessiondpb.UnimplementedSessiondServer

	mu         sync.Mutex
	cfg        Config
	state      State
	stateDir   string
	configured bool
	runner     processRunner
	services   *serviceManager
	pg         pgCapturer
	pgStarter  func(ctx context.Context, dsn, dir string) (pgCapturer, error)
}

// NewServer returns a Server with default configuration.
func NewServer() *Server {
	cfg := defaultConfig()
	return &Server{cfg: cfg, stateDir: cfg.StateDir, runner: osRunner{}, pgStarter: defaultPGStarter}
}

// Run starts the guest service on the socket path passed as the last argument.
func Run(args []string) error {
	socketPath := ""
	if len(args) > 0 {
		socketPath = args[len(args)-1]
	}
	if socketPath == "" {
		return errors.New("virtax-sessiond: missing socket path argument")
	}

	lis, err := net.Listen("unix", socketPath)
	if err != nil {
		return fmt.Errorf("virtax-sessiond: listen %s: %w", socketPath, err)
	}

	grpcServer := grpc.NewServer()
	srv := NewServer()
	defer func() {
		srv.mu.Lock()
		srv.closePGLocked()
		srv.mu.Unlock()
	}()
	initpb.RegisterGuestServer(grpcServer, srv)
	sessiondpb.RegisterSessiondServer(grpcServer, srv)

	log.Printf("virtax-sessiond listening on %s", socketPath)
	return grpcServer.Serve(lis)
}

// Configure is called by Virtax init once the service starts and whenever its
// config changes. It receives the machine's id and the service config JSON.
func (s *Server) Configure(ctx context.Context, req *initpb.ConfigureRequest) (*initpb.ConfigureAnswer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg, err := parseConfig(req.GetConfig())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "configure: %v", err)
	}
	for key, value := range cfg.Env {
		if strings.TrimSpace(key) != "" {
			if err := os.Setenv(key, value); err != nil {
				log.Printf("configure: setenv %s: %v", key, err)
			}
		}
	}
	st, err := loadState(cfg.StateDir)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "configure: %v", err)
	}
	if req.GetMachine() != "" {
		st.MachineID = req.GetMachine()
	}
	if err := saveState(cfg.StateDir, st); err != nil {
		return nil, status.Errorf(codes.Internal, "configure: %v", err)
	}

	s.cfg = cfg
	s.stateDir = cfg.StateDir
	s.state = st
	s.configured = true
	s.ensureMachineIDLocked(ctx)

	workdir := ""
	manifest, manifestErr := capture.LoadManifest(cfg.Manifest)
	if manifestErr == nil {
		workdir = manifestWorkdir(manifest)
	}
	if s.services == nil {
		s.services = newServiceManager(cfg.StateDir, workdir)
	}
	if manifestErr == nil && req.GetWhy() == initpb.Why_WHY_STARTED {
		for _, spec := range manifest.Services {
			if err := s.services.Start(spec); err != nil {
				log.Printf("configure: start service %s: %v", spec.Name, err)
			}
		}
	}
	if manifestErr == nil {
		s.initPGLocked(ctx, manifest)
	}

	log.Printf("configured machine=%s why=%s manifest=%s history=%s stateDir=%s",
		st.MachineID, req.GetWhy(), cfg.Manifest, cfg.History, cfg.StateDir)
	return &initpb.ConfigureAnswer{Configured: true}, nil
}

// Hook is called by Virtax init at the moments named in the guest service's
// hooks list. The request carries only the moment, never a point id.
func (s *Server) Hook(ctx context.Context, req *initpb.HookRequest) (*initpb.HookAnswer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.configured {
		if st, err := loadState(s.stateDir); err == nil {
			s.state = st
		}
	}

	moment := req.GetMoment()
	switch moment {
	case initpb.Hook_HOOK_BEFORE_CAPTURE:
		if err := s.sealPendingLocked(); err != nil {
			log.Printf("before-capture failed machine=%s: %v", s.state.MachineID, err)
			s.state.Pending = nil
			s.state.LastHook = "before-capture-failed"
			_ = saveState(s.stateDir, s.state)
			return &initpb.HookAnswer{Done: false}, nil
		}
		s.state.LastHook = "before-capture"
	case initpb.Hook_HOOK_AFTER_START_FROM_POINT:
		// A fork inherits the base checkpoint on disk; it becomes this
		// machine's parent checkpoint and any staged work is discarded.
		if s.state.LastCheckpointID != "" {
			parent := s.state.LastCheckpointID
			s.state.ParentCheckpointID = &parent
			s.state.LastCheckpointID = ""
		}
		// The point was taken before the base checkpoint's Seal wrote its
		// commit id to state, so the inherited LastCommitID can be one
		// checkpoint behind. Resolve the parent checkpoint's commit id so
		// this fork's first commit links directly to the parent checkpoint.
		if parentID := s.state.ParentCheckpointID; parentID != nil && *parentID != "" && s.cfg.History != "" {
			lookupCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			parentCP, err := newHistoryClient(s.cfg.History).GetCheckpoint(lookupCtx, *parentID)
			cancel()
			if err != nil {
				log.Printf("after-start-from-point: resolve parent commit for %s: %v", *parentID, err)
			} else if parentCP.CommitID != "" {
				s.state.LastCommitID = parentCP.CommitID
			}
		}
		s.state.Pending = nil
		s.pgResetForForkLocked(ctx)
		s.state.LastHook = "after-start-from-point"
	case initpb.Hook_HOOK_AFTER_WAKE:
		if st, err := loadState(s.stateDir); err == nil {
			s.state = st
		}
		s.state.LastHook = "after-wake"
	default:
		s.state.LastHook = moment.String()
	}

	if err := saveState(s.stateDir, s.state); err != nil {
		return nil, status.Errorf(codes.Internal, "hook: %v", err)
	}
	if moment == initpb.Hook_HOOK_AFTER_START_FROM_POINT && s.cfg.History != "" {
		lineageCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := newHistoryClient(s.cfg.History).RecordLineage(lineageCtx, s.state.MachineID, s.state.ParentCheckpointID); err != nil {
			log.Printf("lineage upload failed machine=%s: %v", s.state.MachineID, err)
		}
		cancel()
	}
	log.Printf("hook machine=%s moment=%s", s.state.MachineID, moment)
	return &initpb.HookAnswer{Done: true}, nil
}

// sealPendingLocked snapshots the tracked state, diffs it against the baseline,
// stages changed file contents locally, and remembers the pending checkpoint.
// It does no network I/O so it stays inside the 5 second before-capture budget.
func (s *Server) sealPendingLocked() error {
	manifest, err := capture.LoadManifest(s.cfg.Manifest)
	if err != nil {
		return err
	}
	scanner := capture.NewScanner(manifest)
	snapshot, contents, err := scanner.Scan()
	if err != nil {
		return fmt.Errorf("scan: %w", err)
	}
	changes, blobs, err := capture.Diff(s.state.Baseline, snapshot, contents)
	if err != nil {
		return fmt.Errorf("diff: %w", err)
	}
	checkpointID, err := newID("cp_")
	if err != nil {
		return fmt.Errorf("checkpoint id: %w", err)
	}
	if err := stageBlobs(s.stateDir, checkpointID, blobs); err != nil {
		return err
	}
	prevLSN, nextLSN := s.pgBoundaryLocked(context.Background(), manifest)

	// The point snapshot is taken right after this hook, so the advanced
	// baseline, checkpoint id, and Postgres LSN must already be on disk for forks to inherit.
	s.state.Baseline = snapshot
	s.state.LastCheckpointID = checkpointID
	if nextLSN != "" {
		s.state.LastPGLSN = nextLSN
	}
	s.state.Pending = &Pending{
		CheckpointID: checkpointID,
		Sealed:       true,
		Changes:      changes,
		Snapshot:     snapshot,
		PrevPGLSN:    prevLSN,
		NextPGLSN:    nextLSN,
	}
	return nil
}

// ensureMachineIDLocked fills an empty MachineID from persisted state or by
// asking the history service who owns this caller's source address (whoIs).
func (s *Server) ensureMachineIDLocked(ctx context.Context) string {
	if s.state.MachineID != "" {
		return s.state.MachineID
	}
	if st, err := loadState(s.stateDir); err == nil && st.MachineID != "" {
		s.state.MachineID = st.MachineID
		return s.state.MachineID
	}
	if s.cfg.History == "" {
		return ""
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	id, err := newHistoryClient(s.cfg.History).ResolveSelfMachineID(lookupCtx, s.state.ParentCheckpointID)
	if err != nil {
		log.Printf("resolve machineId via history whoIs failed: %v", err)
		return ""
	}
	s.state.MachineID = id
	if err := saveState(s.stateDir, s.state); err != nil {
		log.Printf("save resolved machineId %s failed: %v", id, err)
	}
	return id
}

// Status returns the current machine identity, live pending changes, and
// checkpoint links.
func (s *Server) Status(ctx context.Context, _ *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	resp := shared.SessionStatusResponse{
		MachineID:          s.ensureMachineIDLocked(ctx),
		ParentCheckpointID: s.state.ParentCheckpointID,
	}
	if s.state.LastCheckpointID != "" {
		id := s.state.LastCheckpointID
		resp.LastCheckpointID = &id
	}
	if changes, err := s.liveChangesLocked(); err == nil {
		resp.PendingChanges = changes
	} else if s.state.Pending != nil && s.state.Pending.Sealed {
		resp.PendingChanges = s.state.Pending.Changes
	}
	return encodeEnvelope(resp)
}

// liveChangesLocked scans the tracked paths and diffs them against the
// baseline without staging anything.
func (s *Server) liveChangesLocked() (shared.ChangeSet, error) {
	manifest, err := capture.LoadManifest(s.cfg.Manifest)
	if err != nil {
		return shared.ChangeSet{}, err
	}
	snapshot, contents, err := capture.NewScanner(manifest).Scan()
	if err != nil {
		return shared.ChangeSet{}, err
	}
	changes, _, err := capture.Diff(s.state.Baseline, snapshot, contents)
	if err != nil {
		return shared.ChangeSet{}, err
	}
	if rows, _ := s.pgRowsSinceLocked(context.Background(), manifest, s.state.LastPGLSN); len(rows) > 0 {
		changes.Database.Rows = rows
	}
	return changes, nil
}

// Seal finalises the sealed pending commit for a point id: it uploads blobs,
// the commit and the checkpoint to the history service, then advances the
// baseline.
func (s *Server) Seal(ctx context.Context, env *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	var req shared.SessionSealRequest
	if err := decodeEnvelope(env, &req); err != nil {
		return nil, err
	}
	if req.PointID == "" {
		return nil, status.Error(codes.InvalidArgument, "seal: pointId is required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	pending := s.state.Pending
	if pending == nil || !pending.Sealed {
		return s.sealIncompleteLocked(ctx, req)
	}
	if s.cfg.History == "" {
		return nil, status.Error(codes.FailedPrecondition, "seal: history URL is not configured")
	}
	history := newHistoryClient(s.cfg.History)

	blobs, err := readStagedBlobs(s.stateDir, pending.CheckpointID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "seal: %v", err)
	}
	hashes := make([]string, 0, len(blobs))
	for hash := range blobs {
		hashes = append(hashes, hash)
	}
	sort.Strings(hashes)
	for _, hash := range hashes {
		put, err := history.PutBlob(ctx, blobs[hash])
		if err != nil {
			return nil, status.Errorf(codes.Unavailable, "seal: upload blob %s: %v", hash, err)
		}
		if put.SHA256 != "" && put.SHA256 != hash {
			return nil, status.Errorf(codes.Internal, "seal: history stored blob %s as %s", hash, put.SHA256)
		}
	}

	why := req.Why
	if why == "" {
		why = pending.Why
	}
	if why == "" {
		why = "checkpoint"
	}
	commitID, err := newID("c_")
	if err != nil {
		return nil, status.Errorf(codes.Internal, "seal: commit id: %v", err)
	}
	var parent *string
	if s.state.LastCommitID != "" {
		p := s.state.LastCommitID
		parent = &p
	}
	changes := pending.Changes
	sealedLSN := pending.NextPGLSN
	if manifest, mErr := capture.LoadManifest(s.cfg.Manifest); mErr == nil {
		if rows, nextLSN := s.pgRowsSinceLocked(ctx, manifest, pending.PrevPGLSN); len(rows) > 0 || nextLSN != "" {
			if len(rows) > 0 {
				changes.Database.Rows = rows
			}
			if nextLSN != "" {
				sealedLSN = nextLSN
			}
		}
	}

	machineID := s.ensureMachineIDLocked(ctx)
	now := time.Now().UTC()
	commit := shared.Commit{
		ID:        commitID,
		MachineID: machineID,
		Parent:    parent,
		Actor:     "eden",
		Why:       why,
		Changes:   changes,
		Tests:     s.effectiveTestsLocked(),
		CreatedAt: now,
	}
	if err := commit.Validate(); err != nil {
		return nil, status.Errorf(codes.Internal, "seal: invalid commit: %v", err)
	}
	if err := history.CreateCommit(ctx, commit); err != nil {
		return nil, status.Errorf(codes.Unavailable, "seal: upload commit: %v", err)
	}

	checkpoint := shared.Checkpoint{
		ID:                 pending.CheckpointID,
		CommitID:           commit.ID,
		MachineID:          s.state.MachineID,
		PointID:            req.PointID,
		ParentCheckpointID: s.state.ParentCheckpointID,
		Complete:           true,
		CreatedAt:          now,
	}
	if err := checkpoint.Validate(); err != nil {
		return nil, status.Errorf(codes.Internal, "seal: invalid checkpoint: %v", err)
	}
	if err := history.CreateCheckpoint(ctx, checkpoint); err != nil {
		return nil, status.Errorf(codes.Unavailable, "seal: upload checkpoint: %v", err)
	}

	s.state.Baseline = pending.Snapshot
	s.state.LastCheckpointID = checkpoint.ID
	s.state.LastCommitID = commit.ID
	if sealedLSN != "" {
		s.state.LastPGLSN = sealedLSN
		s.pgAdvanceLocked(ctx, sealedLSN)
	}
	s.state.Pending = nil
	if err := saveState(s.stateDir, s.state); err != nil {
		return nil, status.Errorf(codes.Internal, "seal: save state: %v", err)
	}
	_ = os.RemoveAll(pendingDir(s.stateDir, pending.CheckpointID))
	log.Printf("sealed checkpoint=%s commit=%s point=%s", checkpoint.ID, commit.ID, checkpoint.PointID)

	return encodeEnvelope(shared.SessionSealResponse{Checkpoint: checkpoint})
}

// History reads the machine's checkpoints from the history service via sessiond.
func (s *Server) History(ctx context.Context, env *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	var req shared.SessionHistoryRequest
	if err := decodeEnvelope(env, &req); err != nil {
		return nil, err
	}
	s.mu.Lock()
	machineID := s.state.MachineID
	if machineID == "" && req.MachineID == "" {
		machineID = s.ensureMachineIDLocked(ctx)
	}
	historyURL := s.cfg.History
	s.mu.Unlock()
	if req.MachineID != "" {
		machineID = req.MachineID
	}
	if historyURL == "" {
		return nil, status.Error(codes.FailedPrecondition, "history: history URL is not configured")
	}
	history := newHistoryClient(historyURL)
	lineage, err := history.Lineage(ctx, machineID)
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "history: %v", err)
	}
	commits, err := history.ListCommits(ctx, machineID)
	if err != nil {
		return nil, status.Errorf(codes.Unavailable, "history commits: %v", err)
	}
	return encodeEnvelope(shared.SessionHistoryResponse{Commits: commits, Checkpoints: lineage.Checkpoints})
}

// Commit records the pending changes as a commit.
func (s *Server) Commit(context.Context, *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	return nil, status.Error(codes.Unimplemented, "sessiond Commit: not implemented yet")
}

// Diff proxies a fork comparison through sessiond.
func (s *Server) Diff(ctx context.Context, env *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	var req shared.DiffRequest
	if err := decodeEnvelope(env, &req); err != nil {
		return nil, err
	}
	s.mu.Lock()
	historyURL := s.cfg.History
	s.mu.Unlock()
	if historyURL == "" {
		return nil, status.Error(codes.FailedPrecondition, "diff: history URL is not configured")
	}
	resp, err := newHistoryClient(historyURL).Diff(ctx, req)
	if err != nil {
		message, code := sessionError(err)
		return encodeEnvelope(shared.SessionDiffResponse{Error: message, Code: code})
	}
	return encodeEnvelope(shared.SessionDiffResponse{Diff: resp})
}

// MergePlan proxies a merge plan request through sessiond.
func (s *Server) MergePlan(ctx context.Context, env *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	var req shared.MergePlanRequest
	if err := decodeEnvelope(env, &req); err != nil {
		return nil, err
	}
	s.mu.Lock()
	historyURL := s.cfg.History
	s.mu.Unlock()
	if historyURL == "" {
		return nil, status.Error(codes.FailedPrecondition, "merge plan: history URL is not configured")
	}
	plan, err := newHistoryClient(historyURL).MergePlan(ctx, req)
	if err != nil {
		message, code := sessionError(err)
		return encodeEnvelope(shared.SessionMergePlanResponse{Error: message, Code: code})
	}
	return encodeEnvelope(shared.SessionMergePlanResponse{Plan: plan})
}

// Checkpoint proxies a checkpoint lookup through sessiond so the CLI can
// resolve a merge plan's base checkpoint to its Virtax point.
func (s *Server) Checkpoint(ctx context.Context, env *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	var req shared.SessionCheckpointRequest
	if err := decodeEnvelope(env, &req); err != nil {
		return nil, err
	}
	if req.CheckpointID == "" {
		return nil, status.Error(codes.InvalidArgument, "checkpoint: checkpointId is required")
	}
	s.mu.Lock()
	historyURL := s.cfg.History
	s.mu.Unlock()
	if historyURL == "" {
		return nil, status.Error(codes.FailedPrecondition, "checkpoint: history URL is not configured")
	}
	cp, err := newHistoryClient(historyURL).GetCheckpoint(ctx, req.CheckpointID)
	if err != nil {
		message, code := sessionError(err)
		return encodeEnvelope(shared.SessionCheckpointResponse{Error: message, Code: code})
	}
	return encodeEnvelope(shared.SessionCheckpointResponse{Checkpoint: cp})
}

// sessionError splits a history failure into a message and an APIError code so
// proxy handlers can return them in the response envelope: Virtax's
// Inside/Call does not preserve guest gRPC error messages.
func sessionError(err error) (message, code string) {
	var apiErr shared.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Error(), apiErr.Code
	}
	return err.Error(), ""
}

func encodeEnvelope(v any) (*sessiondpb.Envelope, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "encode response: %v", err)
	}
	return &sessiondpb.Envelope{Json: data}, nil
}

func decodeEnvelope(env *sessiondpb.Envelope, out any) error {
	if env == nil || len(env.GetJson()) == 0 {
		return status.Error(codes.InvalidArgument, "empty request")
	}
	if err := json.Unmarshal(env.GetJson(), out); err != nil {
		return status.Errorf(codes.InvalidArgument, "decode request: %v", err)
	}
	return nil
}
