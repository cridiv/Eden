// Package capture snapshots tracked files, packages, and services into a ChangeSet.
package capture

import (
	"errors"

	"eden/shared"
)

// ErrNotImplemented is returned by scaffolded capture functions.
var ErrNotImplemented = errors.New("not implemented")

// Snapshot compares the machine's current state with the last sealed state.
func Snapshot(manifest shared.Manifest) (shared.ChangeSet, error) {
	return shared.ChangeSet{}, ErrNotImplemented
}
