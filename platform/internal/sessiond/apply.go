package sessiond

import "eden/shared"

// Apply applies a merge plan on the merged fork.
func Apply(req shared.SessionApplyRequest) (shared.SessionApplyResponse, error) {
	return shared.SessionApplyResponse{}, ErrNotImplemented
}
