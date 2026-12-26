// Package virtax wraps the Virtax control API used to fork and checkpoint machines.
package virtax

import "errors"

// ErrNotImplemented is returned by scaffolded methods.
var ErrNotImplemented = errors.New("not implemented")

// Client calls the Virtax control API.
type Client struct {
	Endpoint string
}

// CapturePoint captures a point of machine and returns its point ID.
func (c Client) CapturePoint(machine string) (string, error) {
	return "", ErrNotImplemented
}

// Fork creates a new fork of point with the given name and returns the new machine ID.
func (c Client) Fork(point, name string) (string, error) {
	return "", ErrNotImplemented
}
