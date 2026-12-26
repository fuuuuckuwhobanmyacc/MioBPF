// Package sbypass registers mihomoctl's own outbound sockets in the running
// mihomo core's eBPF self-bypass map so direct mihomoctl egress (subscription
// fetches, rule-set and core downloads) is not intercepted by the core's
// hooks. This is task #030, plan A from task #029 round 3: only mihomoctl
// changes; the core fork is untouched.
//
// The map (sb_self_sockets: LRU_HASH, key = u64 socket cookie, value = u32
// metadata, SELF_BYPASS bit = 1) belongs to the core process and is not
// pinned, so it is discovered by enumerating BPF map ids and matching the
// fork's ABI. Discovery requires CAP_BPF/CAP_SYS_ADMIN — mihomoctl runs as
// root on device; other callers simply never find the map. Every failure mode
// (core stopped, map missing, spec changed by a future fork, permission
// denied) degrades silently: sockets stay unmarked and traffic behaves
// exactly as before the feature existed.
package sbypass

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"mihomoctl/internal/logx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/redact"
)

const (
	// MapName is the fork's self-bypass map name
	// (common/ebpf/self_bypass.go: Name "sb_self_sockets").
	MapName = "sb_self_sockets"
	// KeySize is the map key size in bytes (u64 socket cookie).
	KeySize = 8
	// ValueSize is the map value size in bytes (u32 metadata).
	ValueSize = 4
	// SelfBypassValue is SB_EBPF_SOCKET_METADATA_SELF_BYPASS (abi.go: 1<<0),
	// the exact value the core's own RegisterSocket writes.
	SelfBypassValue uint32 = 1
)

var (
	// ErrUnavailable means marking is not possible right now: the core is not
	// running, the map was not found, or its spec no longer matches. Callers
	// degrade silently — this never breaks a fetch.
	ErrUnavailable = errors.New("sbypass: self-bypass map unavailable")
	// ErrUnsupported means the platform has no BPF path (non-Linux builds).
	ErrUnsupported = errors.New("sbypass: Linux BPF backend required")
)

// Handle is an opened self-bypass map.
type Handle interface {
	// UpdateCookie writes value for the socket cookie (BPF_MAP_UPDATE_ELEM).
	UpdateCookie(cookie uint64, value uint32) error
	// DeleteCookie removes the cookie's entry (BPF_MAP_DELETE_ELEM).
	DeleteCookie(cookie uint64) error
	// Close releases the map descriptor.
	Close() error
}

// Backend discovers the core's self-bypass map. The Linux implementation
// enumerates BPF map ids via the cilium/ebpf public API (already a module
// dependency, same library the core fork uses for this very map); unit tests
// inject fakes.
type Backend interface {
	Discover() (Handle, error)
}

// CookieReader reads a socket's SO_COOKIE from a raw conn. The Linux
// implementation mirrors the core's RegisterSocket (one getsockopt per
// socket); off Linux it reports ErrUnsupported.
type CookieReader func(raw syscall.RawConn) (uint64, error)

// Manager keeps the discovered map descriptor cached and invalidates it by
// core pid (pidfile), so a core restart triggers a fresh discovery. Safe for
// concurrent use.
type Manager struct {
	pidFile        string
	backend        Backend
	readCookie     CookieReader
	logDegradation func(error)

	mu     sync.Mutex
	handle Handle
	pid    int
	logged bool
}

// NewManager wires a Manager for tests; production code uses Default.
func NewManager(pidFile string, backend Backend, readCookie CookieReader, logDegradation func(error)) *Manager {
	return &Manager{pidFile: pidFile, backend: backend, readCookie: readCookie, logDegradation: logDegradation}
}

var (
	defaultOnce    sync.Once
	defaultManager *Manager
)

// Default returns the process-wide manager backed by the production pidfile
// and the platform backend.
func Default() *Manager {
	defaultOnce.Do(func() {
		p := paths.Load()
		defaultManager = NewManager(p.PidFile(), newBackend(), readSocketCookie, degradationLogger(p))
	})
	return defaultManager
}

// degradationLogger writes one bounded diagnostic line per process when map
// discovery fails while a core pidfile exists (the real degradation case:
// core running but map missing / spec changed / permissions denied).
func degradationLogger(p paths.Paths) func(error) {
	var once sync.Once
	return func(err error) {
		once.Do(func() {
			_ = logx.AppendLine(p.OperationLog(),
				redact.String(logx.Event("self-bypass", "socket marking unavailable, direct egress stays intercepted: %v", err)),
				logx.DefaultMaxBytes, logx.DefaultKeep)
		})
	}
}

