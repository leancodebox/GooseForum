//go:build darwin || linux

package middleware

import (
	"context"
	"net"
	"time"

	"golang.org/x/sys/unix"
)

// A Fiber context outlives a disconnected client. Only long polls need a
// disconnect watcher. Peek without consuming a pipelined request or changing
// the connection's read deadline.
func pollContext(parent context.Context, conn net.Conn) (context.Context, context.CancelFunc) {
	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		return parent, func() {}
	}
	socket, err := tcp.SyscallConn()
	if err != nil {
		return parent, func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				var closed bool
				err := socket.Control(func(fd uintptr) {
					var buf [1]byte
					n, _, err := unix.Recvfrom(int(fd), buf[:], unix.MSG_PEEK|unix.MSG_DONTWAIT)
					closed = err == nil && n == 0 || err == unix.ECONNRESET || err == unix.ENOTCONN
				})
				if err != nil || closed {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, cancel
}
