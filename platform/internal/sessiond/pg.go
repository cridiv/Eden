package sessiond

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"github.com/cridiv/Eden/history/pgcapture"
	"github.com/cridiv/Eden/platform/internal/capture"
	"github.com/cridiv/Eden/shared"
)

// pgCapturer is the subset of *pgcapture.Capture used by virtax-sessiond.
type pgCapturer interface {
	Boundary(ctx context.Context) (string, error)
	Since(ctx context.Context, lsn string) ([]shared.RowChange, string, error)
	Advance(ctx context.Context, uptoLSN string) error
	ResetForFork(ctx context.Context) (string, error)
	Warnings() []string
	Close() error
}

func defaultPGStarter(ctx context.Context, dsn, dir string) (pgCapturer, error) {
	return pgcapture.Start(ctx, dsn, dir)
}

func (s *Server) ensurePGCaptureLocked(ctx context.Context, manifest shared.Manifest) pgCapturer {
	if s.pg != nil {
		return s.pg
	}
	if manifest.Database.Postgres == nil || strings.TrimSpace(manifest.Database.Postgres.URLEnv) == "" {
		return nil
	}
	dsn := strings.TrimSpace(os.Getenv(manifest.Database.Postgres.URLEnv))
	if dsn == "" {
		return nil
	}
	starter := s.pgStarter
	if starter == nil {
		starter = defaultPGStarter
	}
	cap, err := starter(ctx, dsn, s.stateDir)
	if err != nil {
		log.Printf("pgcapture: start failed (will retry): %v", err)
		return nil
	}
	for _, w := range cap.Warnings() {
		log.Printf("pgcapture: warning: %s", w)
	}
	s.pg = cap
	return s.pg
}

// initPGLocked connects pgcapture at Configure time and records the starting LSN if none exists yet.
func (s *Server) initPGLocked(ctx context.Context, manifest shared.Manifest) {
	pgCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	pg := s.ensurePGCaptureLocked(pgCtx, manifest)
	if pg == nil {
		return
	}
	if s.state.LastPGLSN == "" {
		lsn, err := pg.Boundary(pgCtx)
		if err != nil {
			log.Printf("pgcapture: initial boundary failed: %v", err)
			return
		}
		s.state.LastPGLSN = lsn
		if err := saveState(s.stateDir, s.state); err != nil {
			log.Printf("pgcapture: save initial LSN failed: %v", err)
		}
	}
}

// pgBoundaryLocked records the current WAL LSN inside the 5s before-capture hook (fast, no slot drain).
func (s *Server) pgBoundaryLocked(ctx context.Context, manifest shared.Manifest) (prevLSN, nextLSN string) {
	prevLSN = s.state.LastPGLSN
	pgCtx, cancel := context.WithTimeout(ctx, 1*time.Second)
	defer cancel()
	pg := s.ensurePGCaptureLocked(pgCtx, manifest)
	if pg == nil {
		return prevLSN, prevLSN
	}
	lsn, err := pg.Boundary(pgCtx)
	if err != nil {
		log.Printf("pgcapture: before-capture boundary failed: %v", err)
		return prevLSN, prevLSN
	}
	return prevLSN, lsn
}

// pgRowsSinceLocked reads Postgres row changes after sinceLSN.
func (s *Server) pgRowsSinceLocked(ctx context.Context, manifest shared.Manifest, sinceLSN string) ([]shared.RowChange, string) {
	pg := s.ensurePGCaptureLocked(ctx, manifest)
	if pg == nil {
		return nil, sinceLSN
	}
	rows, nextLSN, err := pg.Since(ctx, sinceLSN)
	if err != nil {
		log.Printf("pgcapture: read changes since %q failed: %v", sinceLSN, err)
		return nil, sinceLSN
	}
	return rows, nextLSN
}

// pgAdvanceLocked advances the replication slot after a checkpoint has been sealed and uploaded.
func (s *Server) pgAdvanceLocked(ctx context.Context, uptoLSN string) {
	if s.pg == nil || strings.TrimSpace(uptoLSN) == "" {
		return
	}
	if err := s.pg.Advance(ctx, uptoLSN); err != nil {
		log.Printf("pgcapture: advance slot to %s failed: %v", uptoLSN, err)
	}
}

// pgResetForForkLocked creates an isolated logical replication slot for a newly forked VM.
func (s *Server) pgResetForForkLocked(ctx context.Context) {
	manifest, err := capture.LoadManifest(s.cfg.Manifest)
	if err != nil {
		return
	}
	pgCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	pg := s.ensurePGCaptureLocked(pgCtx, manifest)
	if pg == nil {
		return
	}
	lsn, err := pg.ResetForFork(pgCtx)
	if err != nil {
		log.Printf("pgcapture: reset slot for fork failed: %v", err)
		return
	}
	if lsn != "" {
		s.state.LastPGLSN = lsn
	}
}

func (s *Server) closePGLocked() {
	if s.pg != nil {
		_ = s.pg.Close()
		s.pg = nil
	}
}
