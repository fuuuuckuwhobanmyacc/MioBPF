package subx

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
)

// setupUpdateSub writes a subscription into meta with a local source and a
// seeded provider file/index so commitUpdate has a transaction to protect.
func setupUpdateSub(t *testing.T, name, oldBody string) paths.Paths {
	t.Helper()
	p := testPaths(t)
	meta := &Meta{Subscriptions: map[string]*Sub{
		name: {
			Name: name, SourceType: SourceRemote, URL: "http://127.0.0.1:1/sub",
			UpdateMode: UpdateModeDirect, LastUpdateMode: UpdateModeDirect,
			AutoUpdate: true, UpdateIntervalHours: 24, NodeCount: 1,
		},
	}}
	if err := SaveMeta(p, meta); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.ProviderFile(name), []byte(oldBody), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.RuntimeConfig(), []byte("mixed-port: 7890\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.RuntimeConfigBak(), []byte("mixed-port: 7890\n# old backup\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func localSubServer(t *testing.T, body string, count *int32) *httptest.Server {
	t.Helper()
	return proxyServer(t, body, 200, count)
}

// A failed hot reload (PUT returns non-2xx) must restore the old provider file
// and leave runtime/config.yaml.bak exactly as it was before the update.
func TestUpdateRollbackRestoresProviderAndBackup(t *testing.T) {
	const name = "机场"
	const oldBody = "proxies:\n  - name: OLD\n    type: ss\n"
	p := setupUpdateSub(t, name, oldBody)
	beforeBak, err := os.ReadFile(p.RuntimeConfigBak())
	if err != nil {
		t.Fatal(err)
	}
	var hits int32
	srv := localSubServer(t, testSubscriptionYAML2, &hits)
	meta, _ := LoadMeta(p)
	meta.Subscriptions[name].URL = srv.URL + "/sub"
	if err := SaveMeta(p, meta); err != nil {
		t.Fatal(err)
	}

	// Running core against a closed controller => PUT provider fails.
	if err := proc.WritePID(p, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	closed := closedLoopbackURL(t)
	cfg := fmt.Sprintf("external-controller: %s\nmixed-port: 7890\n", strings.TrimPrefix(closed, "http://"))
	if err := os.WriteFile(p.RuntimeConfig(), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}

	res, uerr := UpdateOne(p, name, "")
	if uerr == nil || res == nil || res.OK || !res.RolledBack {
		t.Fatalf("expected rollback: res=%+v err=%v", res, uerr)
	}
	gotProvider, _ := os.ReadFile(p.ProviderFile(name))
	if string(gotProvider) != oldBody {
		t.Fatalf("provider not restored: got %q", gotProvider)
	}
	gotBak, _ := os.ReadFile(p.RuntimeConfigBak())
	if !bytes.Equal(gotBak, beforeBak) {
		t.Fatalf("runtime backup changed: got %q want %q", gotBak, beforeBak)
	}
}

// Auto mode must always try direct first, even if the last successful update
// went through proxy. A subscription refresh is often triggered precisely
// because the proxy node is broken, so it must not depend on that node.
func TestFetchAutoAlwaysTriesDirectFirst(t *testing.T) {
	p := testPaths(t)
	var proxyHits, directHits int32
	proxy := proxyServer(t, testSubscriptionYAML2, 200, &proxyHits)
	direct := proxyServer(t, testSubscriptionYAML, 200, &directHits)
	setRunningCore(t, p, portFromURL(t, proxy.URL))
	sub := &Sub{
		SourceType: SourceRemote, URL: direct.URL + "/sub",
		UpdateMode: UpdateModeAuto, LastUpdateMode: UpdateModeProxy,
	}
	f, mode, err := fetchWithMode(p, sub, "", nil)
	if err != nil || mode != UpdateModeDirect || f == nil || atomic.LoadInt32(&directHits) != 1 || atomic.LoadInt32(&proxyHits) != 0 {
		t.Fatalf("direct-first: mode=%s direct=%d proxy=%d err=%v", mode, directHits, proxyHits, err)
	}
}

// Auto must fall back to proxy only when direct fails with a retryable
// transport error (network / DNS / TLS / timeout), not on HTTP status errors.
func TestFetchAutoFallsBackToProxyWhenDirectFails(t *testing.T) {
	p := testPaths(t)
	var proxyHits int32
	proxy := proxyServer(t, testSubscriptionYAML2, 200, &proxyHits)
	setRunningCore(t, p, portFromURL(t, proxy.URL))
	sub := &Sub{
		SourceType: SourceRemote, URL: closedLoopbackURL(t) + "/sub",
		UpdateMode: UpdateModeAuto, LastUpdateMode: UpdateModeDirect,
	}
	f, mode, err := fetchWithMode(p, sub, "", nil)
	if err != nil || mode != UpdateModeProxy || f == nil || !strings.Contains(string(f.data), "name: B") || atomic.LoadInt32(&proxyHits) != 1 {
		t.Fatalf("proxy fallback: mode=%s proxy=%d err=%v", mode, proxyHits, err)
	}
}

// prepareUpdate is pure: it must not write provider/meta/index before commit.
func TestPrepareUpdateDoesNotWriteFiles(t *testing.T) {
	const name = "机场"
	p := setupUpdateSub(t, name, "proxies:\n  - name: OLD\n    type: ss\n")
	beforeProvider, _ := os.ReadFile(p.ProviderFile(name))
	beforeMeta, _ := os.ReadFile(p.SubMeta())
	var hits int32
	srv := localSubServer(t, testSubscriptionYAML2, &hits)
	meta, _ := LoadMeta(p)
	meta.Subscriptions[name].URL = srv.URL + "/sub"
	if err := SaveMeta(p, meta); err != nil {
		t.Fatal(err)
	}
	beforeMeta, _ = os.ReadFile(p.SubMeta())

	prep, err := prepareUpdate(p, name, "")
	if err != nil || prep == nil {
		t.Fatalf("prepare failed: %v", err)
	}
	gotProvider, _ := os.ReadFile(p.ProviderFile(name))
	gotMeta, _ := os.ReadFile(p.SubMeta())
	if !bytes.Equal(gotProvider, beforeProvider) || !bytes.Equal(gotMeta, beforeMeta) {
		t.Fatal("prepareUpdate must not write provider or meta files")
	}
}

// If a subscription is deleted between fetch and commit, commitUpdate must
// refuse to write it back (no resurrection).
func TestCommitUpdateDoesNotResurrectDeletedSubscription(t *testing.T) {
	const name = "机场"
	const oldBody = "proxies:\n  - name: OLD\n    type: ss\n"
	p := setupUpdateSub(t, name, oldBody)
	var hits int32
	srv := localSubServer(t, testSubscriptionYAML2, &hits)
	meta, _ := LoadMeta(p)
	meta.Subscriptions[name].URL = srv.URL + "/sub"
	if err := SaveMeta(p, meta); err != nil {
		t.Fatal(err)
	}
	prep, err := prepareUpdate(p, name, "")
	if err != nil {
		t.Fatal(err)
	}

	// Simulate concurrent deletion after fetch, before commit.
	meta, _ = LoadMeta(p)
	delete(meta.Subscriptions, name)
	if err := SaveMeta(p, meta); err != nil {
		t.Fatal(err)
	}

	res, uerr := commitUpdate(p, prep)
	if uerr == nil || res == nil || res.OK {
		t.Fatalf("commit of deleted subscription should fail: res=%+v err=%v", res, uerr)
	}
	if _, statErr := os.Stat(p.ProviderFile(name)); statErr == nil {
		// provider file may legitimately still exist from before; ensure it was
		// not overwritten with the new content.
		data, _ := os.ReadFile(p.ProviderFile(name))
		if string(data) != oldBody {
			t.Fatalf("deleted subscription provider was overwritten: %q", data)
		}
	}
}

// A response that returns headers quickly but streams its body slowly must
// still complete: the 4s probe timeout must not cap body download.
func TestProbeTimeoutDoesNotCapBodyDownload(t *testing.T) {
	p := testPaths(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte("proxies:\n"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		time.Sleep(4500 * time.Millisecond)
		_, _ = w.Write([]byte("  - name: A\n    type: ss\n"))
	}))
	defer srv.Close()
	sub := &Sub{SourceType: SourceRemote, URL: srv.URL + "/sub", UpdateMode: UpdateModeDirect}
	f, mode, err := fetchWithMode(p, sub, "", nil)
	if err != nil || mode != UpdateModeDirect || f == nil || !strings.Contains(string(f.data), "name: A") {
		t.Fatalf("slow body should not be cut by probe timeout: mode=%s err=%v data=%q", mode, err, string(f.data))
	}
}
