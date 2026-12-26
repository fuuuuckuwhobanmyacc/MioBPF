package sbypass

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"testing"
)

// markCall records one UpdateCookie invocation.
type markCall struct {
	cookie uint64
	value  uint32
}

type fakeHandle struct {
	mu        sync.Mutex
	updates   []markCall
	deletes   []uint64
	updateErr error
	deleteErr error
	closed    int
}

func (h *fakeHandle) UpdateCookie(cookie uint64, value uint32) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.updates = append(h.updates, markCall{cookie: cookie, value: value})
	return h.updateErr
}

func (h *fakeHandle) DeleteCookie(cookie uint64) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.deletes = append(h.deletes, cookie)
	return h.deleteErr
}

func (h *fakeHandle) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed++
	return nil
}

func (h *fakeHandle) snapshot() (updates []markCall, deletes []uint64, closed int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]markCall(nil), h.updates...), append([]uint64(nil), h.deletes...), h.closed
}

type fakeBackend struct {
	mu          sync.Mutex
	handles     []*fakeHandle
	discoverErr error
	discovers   int
}

func (b *fakeBackend) Discover() (Handle, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.discovers++
	if b.discoverErr != nil {
		return nil, b.discoverErr
	}
	if len(b.handles) == 0 {
		return nil, errors.New("fakeBackend: no prepared handle")
	}
	h := b.handles[0]
	b.handles = b.handles[1:]
	return h, nil
}

func constCookie(c uint64, err error) CookieReader {
	return func(syscall.RawConn) (uint64, error) { return c, err }
}

func writePIDFile(t *testing.T, path string, pid int) {
	t.Helper()
	if err := os.WriteFile(path, []byte(strconv.Itoa(pid)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newTestManager(t *testing.T, b Backend, cookie CookieReader, log func(error)) (*Manager, string) {
	t.Helper()
	pidPath := filepath.Join(t.TempDir(), "mihomo.pid")
	writePIDFile(t, pidPath, 4242)
	return NewManager(pidPath, b, cookie, log), pidPath
}

func TestMarkRegistersCookieWithSelfBypassValue(t *testing.T) {
	h := &fakeHandle{}
	b := &fakeBackend{handles: []*fakeHandle{h}}
	var logs int
	m, _ := newTestManager(t, b, constCookie(0x1234, nil), func(error) { logs++ })

	if err := m.Mark(nil); err != nil {
		t.Fatalf("Mark: %v", err)
	}
	updates, _, _ := h.snapshot()
	if len(updates) != 1 || updates[0] != (markCall{cookie: 0x1234, value: SelfBypassValue}) {
		t.Fatalf("updates = %v, want exactly one {0x1234, %d}", updates, SelfBypassValue)
	}

	// Same core generation: the fd cache must serve the second mark without
	// rediscovering.
	if err := m.Mark(nil); err != nil {
		t.Fatalf("Mark again: %v", err)
	}
	b.mu.Lock()
	discovers := b.discovers
	b.mu.Unlock()
	if discovers != 1 {
		t.Fatalf("discovers = %d, want 1 (fd cache)", discovers)
	}
	updates, _, _ = h.snapshot()
	if len(updates) != 2 {
		t.Fatalf("updates = %d, want 2", len(updates))
	}
	if logs != 0 {
		t.Fatalf("degradation logged %d times, want 0", logs)
	}
}

func TestMarkWithoutCorePidFileDegrades(t *testing.T) {
	h := &fakeHandle{}
	b := &fakeBackend{handles: []*fakeHandle{h}}
	m := NewManager(filepath.Join(t.TempDir(), "missing.pid"), b, constCookie(1, nil), nil)

	err := m.Mark(nil)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Mark err = %v, want ErrUnavailable", err)
	}
	b.mu.Lock()
	discovers := b.discovers
	b.mu.Unlock()
	if discovers != 0 {
		t.Fatalf("discovers = %d, want 0 (no core, no enumeration)", discovers)
	}
}

func TestMarkRediscoversWhenCorePidChanges(t *testing.T) {
	h1, h2 := &fakeHandle{}, &fakeHandle{}
	b := &fakeBackend{handles: []*fakeHandle{h1, h2}}
	pidPath := filepath.Join(t.TempDir(), "mihomo.pid")
	writePIDFile(t, pidPath, 100)
	m := NewManager(pidPath, b, constCookie(7, nil), nil)

	if err := m.Mark(nil); err != nil {
		t.Fatalf("Mark pid=100: %v", err)
	}
	// Core restarted with a new pid: the cached map must be dropped and a
	// fresh one discovered.
	writePIDFile(t, pidPath, 200)
	if err := m.Mark(nil); err != nil {
		t.Fatalf("Mark pid=200: %v", err)
	}

	b.mu.Lock()
	discovers := b.discovers
	b.mu.Unlock()
	if discovers != 2 {
		t.Fatalf("discovers = %d, want 2 (pid invalidation)", discovers)
	}
	_, _, closed1 := h1.snapshot()
	if closed1 != 1 {
		t.Fatalf("old handle closed = %d, want 1", closed1)
	}
	u1, _, _ := h1.snapshot()
	u2, _, _ := h2.snapshot()
	if len(u1) != 1 || len(u2) != 1 {
		t.Fatalf("updates per generation = %d/%d, want 1/1", len(u1), len(u2))
	}
}

func TestMarkRediscoversOnceOnStaleFd(t *testing.T) {
	stale := &fakeHandle{updateErr: syscall.EBADF}
	fresh := &fakeHandle{}
	b := &fakeBackend{handles: []*fakeHandle{stale, fresh}}
	pidPath := filepath.Join(t.TempDir(), "mihomo.pid")
	writePIDFile(t, pidPath, 300)
	m := NewManager(pidPath, b, constCookie(9, nil), nil)

	// A pid-reused core generation leaves the cached fd dead: EBADF must
	// trigger exactly one discard+rediscover+retry, then succeed.
	if err := m.Mark(nil); err != nil {
		t.Fatalf("Mark with stale fd: %v", err)
	}
	b.mu.Lock()
	discovers := b.discovers
	b.mu.Unlock()
	if discovers != 2 {
		t.Fatalf("discovers = %d, want 2 (stale fd retry)", discovers)
	}
	_, _, closedStale := stale.snapshot()
	if closedStale != 1 {
		t.Fatalf("stale handle closed = %d, want 1", closedStale)
	}
	uFresh, _, _ := fresh.snapshot()
	if len(uFresh) != 1 {
		t.Fatalf("fresh updates = %d, want 1", len(uFresh))
	}
}

func TestMarkStaleFdTwiceFailsAfterOneRetry(t *testing.T) {
	stale := &fakeHandle{updateErr: syscall.EBADF}
	alsoStale := &fakeHandle{updateErr: syscall.EBADF}
	b := &fakeBackend{handles: []*fakeHandle{stale, alsoStale}}
	pidPath := filepath.Join(t.TempDir(), "mihomo.pid")
	writePIDFile(t, pidPath, 301)
	m := NewManager(pidPath, b, constCookie(9, nil), nil)

	if err := m.Mark(nil); err == nil {
		t.Fatal("Mark must fail when rediscovery still yields a dead fd")
	}
	b.mu.Lock()
	discovers := b.discovers
	b.mu.Unlock()
	if discovers != 2 {
		t.Fatalf("discovers = %d, want 2 (retry happens exactly once)", discovers)
	}
}

func TestMarkEmptyCookieDegrades(t *testing.T) {
	h := &fakeHandle{}
	b := &fakeBackend{handles: []*fakeHandle{h}}
	m, _ := newTestManager(t, b, constCookie(0, nil), nil)

	err := m.Mark(nil)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Mark err = %v, want ErrUnavailable", err)
	}
	updates, _, _ := h.snapshot()
	if len(updates) != 0 {
		t.Fatalf("updates = %d, want 0 (empty cookie must not write)", len(updates))
	}
}

func TestUnmarkDeletesCookie(t *testing.T) {
	h := &fakeHandle{}
	b := &fakeBackend{handles: []*fakeHandle{h}}
	m, _ := newTestManager(t, b, constCookie(7, nil), nil)

	if err := m.Mark(nil); err != nil {
		t.Fatalf("Mark: %v", err)
	}
	if err := m.Unmark(nil); err != nil {
		t.Fatalf("Unmark: %v", err)
	}
	_, deletes, _ := h.snapshot()
	if len(deletes) != 1 || deletes[0] != 7 {
		t.Fatalf("deletes = %v, want [7]", deletes)
	}
}

func TestUnmarkWithoutCoreClosesCachedHandle(t *testing.T) {
	h := &fakeHandle{}
	b := &fakeBackend{handles: []*fakeHandle{h}}
	m, pidPath := newTestManager(t, b, constCookie(7, nil), nil)

	if err := m.Mark(nil); err != nil {
		t.Fatalf("Mark: %v", err)
	}
	// Core stopped: pidfile gone. Unmark degrades and releases the cached fd
	// so the dead core's map reference is not held.
	if err := os.Remove(pidPath); err != nil {
		t.Fatal(err)
	}
	err := m.Unmark(nil)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Unmark err = %v, want ErrUnavailable", err)
	}
	_, _, closed := h.snapshot()
	if closed != 1 {
		t.Fatalf("handle closed = %d, want 1", closed)
	}
}

