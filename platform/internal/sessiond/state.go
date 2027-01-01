package sessiond

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/cridiv/Eden/platform/internal/capture"
	"github.com/cridiv/Eden/shared"
)

const (
	// DefaultManifestPath is where the tracked machine keeps eden.yaml.
	DefaultManifestPath = "/app/eden.yaml"
	// DefaultHistoryURL is where sessiond reaches the history host service.
	DefaultHistoryURL = "http://169.254.169.254"
	// DefaultStateDir is where sessiond keeps its state and staging files.
	DefaultStateDir = "/var/lib/eden"
)

// Config is the JSON passed as the virtax-sessiond guest-service config.
// Env entries are set in the sessiond process at Configure so the history
// client, manifest services, Apply, and RunTests all see them.
type Config struct {
	Manifest string            `json:"manifest"`
	History  string            `json:"history"`
	StateDir string            `json:"stateDir"`
	Env      map[string]string `json:"env,omitempty"`
}

func defaultConfig() Config {
	return Config{
		Manifest: DefaultManifestPath,
		History:  DefaultHistoryURL,
		StateDir: DefaultStateDir,
	}
}

func parseConfig(raw string) (Config, error) {
	cfg := defaultConfig()
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return Config{}, fmt.Errorf("parse sessiond config: %w", err)
		}
	}
	if cfg.Manifest == "" {
		cfg.Manifest = DefaultManifestPath
	}
	if cfg.History == "" {
		cfg.History = DefaultHistoryURL
	}
	if cfg.StateDir == "" {
		cfg.StateDir = DefaultStateDir
	}
	return cfg, nil
}

// Pending is a sealed snapshot waiting to be finalised by Seal.
type Pending struct {
	CheckpointID string           `json:"checkpointId"`
	Sealed       bool             `json:"sealed"`
	Why          string           `json:"why,omitempty"`
	Changes      shared.ChangeSet `json:"changes"`
	Snapshot     capture.Snapshot `json:"snapshot"`
	PrevPGLSN    string           `json:"prevPgLsn,omitempty"`
	NextPGLSN    string           `json:"nextPgLsn,omitempty"`
}

// State is the persisted per-machine session state.
type State struct {
	MachineID          string            `json:"machineId"`
	ParentCheckpointID *string           `json:"parentCheckpointId,omitempty"`
	LastCheckpointID   string            `json:"lastCheckpointId,omitempty"`
	LastCommitID       string            `json:"lastCommitId,omitempty"`
	LastPGLSN          string            `json:"lastPgLsn,omitempty"`
	LastHook           string            `json:"lastHook,omitempty"`
	LastTests          shared.TestStatus `json:"lastTests,omitempty"`
	Baseline           capture.Snapshot  `json:"baseline,omitempty"`
	Pending            *Pending          `json:"pending,omitempty"`
	UpdatedAt          time.Time         `json:"updatedAt"`
}

func statePath(stateDir string) string {
	return filepath.Join(stateDir, "state.json")
}

func pendingDir(stateDir, checkpointID string) string {
	return filepath.Join(stateDir, "pending", checkpointID)
}

func loadState(stateDir string) (State, error) {
	data, err := os.ReadFile(statePath(stateDir))
	if errors.Is(err, os.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("read state: %w", err)
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return State{}, fmt.Errorf("parse state: %w", err)
	}
	return st, nil
}

func saveState(stateDir string, st State) error {
	st.UpdatedAt = time.Now().UTC()
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	data = append(data, '\n')
	tmp := statePath(stateDir) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write state: %w", err)
	}
	if err := os.Rename(tmp, statePath(stateDir)); err != nil {
		return fmt.Errorf("replace state: %w", err)
	}
	return nil
}

func newID(prefix string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b[:]), nil
}

func stageBlobs(stateDir, checkpointID string, blobs map[string][]byte) error {
	dir := pendingDir(stateDir, checkpointID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create pending dir: %w", err)
	}
	for hash, data := range blobs {
		if err := os.WriteFile(filepath.Join(dir, hash), data, 0o600); err != nil {
			return fmt.Errorf("stage blob %s: %w", hash, err)
		}
	}
	return nil
}

func readStagedBlobs(stateDir, checkpointID string) (map[string][]byte, error) {
	dir := pendingDir(stateDir, checkpointID)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return map[string][]byte{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read pending dir: %w", err)
	}
	out := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read staged blob %s: %w", entry.Name(), err)
		}
		out[entry.Name()] = data
	}
	return out, nil
}
