package sessiond

import "eden/shared"

// Status returns the current machine, parent checkpoint, and pending changes.
func Status() (shared.SessionStatusResponse, error) {
	return shared.SessionStatusResponse{}, ErrNotImplemented
}
