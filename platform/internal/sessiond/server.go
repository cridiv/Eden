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
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sessiondpb "eden/platform/internal/sessiond/pb"
	initpb "eden/platform/internal/virtax/pb/initpb"
	"eden/shared"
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
}

// NewServer returns a Server with default configuration.
func NewServer() *Server {
	cfg := defaultConfig()
	return &Server{cfg: cfg, stateDir: cfg.StateDir}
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
	initpb.RegisterGuestServer(grpcServer, srv)
	sessiondpb.RegisterSessiondServer(grpcServer, srv)

	log.Printf("virtax-sessiond listening on %s", socketPath)
	return grpcServer.Serve(lis)
}

// Configure is called by Virtax init once the service starts and whenever its
// config changes. It receives the machine's id and the service config JSON.
func (s *Server) Configure(_ context.Context, req *initpb.ConfigureRequest) (*initpb.ConfigureAnswer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg, err := parseConfig(req.GetConfig())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "configure: %v", err)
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
	log.Printf("configured machine=%s why=%s manifest=%s history=%s stateDir=%s",
		st.MachineID, req.GetWhy(), cfg.Manifest, cfg.History, cfg.StateDir)
	return &initpb.ConfigureAnswer{Configured: true}, nil
}

// Hook is called by Virtax init at the moments named in the guest service's
// hooks list. The request carries only the moment, never a point id.
func (s *Server) Hook(_ context.Context, req *initpb.HookRequest) (*initpb.HookAnswer, error) {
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
		// TODO(capture): seal pending changes here within the 5s hook budget.
		s.state.LastHook = "before-capture"
	case initpb.Hook_HOOK_AFTER_START_FROM_POINT:
		// A fork inherits the base checkpoint on disk; it becomes this
		// machine's parent checkpoint.
		if s.state.LastCheckpointID != "" {
			parent := s.state.LastCheckpointID
			s.state.ParentCheckpointID = &parent
			s.state.LastCheckpointID = ""
		}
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
	log.Printf("hook machine=%s moment=%s", s.state.MachineID, moment)
	return &initpb.HookAnswer{Done: true}, nil
}

// Status returns the current machine identity and checkpoint links.
func (s *Server) Status(_ context.Context, _ *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	s.mu.Lock()
	resp := shared.SessionStatusResponse{
		MachineID:          s.state.MachineID,
		ParentCheckpointID: s.state.ParentCheckpointID,
	}
	if s.state.LastCheckpointID != "" {
		id := s.state.LastCheckpointID
		resp.LastCheckpointID = &id
	}
	s.mu.Unlock()
	return encodeEnvelope(resp)
}

// Commit records the pending changes as a commit.
func (s *Server) Commit(context.Context, *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	return nil, status.Error(codes.Unimplemented, "sessiond Commit: not implemented yet")
}

// Seal finalises a checkpoint for a point id.
func (s *Server) Seal(context.Context, *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	return nil, status.Error(codes.Unimplemented, "sessiond Seal: not implemented yet")
}

// Apply applies a merge plan on the merged fork.
func (s *Server) Apply(context.Context, *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	return nil, status.Error(codes.Unimplemented, "sessiond Apply: not implemented yet")
}

// RunTests runs verification commands on the machine.
func (s *Server) RunTests(context.Context, *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	return nil, status.Error(codes.Unimplemented, "sessiond RunTests: not implemented yet")
}

// History proxies history reads through sessiond.
func (s *Server) History(context.Context, *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	return nil, status.Error(codes.Unimplemented, "sessiond History: not implemented yet")
}

// Diff proxies a fork comparison through sessiond.
func (s *Server) Diff(context.Context, *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	return nil, status.Error(codes.Unimplemented, "sessiond Diff: not implemented yet")
}

// MergePlan proxies a merge plan request through sessiond.
func (s *Server) MergePlan(context.Context, *sessiondpb.Envelope) (*sessiondpb.Envelope, error) {
	return nil, status.Error(codes.Unimplemented, "sessiond MergePlan: not implemented yet")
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
