package sessiond

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"eden/shared"
)

type managedService struct {
	spec    shared.ServiceSpec
	cmd     *exec.Cmd
	logPath string
}

// serviceManager starts, stops and restarts services declared in eden.yaml.
type serviceManager struct {
	mu       sync.Mutex
	logDir   string
	workdir  string
	services map[string]*managedService
}

func newServiceManager(stateDir, workdir string) *serviceManager {
	return &serviceManager{
		logDir:   filepath.Join(stateDir, "logs"),
		workdir:  workdir,
		services: map[string]*managedService{},
	}
}

func (m *serviceManager) Start(spec shared.ServiceSpec) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.startLocked(spec)
}

func (m *serviceManager) startLocked(spec shared.ServiceSpec) error {
	if spec.Name == "" || spec.Start == "" {
		return fmt.Errorf("service needs name and start command")
	}
	if old, ok := m.services[spec.Name]; ok {
		if old.cmd.Process != nil {
			_ = old.cmd.Process.Kill()
		}
		delete(m.services, spec.Name)
	}
	if err := os.MkdirAll(m.logDir, 0o755); err != nil {
		return fmt.Errorf("create service log dir: %w", err)
	}
	logPath := filepath.Join(m.logDir, spec.Name+".log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open log %s: %w", logPath, err)
	}
	cmd := exec.Command("sh", "-c", spec.Start)
	cmd.Dir = m.workdir
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("start service %s: %w", spec.Name, err)
	}
	go func() {
		_ = cmd.Wait()
		_ = logFile.Close()
	}()
	m.services[spec.Name] = &managedService{spec: spec, cmd: cmd, logPath: logPath}
	return nil
}

func (m *serviceManager) Stop(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	svc, ok := m.services[name]
	if !ok {
		return nil
	}
	if svc.cmd.Process != nil {
		_ = svc.cmd.Process.Kill()
	}
	delete(m.services, name)
	return nil
}

func (m *serviceManager) Restart(spec shared.ServiceSpec) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.services[spec.Name]; ok {
		if old.cmd.Process != nil {
			_ = old.cmd.Process.Kill()
		}
		delete(m.services, spec.Name)
	}
	return m.startLocked(spec)
}

func (m *serviceManager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for name, svc := range m.services {
		if svc.cmd.Process != nil {
			_ = svc.cmd.Process.Kill()
		}
		delete(m.services, name)
	}
}

var errNoServiceSpec = errors.New("no service spec in manifest")
