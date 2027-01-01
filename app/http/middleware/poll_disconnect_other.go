//go:build !darwin && !linux

package middleware

import (
	"context"
	"net"
)

// The poll deadline and shutdown signal still bound the wait.
func pollContext(parent context.Context, _ net.Conn) (context.Context, context.CancelFunc) {
	return parent, func() {}
}
