//go:build !linux

package update

import "net"

func tuneReleaseSockets(*net.Dialer) {}
