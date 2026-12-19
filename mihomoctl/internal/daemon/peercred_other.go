//go:build !linux && !android

package daemon

import (
	"errors"
	"net"
)

var errPeerCredUnsupported = errors.New("SO_PEERCRED is only available on Linux/Android")

func peerUID(*net.UnixConn) (uint32, error) {
	return 0, errPeerCredUnsupported
}
