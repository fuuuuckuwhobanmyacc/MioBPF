// Package httpc builds the shared outbound HTTP client used for downloads
// (rule sets, subscriptions, and core binaries).
//
// The module builds mihomoctl with GOOS=linux. In that build Go's
// crypto/x509 only searches generic Linux certificate locations, so Android's
// system CA directories are never read and HTTPS verification fails on the
// device. Load those directories explicitly while still honoring an explicit
// SSL_CERT_DIR / SSL_CERT_FILE from the user.
package httpc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"mihomoctl/internal/sbypass"
)

// androidCertDirs are the Android system CA stores, newest location first.
var androidCertDirs = []string{
	"/apex/com.android.conscrypt/cacerts", // Android 14+ updated system roots
	"/system/etc/security/cacerts",        // classic Android system roots
}

var (
	certPoolOnce   sync.Once
	cachedCertPool *x509.CertPool
)

func loadCertPool() *x509.CertPool {
	// Android exposes ~300 PEM files across the two system stores. Reading and
	// parsing them on every httpc.New() is pure overhead within one process, so
	// build the pool once and reuse it. SSL_CERT_DIR / SSL_CERT_FILE are
	// process-level settings and do not change during mihomoctl's lifetime.
	certPoolOnce.Do(func() {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		// Go's default loading already honored SSL_CERT_DIR / SSL_CERT_FILE above;
		// do not add Android's directories on top of an explicit user choice.
		if os.Getenv("SSL_CERT_DIR") == "" && os.Getenv("SSL_CERT_FILE") == "" {
			appendCertDirs(pool, androidCertDirs)
		}
		cachedCertPool = pool
	})
	return cachedCertPool
}

func appendCertDirs(pool *x509.CertPool, dirs []string) {
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			pemBytes, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			pool.AppendCertsFromPEM(pemBytes)
		}
	}
}

// MaxRedirects caps redirect hops for subscription / rule-set fetches: a URL
// that keeps bouncing must not spin a short-lived CLI forever.
const MaxRedirects = 10

// checkRedirect is the shared redirect policy for Client and New:
//   - at most MaxRedirects hops (the 11th is refused);
//   - https -> http downgrades are refused, so a TLS subscription URL can
//     never be silently continued in cleartext;
//   - cross-host redirects drop every header except User-Agent, so custom
//     subscription headers (tokens, custom auth) never reach another host.
//     Go's default only strips Authorization/Cookie-style headers — and even
//     forwards those to subdomains — while custom headers are forwarded
//     unconditionally, which is exactly the leak this policy closes.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > MaxRedirects {
		return fmt.Errorf("httpc: stopped after %d redirects", MaxRedirects)
	}
	prev := via[len(via)-1]
	if prev.URL.Scheme == "https" && req.URL.Scheme == "http" {
		return fmt.Errorf("httpc: refusing https -> http redirect to %s", req.URL.Host)
	}
	if prev.URL.Host != req.URL.Host {
		for k := range req.Header {
			if http.CanonicalHeaderKey(k) == "User-Agent" {
				continue
			}
			delete(req.Header, k)
		}
	}
	return nil
}

// Client returns an HTTP client whose transport verifies TLS against the
// system roots plus the Android system CA directories, and which enforces the
// checkRedirect policy (hop cap, no https->http downgrade, no custom-header
// leak across hosts). A non-positive timeout means no client-level timeout
// (the request context still applies).
//
// The dialer is the shared self-bypass one (task #030): sockets used by the
// shared Client path — rule-set and core-binary downloads — are registered in
// the running core's self-bypass map like subscription fetches. Proxy handling
// is untouched: tr.Proxy keeps http.ProxyFromEnvironment from the clone.
func Client(timeout time.Duration) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{RootCAs: loadCertPool()}
	tr.DialContext = withUnmarkOnClose(selfBypassDialer().DialContext)
	return &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: checkRedirect}
}

