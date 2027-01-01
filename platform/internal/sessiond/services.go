package sessiond

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/cridiv/Eden/shared"
)

type managedService struct {
	spec    shared.ServiceSpec
	cmd     *exec.Cmd
	logPath string
	done    chan struct{}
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
		m.stopLocked(old)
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
	setProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("start service %s: %w", spec.Name, err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		_ = logFile.Close()
		close(done)
	}()
	m.services[spec.Name] = &managedService{spec: spec, cmd: cmd, logPath: logPath, done: done}
	return nil
}

// stopLocked kills the service's whole process group (a start command such as
// npm start spawns children that hold the service's ports) and waits briefly
// for them to exit so a following start can bind again.
func (m *serviceManager) stopLocked(svc *managedService) {
	if svc == nil {
		return
	}
	killProcessGroup(svc.cmd)
	if svc.done != nil {
		select {
		case <-svc.done:
		case <-time.After(time.Second):
		}
	}
}

func (m *serviceManager) Stop(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	svc, ok := m.services[name]
	if !ok {
		return nil
	}
	m.stopLocked(svc)
	delete(m.services, name)
	return nil
}

func (m *serviceManager) Restart(spec shared.ServiceSpec) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.services[spec.Name]; ok {
		m.stopLocked(old)
		delete(m.services, spec.Name)
	}
	return m.startLocked(spec)
}

func (m *serviceManager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for name, svc := range m.services {
		m.stopLocked(svc)
		delete(m.services, name)
	}
}

var errNoServiceSpec = errors.New("no service spec in manifest")