func TestUnsupportedWithoutBackend(t *testing.T) {
	pidPath := filepath.Join(t.TempDir(), "mihomo.pid")
	writePIDFile(t, pidPath, 1)
	m := NewManager(pidPath, nil, nil, nil)

	if err := m.Mark(nil); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Mark err = %v, want ErrUnsupported", err)
	}
	if err := m.Unmark(nil); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Unmark err = %v, want ErrUnsupported", err)
	}
}

func TestDegradationLoggedOnceAndRetried(t *testing.T) {
	b := &fakeBackend{discoverErr: errors.New("enumeration denied")}
	var logs int
	m, _ := newTestManager(t, b, constCookie(1, nil), func(error) { logs++ })

	if err := m.Mark(nil); err == nil {
		t.Fatal("Mark must fail when discovery fails")
	}
	if err := m.Mark(nil); err == nil {
		t.Fatal("Mark must fail again (no negative cache: retry allowed)")
	}
	b.mu.Lock()
	discovers := b.discovers
	b.mu.Unlock()
	if discovers != 2 {
		t.Fatalf("discovers = %d, want 2 (failure is retried)", discovers)
	}
	if logs != 1 {
		t.Fatalf("logs = %d, want 1 (degradation logged once per process)", logs)
	}
}

func TestConcurrentMarkUnmarkIsSafe(t *testing.T) {
	h := &fakeHandle{}
	b := &fakeBackend{handles: []*fakeHandle{h}}
	m, _ := newTestManager(t, b, constCookie(9, nil), nil)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = m.Mark(nil)
			_ = m.Unmark(nil)
		}()
	}
	wg.Wait()

	updates, deletes, _ := h.snapshot()
	if len(updates) != 8 || len(deletes) != 8 {
		t.Fatalf("updates=%d deletes=%d, want 8/8", len(updates), len(deletes))
	}
}