// selfBypassDialer builds the direct-egress dialer shared by New and Client:
// the same timeout/keep-alive as http.DefaultTransport, plus a best-effort
// self-bypass Control hook so mihomoctl's own sockets are marked in the
// running core's sb_self_sockets map before connect and are not intercepted.
// Every degradation inside sbypass is a silent no-op.
func selfBypassDialer() *net.Dialer {
	return &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   sbypass.DialControl,
	}
}

// withUnmarkOnClose wraps a dial function so every conn it returns removes its
// socket from the self-bypass map when closed (best-effort). Pooled conns are
// unmarked when the transport finally closes them; entries that outlive the
// process are bounded by the map's LRU capacity and are harmless on reuse.
func withUnmarkOnClose(dial func(context.Context, string, string) (net.Conn, error)) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return &unmarkConn{Conn: conn}, nil
	}
}

type unmarkConn struct{ net.Conn }

func (c *unmarkConn) Close() error {
	sbypass.UnmarkConn(c.Conn)
	return c.Conn.Close()
}

// Options describes a subscription fetch route. ProxyURL nil means direct:
// Proxy is explicitly cleared so HTTP(S)_PROXY in the environment cannot
// silently reroute a direct subscription update.
type Options struct {
	Timeout  time.Duration
	ProxyURL *url.URL
	// DirectResolver resolves hostnames before a direct connection is dialled.
	// It is used only when ProxyURL is nil; an explicit local proxy must keep
	// receiving the original target hostname.
	DirectResolver HostResolver
	// ProbeTimeout, when positive, bounds only the connect / TLS handshake /
	// response-header phases. It deliberately does NOT cap body download time:
	// callers pair it with a request context (e.g. 45s) that bounds the whole
	// exchange so a large subscription body can still stream.
	ProbeTimeout time.Duration
}

// New builds the fetch client for one subscription route (direct or via the
// local proxy) and applies the checkRedirect policy (hop cap, no https->http
// downgrade, no custom-header leak across hosts). Every direct route — with
// or without DirectResolver — dials through the self-bypass dialer, so its
// sockets are registered in the running core's self-bypass map before connect
// (task #030). The proxy route keeps the default dialer: a loopback dial to
// the local mixed-port is served by the core as an explicit proxy and is
// never intercepted, so it needs no marking.
func New(opts Options) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	if opts.ProxyURL != nil {
		tr.Proxy = http.ProxyURL(opts.ProxyURL)
	} else if opts.DirectResolver != nil {
		dialer := selfBypassDialer()
		if opts.ProbeTimeout > 0 {
			tr.DialContext = withUnmarkOnClose(newDirectDialerWithTimeout(opts.DirectResolver, dialer.DialContext, opts.ProbeTimeout))
		} else {
			tr.DialContext = withUnmarkOnClose(newDirectDialer(opts.DirectResolver, dialer.DialContext))
		}
	} else {
		// Direct route without a resolver (fetchx rule-set downloads): still
		// route through the self-bypass dialer so the socket is registered in
		// the running core's self-bypass map before connect. Before task #030
		// round 3 these sockets fell back to the unmarked default dialer and
		// were intercepted while the core ran (silent proxy detour recorded
		// as a direct fetch).
		tr.DialContext = withUnmarkOnClose(selfBypassDialer().DialContext)
	}
	if opts.ProbeTimeout > 0 {
		tr.TLSHandshakeTimeout = opts.ProbeTimeout
		tr.ResponseHeaderTimeout = opts.ProbeTimeout
	}
	tr.TLSClientConfig = &tls.Config{RootCAs: loadCertPool()}
	return &http.Client{Transport: tr, Timeout: opts.Timeout, CheckRedirect: checkRedirect}
}

// ProxyURL returns the local mixed-port endpoint used for proxy-mode updates.
func ProxyURL(port int) *url.URL {
	return &url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", fmtInt(port))}
}

func ProxyURLFromString(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" || u.Host == "" {
		return nil, &url.Error{Op: "parse", URL: raw, Err: errors.New("invalid local HTTP proxy URL")}
	}
	return u, nil
}

func fmtInt(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