// Mark registers raw's socket in the self-bypass map before its connect. It
// returns an error (never panics) when marking is impossible; callers treat
// any error as "stay unmarked" and proceed.
func (m *Manager) Mark(raw syscall.RawConn) error {
	if m == nil || m.backend == nil || m.readCookie == nil {
		return ErrUnsupported
	}
	pid, ok := m.corePID()
	if !ok {
		m.discardHandle()
		return fmt.Errorf("sbypass: no running core (%s): %w", m.pidFile, ErrUnavailable)
	}
	h, err := m.handleFor(pid)
	if err != nil {
		return err
	}
	cookie, err := m.readCookie(raw)
	if err != nil {
		return err
	}
	if cookie == 0 {
		return fmt.Errorf("sbypass: socket returned an empty cookie: %w", ErrUnavailable)
	}
	err = h.UpdateCookie(cookie, SelfBypassValue)
	if isBadFD(err) {
		// The cached map died with a core restart (pid reuse makes the cached
		// pid look valid): drop it and rediscover once before giving up.
		m.discardHandle()
		if h2, derr := m.handleFor(pid); derr == nil {
			err = h2.UpdateCookie(cookie, SelfBypassValue)
		}
	}
	if err != nil {
		return fmt.Errorf("sbypass: mark socket: %w", err)
	}
	return nil
}

// Unmark removes raw's socket entry from the self-bypass map. An empty cookie
// or a missing entry is a no-op, mirroring the core's UnregisterSocket.
func (m *Manager) Unmark(raw syscall.RawConn) error {
	if m == nil || m.backend == nil || m.readCookie == nil {
		return ErrUnsupported
	}
	pid, ok := m.corePID()
	if !ok {
		m.discardHandle()
		return fmt.Errorf("sbypass: no running core (%s): %w", m.pidFile, ErrUnavailable)
	}
	h, err := m.handleFor(pid)
	if err != nil {
		return err
	}
	cookie, err := m.readCookie(raw)
	if err != nil {
		return err
	}
	if cookie == 0 {
		return nil
	}
	err = h.DeleteCookie(cookie)
	if isBadFD(err) {
		m.discardHandle()
		if h2, derr := m.handleFor(pid); derr == nil {
			err = h2.DeleteCookie(cookie)
		}
	}
	if err != nil {
		return fmt.Errorf("sbypass: unmark socket: %w", err)
	}
	return nil
}

// DialControl is a net.Dialer.Control hook: best-effort registration of the
// new socket before connect. It never fails — every degradation is a silent
// no-op so the dial proceeds exactly as before.
func DialControl(_, _ string, raw syscall.RawConn) error {
	_ = Default().Mark(raw)
	return nil
}

// UnmarkConn best-effort removes the socket behind conn from the self-bypass
// map. Connections without a syscall conn (or platforms without the backend)
// are no-ops.
func UnmarkConn(c net.Conn) {
	sc, ok := c.(syscall.Conn)
	if !ok {
		return
	}
	raw, err := sc.SyscallConn()
	if err != nil {
		return
	}
	_ = Default().Unmark(raw)
}

// corePID reads the core pid from the pidfile. Missing file or unparsable
// content means "no core" (degrade, never guess).
func (m *Manager) corePID() (int, bool) {
	data, err := os.ReadFile(m.pidFile)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	return pid, true
}

// handleFor returns the cached map for pid, discovering it when the cache is
// empty or belongs to another core generation. Discovery failures are logged
// once per process and retried on the next call (no negative cache: a core
// that is still starting must not be pinned to "unavailable").
func (m *Manager) handleFor(pid int) (Handle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.handle != nil && m.pid == pid {
		return m.handle, nil
	}
	m.closeHandleLocked()
	h, err := m.backend.Discover()
	if err != nil {
		if m.logDegradation != nil && !m.logged && !errors.Is(err, ErrUnsupported) {
			m.logged = true
			m.logDegradation(err)
		}
		return nil, err
	}
	m.handle = h
	m.pid = pid
	return h, nil
}

func (m *Manager) discardHandle() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closeHandleLocked()
}

func (m *Manager) closeHandleLocked() {
	if m.handle != nil {
		_ = m.handle.Close()
		m.handle = nil
		m.pid = 0
	}
}

func isBadFD(err error) bool { return errors.Is(err, syscall.EBADF) }
