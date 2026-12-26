package sessiond

import "eden/shared"

// Seal wraps the pending commit into a checkpoint for the given point.
func Seal(req shared.SessionSealRequest) (shared.SessionSealResponse, error) {
	return shared.SessionSealResponse{}, ErrNotImplemented
}
