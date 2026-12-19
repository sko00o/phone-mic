package update

import (
	"net"
	"syscall"
)

// Limit segment size only for the updater's own TCP connections. On links
// with a smaller path MTU, the TLS handshake can otherwise time out before
// any response arrives. Keep system defaults if the option isn't available.
func tuneReleaseSockets(d *net.Dialer) {
	d.Control = func(_, _ string, socket syscall.RawConn) error {
		return socket.Control(func(fd uintptr) {
			_ = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, syscall.TCP_MAXSEG, 1200)
		})
	}
}
