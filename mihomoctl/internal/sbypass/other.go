//go:build !linux

package sbypass

import (
	"fmt"
	"syscall"
)

// newBackend returns nil off Linux: the BPF path does not exist there, and
// every Mark/Unmark degrades to ErrUnsupported without touching the pidfile.
func newBackend() Backend { return nil }

func readSocketCookie(syscall.RawConn) (uint64, error) {
	return 0, fmt.Errorf("sbypass: SO_COOKIE requires Linux: %w", ErrUnsupported)
}
