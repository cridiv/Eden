package sessiond

import (
	"bytes"
	"context"
	"os/exec"
)

// processRunner runs commands for tests and service actions; tests can replace
// it with a fake.
type processRunner interface {
	Run(ctx context.Context, dir, name string, args []string, stdin []byte) (string, error)
}

type osRunner struct{}

func (osRunner) Run(ctx context.Context, dir, name string, args []string, stdin []byte) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func shellRun(ctx context.Context, runner processRunner, dir, command string) (string, error) {
	return runner.Run(ctx, dir, "sh", []string{"-c", command}, nil)
}
