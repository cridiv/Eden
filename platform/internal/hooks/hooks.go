// Package hooks handles the Virtax lifecycle hooks for virtax-sessiond.
package hooks

import (
	"errors"

	"github.com/cridiv/Eden/shared"
)

// ErrNotImplemented is returned by scaffolded hook handlers.
var ErrNotImplemented = errors.New("not implemented")

// BeforeCapture seals the pending commit before Virtax captures a point.
// It must reply within the 5 second hook timeout.
func BeforeCapture(req shared.SessionSealRequest) (shared.SessionSealResponse, error) {
	return shared.SessionSealResponse{}, ErrNotImplemented
}

// AfterStartFromPoint reconnects and records the inherited checkpoint as this machine's parent.
func AfterStartFromPoint(machineID string, parentCheckpointID *string) error {
	return ErrNotImplemented
}

// AfterWake reconnects the session after wake.
func AfterWake() error {
	return ErrNotImplemented
}
