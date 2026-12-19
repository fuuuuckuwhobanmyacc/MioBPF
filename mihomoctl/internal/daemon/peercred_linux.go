//go:build linux || android

package daemon

import (
	"fmt"
	"net"

	"golang.org/x/sys/unix"
)

// peerUID reads SO_PEERCRED through SyscallConn().Control. It deliberately
// does not call UnixConn.File(): that dup()s the descriptor and switches it to
// blocking mode, which interferes with the netpoller and deadlines. Raw
// Control uses the original non-blocking fd.
func peerUID(conn *net.UnixConn) (uint32, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var (
		uid     uint32
		credErr error
	)
	if err := raw.Control(func(fd uintptr) {
		ucred, err := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		if err != nil {
			credErr = err
			return
		}
		if ucred == nil {
			credErr = fmt.Errorf("SO_PEERCRED returned no credentials")
			return
		}
		uid = ucred.Uid
	}); err != nil {
		return 0, err
	}
	if credErr != nil {
		return 0, credErr
	}
	return uid, nil
}
