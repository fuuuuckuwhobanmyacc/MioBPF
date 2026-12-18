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
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// androidCertDirs are the Android system CA stores, newest location first.
var androidCertDirs = []string{
	"/apex/com.android.conscrypt/cacerts", // Android 14+ updated system roots
	"/system/etc/security/cacerts",        // classic Android system roots
}

func loadCertPool() *x509.CertPool {
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	// Go's default loading already honored SSL_CERT_DIR / SSL_CERT_FILE above;
	// do not add Android's directories on top of an explicit user choice.
	if os.Getenv("SSL_CERT_DIR") == "" && os.Getenv("SSL_CERT_FILE") == "" {
		appendCertDirs(pool, androidCertDirs)
	}
	return pool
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
