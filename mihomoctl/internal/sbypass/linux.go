//go:build linux

package sbypass

import (
	"errors"
	"fmt"
	"syscall"

	"github.com/cilium/ebpf"
	"golang.org/x/sys/unix"
)

// newBackend returns the live bpf(2) backend.
func newBackend() Backend { return bpfBackend{} }

type bpfBackend struct{}

// Discover enumerates BPF map ids and returns the first map matching the
// fork's self-bypass ABI: name sb_self_sockets, LRU_HASH, key u64 cookie,
// value u32 metadata (common/ebpf/self_bypass.go). Requires CAP_BPF /
// CAP_SYS_ADMIN; maps that cannot be opened (closed concurrently, or owned by
// another privilege domain) are skipped. Any enumeration failure — including
// "no next map" (core not running) and EPERM — degrades to ErrUnavailable.
func (bpfBackend) Discover() (Handle, error) {
	id := ebpf.MapID(0)
	for {
		next, err := ebpf.MapGetNextID(id)
		if err != nil {
			return nil, fmt.Errorf("sbypass: enumerate BPF maps (looking for %q): %w: %v", MapName, ErrUnavailable, err)
		}
		if next <= id {
			// Ids must advance; guard against a wrap or kernel anomaly.
			return nil, fmt.Errorf("sbypass: BPF map id enumeration did not advance: %w", ErrUnavailable)
		}
		m, err := ebpf.NewMapFromID(next)
		if err != nil {
			id = next
			continue
		}
		if isSelfBypassMap(m) {
			return &mapHandle{m: m}, nil
		}
		_ = m.Close()
		id = next
	}
}

// isSelfBypassMap matches type and sizes from the cached minimal info (no
// syscall) and the name via BPF_OBJ_GET_INFO_BY_FD. MaxEntries is deliberately
// NOT matched: the fork uses 65536 or 16384 depending on compact mode.
func isSelfBypassMap(m *ebpf.Map) bool {
	if m.Type() != ebpf.LRUHash || m.KeySize() != KeySize || m.ValueSize() != ValueSize {
		return false
	}
	info, err := m.Info()
	if err != nil {
		return false
	}
	return info.Name == MapName
}

type mapHandle struct{ m *ebpf.Map }

// UpdateCookie mirrors the core's RegisterSocket value semantics exactly
// (self_bypass.go: value uint32(1), UpdateAny).
func (h *mapHandle) UpdateCookie(cookie uint64, value uint32) error {
	return h.m.Update(cookie, value, ebpf.UpdateAny)
}

// DeleteCookie mirrors UnregisterSocket; a missing entry is a no-op.
func (h *mapHandle) DeleteCookie(cookie uint64) error {
	err := h.m.Delete(cookie)
	if errors.Is(err, ebpf.ErrKeyNotExist) {
		return nil
	}
	return err
}

func (h *mapHandle) Close() error { return h.m.Close() }

// readSocketCookie reads SO_COOKIE exactly like the core's RegisterSocket:
// one getsockopt per socket via RawConn.Control. The Control callback cannot
// return an error, so the getsockopt error is captured outside (the documented
// net.Dialer.Control pattern).
func readSocketCookie(raw syscall.RawConn) (uint64, error) {
	var cookie uint64
	var gerr error
	err := raw.Control(func(fd uintptr) {
		cookie, gerr = unix.GetsockoptUint64(int(fd), unix.SOL_SOCKET, unix.SO_COOKIE)
	})
	if err != nil {
		return 0, fmt.Errorf("sbypass: read SO_COOKIE: %w", err)
	}
	if gerr != nil {
		return 0, fmt.Errorf("sbypass: read SO_COOKIE: %w", gerr)
	}
	return cookie, nil
}
