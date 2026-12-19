package httpc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDirectClientResolvesHostnameAndKeepsHost(t *testing.T) {
	var gotHost atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost.Store(r.Host)
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	target := "http://sub.invalid:" + u.Port() + "/sub"
	var resolves int32
	client := New(Options{
		Timeout: 2 * time.Second,
		DirectResolver: func(_ context.Context, host string) ([]netip.Addr, error) {
			if host != "sub.invalid" {
				t.Fatalf("resolver host = %q, want sub.invalid", host)
			}
			atomic.AddInt32(&resolves, 1)
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		},
	})
	defer client.CloseIdleConnections()
	resp, err := client.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "ok" || atomic.LoadInt32(&resolves) != 1 {
		t.Fatalf("body=%q resolves=%d", body, atomic.LoadInt32(&resolves))
	}
	if gotHost.Load() != "sub.invalid:"+u.Port() {
		t.Fatalf("server saw Host %v, want original hostname and port", gotHost.Load())
	}
}

func TestDirectClientDoesNotResolveIPLiteral(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()
	var resolves int32
	client := New(Options{
		Timeout: 2 * time.Second,
		DirectResolver: func(context.Context, string) ([]netip.Addr, error) {
			atomic.AddInt32(&resolves, 1)
			return nil, errors.New("must not resolve an IP literal")
		},
	})
	defer client.CloseIdleConnections()
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if atomic.LoadInt32(&resolves) != 0 {
		t.Fatalf("resolver called %d times for IP literal", resolves)
	}
}

func TestProxyModeDoesNotUseDirectResolver(t *testing.T) {
	var proxyRequests, resolves int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&proxyRequests, 1)
		if r.Host != "sub.invalid" {
			t.Errorf("proxy saw Host %q, want original target", r.Host)
		}
		_, _ = io.WriteString(w, "proxied")
	}))
	defer proxy.Close()
	proxyURL, _ := url.Parse(proxy.URL)
	client := New(Options{
		Timeout:  2 * time.Second,
		ProxyURL: proxyURL,
		DirectResolver: func(context.Context, string) ([]netip.Addr, error) {
			atomic.AddInt32(&resolves, 1)
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		},
	})
	defer client.CloseIdleConnections()
	resp, err := client.Get("http://sub.invalid/sub")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "proxied" || atomic.LoadInt32(&proxyRequests) != 1 || atomic.LoadInt32(&resolves) != 0 {
		t.Fatalf("body=%q proxy=%d resolves=%d", body, proxyRequests, resolves)
	}
}

func TestDirectClientReportsResolverFailure(t *testing.T) {
	sentinel := errors.New("resolver unavailable")
	client := New(Options{
		Timeout: 2 * time.Second,
		DirectResolver: func(context.Context, string) ([]netip.Addr, error) {
			return nil, sentinel
		},
	})
	defer client.CloseIdleConnections()
	_, err := client.Get("http://unresolved.invalid/sub")
	if err == nil || !errors.Is(err, sentinel) || !strings.Contains(err.Error(), "unresolved.invalid") {
		t.Fatalf("error = %v, want wrapped resolver failure naming the host", err)
	}
}

func TestDirectDialerTriesEveryResolvedAddress(t *testing.T) {
	first := netip.MustParseAddr("192.0.2.10")
	second := netip.MustParseAddr("192.0.2.11")
	v6 := netip.MustParseAddr("2001:db8::10")
	resolver := func(_ context.Context, host string) ([]netip.Addr, error) {
		if host != "sub.invalid" {
			t.Fatalf("resolver host = %q", host)
		}
		// Duplicates and an invalid zero address must be ignored; the valid
		// candidates are still tried in order.
		return []netip.Addr{first, first, {}, second, v6}, nil
	}
	var attempts []string
	dial := func(_ context.Context, network, addr string) (net.Conn, error) {
		if network != "tcp" {
			t.Fatalf("network = %q", network)
		}
		attempts = append(attempts, addr)
		if len(attempts) < 3 {
			return nil, errors.New("simulated dial failure")
		}
		c1, c2 := net.Pipe()
		t.Cleanup(func() { _ = c2.Close() })
		return c1, nil
	}
	dialer := newDirectDialer(resolver, dial)
	conn, err := dialer(context.Background(), "tcp", "sub.invalid:443")
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	want := []string{"192.0.2.10:443", "192.0.2.11:443", "[2001:db8::10]:443"}
	if len(attempts) != len(want) {
		t.Fatalf("attempts = %v, want %v", attempts, want)
	}
	for i := range want {
		if attempts[i] != want[i] {
			t.Fatalf("attempts = %v, want %v", attempts, want)
		}
	}
}

func TestDirectDialerPreservesTLSNameFromOriginalURL(t *testing.T) {
	var wantHost string
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil {
			t.Error("request did not use TLS")
		} else if r.TLS.ServerName != "example.com" {
			t.Errorf("TLS SNI = %q, want example.com", r.TLS.ServerName)
		}
		if r.Host != wantHost {
			t.Errorf("Host = %q, want %q", r.Host, wantHost)
		}
		_, _ = io.WriteString(w, "ok")
	}))
	srv.StartTLS()
	defer srv.Close()
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	wantHost = "example.com:" + port
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	dialer := newDirectDialer(
		func(_ context.Context, host string) ([]netip.Addr, error) {
			if host != "example.com" {
				t.Fatalf("resolver host = %q", host)
			}
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		},
		(&net.Dialer{Timeout: 2 * time.Second}).DialContext,
	)
	tr := &http.Transport{DialContext: dialer, TLSClientConfig: &tls.Config{RootCAs: pool}}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 2 * time.Second}
	resp, err := client.Get("https://example.com:" + port + "/sub")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func TestDirectDialerUsesConfiguredAttemptTimeout(t *testing.T) {
	resolver := func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("192.0.2.10")}, nil
	}
	var got time.Duration
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("dial context has no deadline")
		}
		got = time.Until(deadline)
		return nil, errors.New("simulated dial failure")
	}
	dialer := newDirectDialerWithTimeout(resolver, dial, 10*time.Second)
	if _, err := dialer(context.Background(), "tcp", "sub.invalid:443"); err == nil {
		t.Fatal("expected dial to fail")
	}
	if got < 8*time.Second {
		t.Fatalf("attempt deadline = %v, want ~10s (hard-coded 5s cap still applied?)", got)
	}

	// A non-positive value keeps the historical 5s default per address.
	dialer = newDirectDialerWithTimeout(resolver, dial, 0)
	if _, err := dialer(context.Background(), "tcp", "sub.invalid:443"); err == nil {
		t.Fatal("expected dial to fail")
	}
	if got < 4*time.Second || got > 6*time.Second {
		t.Fatalf("zero attemptTimeout deadline = %v, want ~5s default", got)
	}
}
