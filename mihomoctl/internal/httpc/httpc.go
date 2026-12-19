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
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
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

// Client returns an HTTP client whose transport verifies TLS against the
// system roots plus the Android system CA directories. A non-positive timeout
// means no client-level timeout (the request context still applies).
func Client(timeout time.Duration) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{RootCAs: loadCertPool()}
	return &http.Client{Transport: tr, Timeout: timeout}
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

func New(opts Options) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	if opts.ProxyURL != nil {
		tr.Proxy = http.ProxyURL(opts.ProxyURL)
	} else if opts.DirectResolver != nil {
		dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
		if opts.ProbeTimeout > 0 {
			tr.DialContext = newDirectDialerWithTimeout(opts.DirectResolver, dialer.DialContext, opts.ProbeTimeout)
		} else {
			tr.DialContext = newDirectDialer(opts.DirectResolver, dialer.DialContext)
		}
	}
	if opts.ProbeTimeout > 0 {
		tr.TLSHandshakeTimeout = opts.ProbeTimeout
		tr.ResponseHeaderTimeout = opts.ProbeTimeout
	}
	tr.TLSClientConfig = &tls.Config{RootCAs: loadCertPool()}
	return &http.Client{Transport: tr, Timeout: opts.Timeout}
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
