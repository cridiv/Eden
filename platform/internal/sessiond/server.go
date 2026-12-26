// Package sessiond implements the virtax-sessiond guest service.
package sessiond

import (
	"errors"
	"fmt"
)

// ErrNotImplemented is returned by scaffolded handlers.
var ErrNotImplemented = errors.New("not implemented")

// Run starts the guest service and serves the calls declared in shared/rpc.go.
func Run() error {
	fmt.Println("virtax-sessiond: scaffolded, not implemented")
	return nil
}
