package httpc

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func writeTestCA(t *testing.T, dir, name string) *x509.Certificate {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "mihomoctl-test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := os.WriteFile(filepath.Join(dir, name), pemBytes, 0o644); err != nil {
		t.Fatalf("write certificate: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}
	return cert
}

func TestAppendCertDirsLoadsPEM(t *testing.T) {
	dir := t.TempDir()
	cert := writeTestCA(t, dir, "ca.pem")
	// Non-certificate files, subdirectories, and missing directories are skipped.
	if err := os.WriteFile(filepath.Join(dir, "README"), []byte("not a certificate"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}

	pool := x509.NewCertPool()
	appendCertDirs(pool, []string{dir, filepath.Join(dir, "missing")})
	if _, err := cert.Verify(x509.VerifyOptions{Roots: pool, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}}); err != nil {
		t.Fatalf("certificate from CA directory was not trusted: %v", err)
	}
}

func TestClientUsesSystemAndAndroidRootPool(t *testing.T) {
	c := Client(7 * time.Second)
	if c.Timeout != 7*time.Second {
		t.Fatalf("timeout = %v, want 7s", c.Timeout)
	}
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport type = %T, want *http.Transport", c.Transport)
	}
	if tr.TLSClientConfig == nil || tr.TLSClientConfig.RootCAs == nil {
		t.Fatal("client transport has no root CA pool")
	}
}

func TestClientsCarryRedirectPolicy(t *testing.T) {
	if Client(5*time.Second).CheckRedirect == nil {
		t.Fatal("Client() has no CheckRedirect policy")
	}
	if New(Options{}).CheckRedirect == nil {
		t.Fatal("New() has no CheckRedirect policy")
	}
}

// TestRedirectCrossHostStripsCustomHeaders covers the M4 leak: a subscription
// URL that redirects to another host must not carry custom headers (tokens,
// custom auth) there. Go's default forwards custom headers unconditionally, so
// this test fails without the checkRedirect policy.
func TestRedirectCrossHostStripsCustomHeaders(t *testing.T) {
	dst := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "UA=%s|X-Test=%s", r.Header.Get("User-Agent"), r.Header.Get("X-Test"))
	}))
	defer dst.Close()
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, dst.URL+"/sub.yaml", http.StatusFound)
	}))
	defer src.Close()

	c := Client(10 * time.Second)
	req, err := http.NewRequest(http.MethodGet, src.URL+"/sub.yaml", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("X-Test", "tok-value")
	req.Header.Set("User-Agent", "mihomoctl-test/1.0")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Body.Close()
	body, err := readAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(body) != "UA=mihomoctl-test/1.0|X-Test=" {
		t.Fatalf("destination saw %q, want User-Agent kept and X-Test stripped", body)
	}
}

func TestRedirectSameHostKeepsHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		fmt.Fprintf(w, "UA=%s|X-Test=%s", r.Header.Get("User-Agent"), r.Header.Get("X-Test"))
	}))
	defer srv.Close()

	c := Client(10 * time.Second)
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/start", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("X-Test", "tok-value")
	req.Header.Set("User-Agent", "mihomoctl-test/1.0")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Body.Close()
	body, err := readAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(body) != "UA=mihomoctl-test/1.0|X-Test=tok-value" {
		t.Fatalf("same-host redirect dropped headers: %q", body)
	}
}

// TestRedirectCapRefusesEleventhHop pins the hop cap: the server redirects
// forever, so without a cap the client would spin. Exactly MaxRedirects
// redirects are followed (initial + 10 requests reach the server) and the 11th
// is refused with an error.
func TestRedirectCapRefusesEleventhHop(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Redirect(w, r, "http://"+r.Host+"/loop", http.StatusFound)
	}))
	defer srv.Close()

	c := Client(10 * time.Second)
	_, err := c.Get(srv.URL + "/loop")
	if err == nil {
		t.Fatal("expected redirect-cap error, got nil")
	}
	if !strings.Contains(err.Error(), "stopped after") {
		t.Fatalf("error = %v, want redirect-cap message", err)
	}
	if got := hits.Load(); got != MaxRedirects+1 {
		t.Fatalf("server hit %d times, want %d (initial + %d redirects)", got, MaxRedirects+1, MaxRedirects)
	}
}

// TestRedirectRefusesHTTPSDowngrade covers the cleartext-leak guard: an https
// subscription URL that redirects to http must fail before the plain host is
// ever contacted.
func TestRedirectRefusesHTTPSDowngrade(t *testing.T) {
	var plainHits atomic.Int64
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plainHits.Add(1)
		_, _ = w.Write([]byte("plain"))
	}))
	defer plain.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/sub.yaml", http.StatusFound)
	}))
	defer secure.Close()

	c := Client(10 * time.Second)
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport type = %T, want *http.Transport", c.Transport)
	}
	// Trust only the test server's own certificate (a fresh pool, so the
	// process-wide cached pool is not mutated for other tests).
	pool := x509.NewCertPool()
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: secure.Certificate().Raw})
	if !pool.AppendCertsFromPEM(certPEM) {
		t.Fatal("append test certificate")
	}
	tr.TLSClientConfig.RootCAs = pool

	_, err := c.Get(secure.URL + "/sub.yaml")
	if err == nil {
		t.Fatal("expected https->http refusal, got nil")
	}
	if !strings.Contains(err.Error(), "refusing https -> http") {
		t.Fatalf("error = %v, want downgrade refusal", err)
	}
	if got := plainHits.Load(); got != 0 {
		t.Fatalf("plain host contacted %d times, want 0", got)
	}
}

func readAll(body io.ReadCloser) ([]byte, error) {
	defer body.Close()
	return io.ReadAll(body)
}
