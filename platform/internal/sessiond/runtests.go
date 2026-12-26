package sessiond

import "eden/shared"

// RunTests runs the verification commands, defaulting to the manifest test command.
func RunTests(req shared.SessionRunTestsRequest) (shared.SessionRunTestsResponse, error) {
	return shared.SessionRunTestsResponse{}, ErrNotImplemented
}
