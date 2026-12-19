package fetchx

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mihomoctl/internal/paths"
)

func testPaths(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	p := paths.Paths{
		ModuleDir:  filepath.Join(root, "module"),
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
	}
	if err := p.EnsureDataDirs(); err != nil {
		t.Fatalf("EnsureDataDirs: %v", err)
	}
	return p
}

func writeMixedPort(t *testing.T, p paths.Paths, rawURL string) {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse proxy URL: %v", err)
	}
	var port int
	if _, err := fmt.Sscanf(u.Port(), "%d", &port); err != nil {
		t.Fatalf("parse proxy port: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(p.RuntimeConfig()), 0o755); err != nil {
		t.Fatalf("mkdir runtime: %v", err)
	}
	data := []byte(fmt.Sprintf("mixed-port: %d\n", port))
	if err := os.WriteFile(p.RuntimeConfig(), data, 0o600); err != nil {
		t.Fatalf("write runtime config: %v", err)
	}
}

func TestGetAutoDirectSuccess(t *testing.T) {
	p := testPaths(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("direct-payload"))
	}))
	defer srv.Close()
	data, mode, err := GetAuto(p, srv.URL, Options{DirectTimeout: 2 * time.Second, MaxBytes: 1024})
	if err != nil {
		t.Fatalf("GetAuto: %v", err)
	}
	if mode != "direct" || string(data) != "direct-payload" {
		t.Fatalf("mode=%q data=%q", mode, data)
	}
}

func TestGetAutoFallsBackToLocalMixedProxy(t *testing.T) {
	p := testPaths(t)
	var proxied atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied.Add(1)
		_, _ = w.Write([]byte("proxy-payload"))
	}))
	defer proxySrv.Close()
	writeMixedPort(t, p, proxySrv.URL)

	// Port 1 on localhost refuses connections immediately -> retryable failure.
	data, mode, err := GetAuto(p, "http://127.0.0.1:1/rule.mrs", Options{
		DirectTimeout: 400 * time.Millisecond,
		ProxyTimeout:  2 * time.Second,
		MaxBytes:      1024,
	})
	if err != nil {
		t.Fatalf("GetAuto fallback: %v", err)
	}
	if mode != "proxy" || string(data) != "proxy-payload" || proxied.Load() != 1 {
		t.Fatalf("mode=%q data=%q proxied=%d", mode, data, proxied.Load())
	}
}

func TestGetAutoDoesNotRetryHTTPStatus(t *testing.T) {
	p := testPaths(t)
	var proxied atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied.Add(1)
		_, _ = w.Write([]byte("should-not-be-used"))
	}))
	defer proxySrv.Close()
	writeMixedPort(t, p, proxySrv.URL)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	_, _, err := GetAuto(p, srv.URL, Options{DirectTimeout: 2 * time.Second, ProxyTimeout: 2 * time.Second, MaxBytes: 1024})
	if err == nil {
		t.Fatalf("expected HTTP 404 error")
	}
	if !strings.Contains(err.Error(), "404") {
		t.Fatalf("error does not mention status: %v", err)
	}
	if proxied.Load() != 0 {
		t.Fatalf("HTTP status error must not retry via proxy, proxied=%d", proxied.Load())
	}
}

func TestGetAutoDisableProxyDoesNotFallback(t *testing.T) {
	p := testPaths(t)
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("proxy must not be used when DisableProxy is set")
		_, _ = w.Write([]byte("proxy-payload"))
	}))
	defer proxySrv.Close()
	writeMixedPort(t, p, proxySrv.URL)
	_, _, err := GetAuto(p, "http://127.0.0.1:1/x", Options{DirectTimeout: 300 * time.Millisecond, DisableProxy: true, MaxBytes: 1024})
	if err == nil {
		t.Fatalf("expected direct failure")
	}
}
