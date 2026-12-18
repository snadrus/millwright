//go:build js && wasm

package simcore

import (
	"errors"
	"time"
)

// ErrUnavailable means the simcore stdio bridge is not available in this build.
var ErrUnavailable = errors.New("simcore unavailable")

// Client is a no-op stub on GOOS=js (browser WASM cannot spawn simcore-cli).
type Client struct{}

// Available always returns false in the WASM build.
func Available() bool { return false }

// LookPath returns an empty path in the WASM build.
func LookPath() string { return "" }

// Start always fails in the WASM build.
func Start(_ string, _ time.Duration) (*Client, error) {
	return nil, ErrUnavailable
}

// Close is a no-op.
func (c *Client) Close() error { return nil }

// Version returns ErrUnavailable.
func (c *Client) Version() (string, error) { return "", ErrUnavailable }

// Materials returns ErrUnavailable.
func (c *Client) Materials() ([]Card, error) { return nil, ErrUnavailable }

// Material returns ErrUnavailable.
func (c *Client) Material(_ string) (Card, error) { return Card{}, ErrUnavailable }

// Clearance returns ErrUnavailable.
func (c *Client) Clearance(_, _ Mesh) (ClearanceResult, error) {
	return ClearanceResult{}, ErrUnavailable
}

// RunStudy returns ErrUnavailable.
func (c *Client) RunStudy(_ map[string]any) (StudyResult, error) {
	return StudyResult{}, ErrUnavailable
}

// ToolDeflectionUM returns ErrUnavailable.
func (c *Client) ToolDeflectionUM(_, _, _, _, _ float64) (float64, error) {
	return 0, ErrUnavailable
}

// ThinWallDeflectionUM returns ErrUnavailable.
func (c *Client) ThinWallDeflectionUM(_ string, _, _, _, _ float64) (float64, error) {
	return 0, ErrUnavailable
}
