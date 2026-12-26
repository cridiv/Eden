package sessiond

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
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
type Config struct {
	Manifest string `json:"manifest"`
	History  string `json:"history"`
	StateDir string `json:"stateDir"`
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

// State is the persisted per-machine session state.
type State struct {
	MachineID          string    `json:"machineId"`
	ParentCheckpointID *string   `json:"parentCheckpointId,omitempty"`
	LastCheckpointID   string    `json:"lastCheckpointId,omitempty"`
	LastCommitID       string    `json:"lastCommitId,omitempty"`
	LastHook           string    `json:"lastHook,omitempty"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

func statePath(stateDir string) string {
	return filepath.Join(stateDir, "state.json")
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
