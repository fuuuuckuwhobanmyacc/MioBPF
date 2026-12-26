//go:build linux

package sbypass

import (
	"errors"
	"net"
	"os"
	"strconv"
	"syscall"
	"testing"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/rlimit"
	"mihomoctl/internal/paths"
)

// skipWithoutBPF skips when a real core is running (its map would collide
// with the test map during discovery), when memlock cannot be raised, or when
// map creation is denied (non-root / no CAP_BPF).
func skipWithoutBPF(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(paths.Load().PidFile()); err == nil {
		t.Skip("core running: real sb_self_sockets map would collide with the test map")
	}
	if err := rlimit.RemoveMemlock(); err != nil {
		t.Skipf("memlock unavailable: %v", err)
	}
}

func newTestSelfBypassMap(t *testing.T) *ebpf.Map {
	t.Helper()
	m, err := ebpf.NewMap(&ebpf.MapSpec{
		Name:       MapName,
		Type:       ebpf.LRUHash,
		KeySize:    KeySize,
		ValueSize:  ValueSize,
		MaxEntries: 64,
	})
	if err != nil {
		t.Skipf("cannot create test map (needs CAP_BPF): %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return m
}

// localSocket returns a connected TCP socket's RawConn (the connect already
// completed via the kernel backlog, no Accept needed).
func localSocket(t *testing.T) (net.Conn, syscall.RawConn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	sc, ok := conn.(syscall.Conn)
	if !ok {
		t.Skip("conn does not expose a syscall conn")
	}
	raw, err := sc.SyscallConn()
	if err != nil {
		t.Skipf("SyscallConn: %v", err)
	}
	return conn, raw
}

// TestBackendDiscoverAndCookieRoundTrip is task #029 verification item 1:
// create a same-name/same-spec test map, Discover must find it, Mark must
// write the SELF_BYPASS value for the socket cookie, Unmark must remove it.
func TestBackendDiscoverAndCookieRoundTrip(t *testing.T) {
	skipWithoutBPF(t)
	testMap := newTestSelfBypassMap(t)

	h, err := newBackend().Discover()
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	defer h.Close()

	_, raw := localSocket(t)
	cookie, err := readSocketCookie(raw)
	if err != nil {
		t.Skipf("SO_COOKIE unavailable: %v", err)
	}
	if cookie == 0 {
		t.Skip("empty SO_COOKIE")
	}

	if err := h.UpdateCookie(cookie, SelfBypassValue); err != nil {
		t.Fatalf("UpdateCookie: %v", err)
	}
	var value uint32
	if err := testMap.Lookup(cookie, &value); err != nil {
		t.Fatalf("Lookup after update: %v", err)
	}
	if value != SelfBypassValue {
		t.Fatalf("value = %d, want %d", value, SelfBypassValue)
	}

	if err := h.DeleteCookie(cookie); err != nil {
		t.Fatalf("DeleteCookie: %v", err)
	}
	if err := testMap.Lookup(cookie, &value); !errors.Is(err, ebpf.ErrKeyNotExist) {
		t.Fatalf("Lookup after delete: %v, want ErrKeyNotExist", err)
	}
}

// TestManagerEndToEnd drives the full Mark/Unmark path (pidfile + discovery +
// SO_COOKIE + map write) against the test map, using this process as the
// "core" generation.
func TestManagerEndToEnd(t *testing.T) {
	skipWithoutBPF(t)
	testMap := newTestSelfBypassMap(t)

	pidPath := t.TempDir() + "/mihomo.pid"
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewManager(pidPath, newBackend(), readSocketCookie, nil)

	_, raw := localSocket(t)
	if err := m.Mark(raw); err != nil {
		t.Fatalf("Mark: %v", err)
	}
	cookie, err := readSocketCookie(raw)
	if err != nil || cookie == 0 {
		t.Skipf("SO_COOKIE unavailable: %v", err)
	}
	var value uint32
	if err := testMap.Lookup(cookie, &value); err != nil {
		t.Fatalf("Lookup after Mark: %v", err)
	}
	if value != SelfBypassValue {
		t.Fatalf("value = %d, want %d", value, SelfBypassValue)
	}

	if err := m.Unmark(raw); err != nil {
		t.Fatalf("Unmark: %v", err)
	}
	if err := testMap.Lookup(cookie, &value); !errors.Is(err, ebpf.ErrKeyNotExist) {
		t.Fatalf("Lookup after Unmark: %v, want ErrKeyNotExist", err)
	}
}
