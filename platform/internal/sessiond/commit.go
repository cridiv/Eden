package sessiond

import "eden/shared"

// Commit records the pending changes as a new commit and returns it.
func Commit(req shared.SessionCommitRequest) (shared.Commit, error) {
	return shared.Commit{}, ErrNotImplemented
}
