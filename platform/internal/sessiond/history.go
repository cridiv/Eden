package sessiond

import "eden/shared"

// History reads commits and checkpoints from the history service through sessiond.
func History(req shared.SessionHistoryRequest) (shared.SessionHistoryResponse, error) {
	return shared.SessionHistoryResponse{}, ErrNotImplemented
}
