package daemon

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func writeRuntimeSecret(root, secret string) error {
	dir := filepath.Join(root, "data", "runtime")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	body := "external-controller: 127.0.0.1:9090\nsecret: " + secret + "\n"
	return os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(body), 0o600)
}

func apiReq(t *testing.T, params string) *Request {
	t.Helper()
	return &Request{V: ProtocolVersion, ID: "api-1", Method: "api.request", Params: json.RawMessage(params)}
}

func TestAPIRequestInjectsSecretAndRetriesOnceOn401(t *testing.T) {
	root := t.TempDir()
	t.Setenv("MIHOMO_DEV_ROOT", root)
	if err := writeRuntimeSecret(root, "old-secret"); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var auths []string
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		auths = append(auths, r.Header.Get("Authorization"))
		paths = append(paths, r.Method+" "+r.URL.Path)
		mu.Unlock()
		if r.Header.Get("Authorization") == "Bearer new-secret" {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"ok":true}`)
			return
		}
		// Secret changed on disk between attempts; the 401 must trigger a fresh
		// read from config and one retry using the new value.
		if err := writeRuntimeSecret(root, "new-secret"); err != nil {
			http.Error(w, "fixture write failed", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, "unauthorized")
	}))
	defer srv.Close()
	oldBase := apiBaseURL
	apiBaseURL = srv.URL
	t.Cleanup(func() { apiBaseURL = oldBase })

	resp := handleAPIRequest(apiReq(t, `{"method":"GET","path":"/proxies/PROXY"}`))
	if resp == nil || !resp.OK || resp.Error != nil {
		t.Fatalf("api.request response = %#v", resp)
	}
	result, _ := resp.Result.(map[string]any)
	if result["status"] != http.StatusOK || result["body"] != `{"ok":true}` {
		t.Fatalf("api.request result = %#v", result)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(auths) != 2 {
		t.Fatalf("controller saw %d requests (%v), want 2 (one retry after 401)", len(auths), auths)
	}
	if auths[0] != "Bearer old-secret" || auths[1] != "Bearer new-secret" {
		t.Fatalf("Authorization sequence = %v", auths)
	}
	for _, p := range paths {
		if p != "GET /proxies/PROXY" {
			t.Fatalf("unexpected controller request %q", p)
		}
	}
}

func TestAPIRequestValidatesParams(t *testing.T) {
	root := t.TempDir()
	t.Setenv("MIHOMO_DEV_ROOT", root)
	if err := writeRuntimeSecret(root, "s"); err != nil {
		t.Fatal(err)
	}
	oldBase := apiBaseURL
	apiBaseURL = "http://127.0.0.1:1"
	t.Cleanup(func() { apiBaseURL = oldBase })

	cases := []string{
		`{"method":"DELETE","path":"/proxies/PROXY"}`,
		`{"method":"GET","path":"proxies/PROXY"}`,
		`{"method":"GET","path":"/proxies/PROXY\r\nX: y"}`,
		`{"method":"GET","path":"/x","timeout_ms":50}`,
		`{"method":"GET","path":"/x","timeout_ms":15001}`,
		`{"method":"GET"}`,
		`not-json`,
	}
	for _, p := range cases {
		resp := handleAPIRequest(apiReq(t, p))
		if resp.OK || resp.Error == nil || resp.Error.Code != "bad_params" {
			t.Errorf("params %s -> %#v, want bad_params", p, resp)
		}
	}

	// A syntax-valid path that contains a different scheme/host is rejected by
	// the URL join check (no request is ever sent).
	resp := handleAPIRequest(apiReq(t, `{"method":"GET","path":"http://example.invalid/x"}`))
	if resp.OK || resp.Error == nil || resp.Error.Code != "bad_params" {
		t.Fatalf("absolute URL path response = %#v", resp)
	}

	// Unreachable loopback controller is reported as api_error, not bad_params.
	resp = handleAPIRequest(apiReq(t, `{"method":"GET","path":"/version","timeout_ms":200}`))
	if resp.OK || resp.Error == nil || resp.Error.Code != "api_error" {
		t.Fatalf("unreachable controller response = %#v", resp)
	}
	if !strings.Contains(resp.Error.Message, "connect") && !strings.Contains(resp.Error.Message, "refused") {
		t.Logf("api_error message: %s", resp.Error.Message)
	}
}
