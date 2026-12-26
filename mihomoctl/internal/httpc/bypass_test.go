package httpc

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"testing"
	"time"
)

func listenLocal(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}

func dialVia(t *testing.T, dial func(context.Context, string, string) (net.Conn, error), addr string) net.Conn {
	t.Helper()
	conn, err := dial(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatalf("dial %s: %v", addr, err)
	}
	return conn
}

// TestDirectRouteDialContextIsUnmarkWrapped pins the task #030 wiring on the
// subscription direct route: DialContext must hand out unmark-wrapped conns
// (Mark happens in the Dialer Control hook before connect, Unmark on Close).
func TestDirectRouteDialContextIsUnmarkWrapped(t *testing.T) {
	ln := listenLocal(t)
	client := New(Options{
		Timeout: 2 * time.Second,
		DirectResolver: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		},
	})
	tr, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T, want *http.Transport", client.Transport)
	}
	conn := dialVia(t, tr.DialContext, ln.Addr().String())
	defer conn.Close()
	if _, ok := conn.(*unmarkConn); !ok {
		t.Fatalf("direct conn = %T, want *unmarkConn", conn)
	}
}

// TestClientDialContextIsUnmarkWrapped pins the shared Client path (rule-set
// and core downloads): same wiring as the direct subscription route.
func TestClientDialContextIsUnmarkWrapped(t *testing.T) {
	ln := listenLocal(t)
	c := Client(2 * time.Second)
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T, want *http.Transport", c.Transport)
	}
	conn := dialVia(t, tr.DialContext, ln.Addr().String())
	defer conn.Close()
	if _, ok := conn.(*unmarkConn); !ok {
		t.Fatalf("client conn = %T, want *unmarkConn", conn)
	}
}

// TestDirectRouteWithoutResolverDialContextIsUnmarkWrapped pins the task #030
// round-3 gap closure: httpc.New without DirectResolver — the fetchx rule-set
// direct route — must also hand out unmark-wrapped conns through the
// self-bypass dialer, instead of falling back to the unmarked default
// transport dialer (whose sockets stay intercepted while the core runs).
func TestDirectRouteWithoutResolverDialContextIsUnmarkWrapped(t *testing.T) {
	ln := listenLocal(t)
	client := New(Options{Timeout: 2 * time.Second})
	tr, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T, want *http.Transport", client.Transport)
	}
	conn := dialVia(t, tr.DialContext, ln.Addr().String())
	defer conn.Close()
	if _, ok := conn.(*unmarkConn); !ok {
		t.Fatalf("direct conn = %T, want *unmarkConn", conn)
	}
}

// TestProxyRouteDialContextStaysUnmarked pins the boundary of the fix: the
// explicit-proxy route keeps the clone's default dialer (no Control hook), so
// its conns are NOT unmark-wrapped. A loopback dial to the local mixed-port
// is served by the core as an explicit proxy and is never intercepted —
// marking it would be pointless, so New must not route it through the
// self-bypass dialer.
func TestProxyRouteDialContextStaysUnmarked(t *testing.T) {
	ln := listenLocal(t)
	client := New(Options{Timeout: 2 * time.Second, ProxyURL: ProxyURL(7890)})
	tr, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T, want *http.Transport", client.Transport)
	}
	if tr.DialContext == nil {
		return // nil DialContext = transport-internal default dialer: unmarked by definition
	}
	conn := dialVia(t, tr.DialContext, ln.Addr().String())
	defer conn.Close()
	if _, ok := conn.(*unmarkConn); ok {
		t.Fatal("proxy route conn must not be unmark-wrapped (no self-bypass marking)")
	}
}

// TestUnmarkConnCloseWithoutBackend pins host behavior: Close must succeed
// even where the self-bypass backend is unavailable (host tests, core
// stopped) — the Unmark step is always best-effort.
func TestUnmarkConnCloseWithoutBackend(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	c := &unmarkConn{Conn: a}
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// TestSelfBypassDialerKeepsDefaultTransportDialerShape pins that the shared
// dialer keeps http.DefaultTransport's timeout/keep-alive and adds only the
// Control hook — swapping it must not change dial timing semantics.
func TestSelfBypassDialerKeepsDefaultTransportDialerShape(t *testing.T) {
	d := selfBypassDialer()
	if d.Timeout != 30*time.Second || d.KeepAlive != 30*time.Second {
		t.Fatalf("dialer timeout=%v keepAlive=%v, want 30s/30s", d.Timeout, d.KeepAlive)
	}
	if d.Control == nil {
		t.Fatal("dialer Control hook missing")
	}
}
