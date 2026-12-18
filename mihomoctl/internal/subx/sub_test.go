package subx

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"mihomoctl/internal/nodesx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
)

func TestParseUserInfo(t *testing.T) {
	ui := ParseUserInfo("upload=100; download=200; total=4096; expire=4102444800")
	if ui == nil || ui.Upload != 100 || ui.Download != 200 || ui.Total != 4096 || ui.Expire != 4102444800 {
		t.Fatalf("unexpected: %+v", ui)
	}
	if ParseUserInfo("") != nil || ParseUserInfo("garbage") != nil {
		t.Fatal("expected nil for empty/garbage")
	}
}

func TestValidateSubscription(t *testing.T) {
	good := "proxies:\n  - name: HK 01\n    type: ss\n  - name: JP\n    type: vmess\n"
	ps, err := validateSubscription([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if ps.NodeCount != 2 || ps.Types["HK 01"] != "ss" {
		t.Fatalf("parsed=%+v", ps)
	}
	for name, body := range map[string]string{
		"html":         "<html>error</html>",
		"empty":        "",
		"noproxies":    "foo: bar\n",
		"emptyproxies": "proxies: []\n",
		"dup":          "proxies:\n  - name: A\n    type: ss\n  - name: A\n    type: ss\n",
		"missingtype":  "proxies:\n  - name: A\n",
	} {
		if _, err := validateSubscription([]byte(body)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestValidateNameAndReserved(t *testing.T) {
	for _, ok := range []string{"demo", "sub-1", "A_b.c", "x", "订阅 B", "香港 01", "机场 (2)"} {
		if err := validateName(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "../x", ".hidden", "a/b", "a\\b", "a:b", "a?b", " leading", "trailing ", "a\x01b", "very-long-" + strings.Repeat("x", 60)} {
		if err := validateName(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	for _, reserved := range []string{"PROXY", "direct", "SMART", "Smart · demo"} {
		if err := reservedSubscriptionName(reserved); err == nil {
			t.Errorf("reserved %q accepted", reserved)
		}
	}
}

func TestAutoNameFromHeaders(t *testing.T) {
	f := fetched{profileTitle: "机场甲", disposition: `attachment; filename="my-airport.yaml"`}
	if got := autoName(&f, "https://example.com/sub"); got != "机场甲" {
		t.Fatalf("profile title precedence: %q", got)
	}
	f = fetched{disposition: `attachment; filename="my-airport.yaml"`}
	if got := autoName(&f, "https://www.airport.example/sub"); got != "my-airport" {
		t.Fatalf("disposition precedence: %q", got)
	}
	if got := autoName(&fetched{}, "https://www.airport.example/sub"); got != "airport.example" {
		t.Fatalf("host fallback: %q", got)
	}
}

func TestMetaMigrationMovesHeadersAndNeverKeepsEnabledOrHistory(t *testing.T) {
	root := t.TempDir()
	p := paths.Paths{ModuleDir: filepath.Join(root, "module"), DataDir: filepath.Join(root, "data"), RuntimeDir: filepath.Join(root, "runtime")}
	if err := p.EnsureDataDirs(); err != nil {
		t.Fatal(err)
	}
	legacy := `{"schema":1,"subscriptions":{"甲":{"name":"甲","kind":"remote","source":"https://example.invalid/sub?token=secret","enabled":false,"interval_hours":12,"headers":{"X-Token":"tok-value"},"updated_at":"2026-01-02T03:04:05Z","last_status":"ok","node_count":2},"乙":{"name":"乙","kind":"local","source":"/tmp/b.yaml","enabled":true,"interval_hours":0}}}`
	if err := os.WriteFile(p.SubMeta(), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := Migrate(p)
	if err != nil || !changed {
		t.Fatalf("Migrate changed=%v err=%v", changed, err)
	}
	raw, _ := os.ReadFile(p.SubMeta())
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["schema"] != float64(2) {
		t.Fatalf("schema = %v", doc["schema"])
	}
	for _, forbidden := range []string{`"enabled"`, `"headers"`, `"source"`, `"kind"`, `"interval_hours"`, `"updated_at"`, `"history"`} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("legacy/history key %s remained after migration: %s", forbidden, raw)
		}
	}
	meta, err := LoadMeta(p)
	if err != nil {
		t.Fatal(err)
	}
	a, b := meta.Subscriptions["甲"], meta.Subscriptions["乙"]
	if a.SourceType != SourceRemote || a.URL == "" || a.UpdateIntervalHours != 12 || !a.AutoUpdate || a.LastUpdated == "" || a.UpdateMode != UpdateModeAuto || a.LastUpdateMode != "" {
		t.Fatalf("migrated 甲 wrong: %+v", a)
	}
	if b.UpdateIntervalHours != DefaultUpdateIntervalHours || b.AutoUpdate || b.SourceType != SourceLocal {
		t.Fatalf("migrated 乙 wrong: %+v", b)
	}
	if a.HeadersFile == "" {
		t.Fatal("headers_file missing after migration")
	}
	hb, err := os.ReadFile(a.HeadersFile)
	if err != nil || !strings.Contains(string(hb), "tok-value") {
		t.Fatalf("managed headers file missing/wrong: %v %s", err, hb)
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(a.HeadersFile); st.Mode().Perm()&0o077 != 0 {
			t.Fatalf("headers file mode too open: %o", st.Mode().Perm())
		}
	}
	again, err := Migrate(p)
	if err != nil || again {
		t.Fatalf("second Migrate = %v,%v", again, err)
	}
	// SaveMeta round-trip must not resurrect legacy fields or any history array.
	if err := SaveMeta(p, meta); err != nil {
		t.Fatal(err)
	}
	saved, _ := os.ReadFile(p.SubMeta())
	for _, forbidden := range []string{`"enabled"`, `"headers"`, `"history"`, `"interval_hours"`} {
		if strings.Contains(string(saved), forbidden) {
			t.Fatalf("saved meta has %s: %s", forbidden, saved)
		}
	}
	for _, required := range []string{`"source_type"`, `"url"`, `"auto_update"`, `"update_interval_hours"`, `"filter"`, `"exclude_filter"`, `"headers_file"`, `"userinfo"`, `"last_updated"`, `"last_status"`, `"last_update_mode"`, `"last_error"`, `"update_mode"`} {
		if !strings.Contains(string(saved), required) {
			t.Fatalf("saved meta missing %s: %s", required, saved)
		}
	}
}

func testPaths(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	p := paths.Paths{ModuleDir: filepath.Join(root, "module"), DataDir: filepath.Join(root, "data"), RuntimeDir: filepath.Join(root, "runtime")}
	if err := p.EnsureDataDirs(); err != nil {
		t.Fatal(err)
	}
	return p
}

func setRunningCore(t *testing.T, p paths.Paths, mixedPort int) {
	t.Helper()
	if err := os.WriteFile(p.RuntimeConfig(), []byte(fmt.Sprintf("mixed-port: %d\n", mixedPort)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := proc.WritePID(p, os.Getpid()); err != nil {
		t.Fatal(err)
	}
}

const testSubscriptionYAML = "proxies:\n  - name: A\n    type: ss\n"
const testSubscriptionYAML2 = "proxies:\n  - name: B\n    type: ss\n"

func proxyServer(t *testing.T, body string, status int, count *int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(count, 1)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func closedLoopbackURL(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	u := srv.URL
	srv.Close()
	return u
}

func TestFetchModeDirectUsesProxyNil(t *testing.T) {
	p := testPaths(t)
	var hits, envHits int32
	srv := proxyServer(t, testSubscriptionYAML, 200, &hits)
	envProxy := proxyServer(t, "should not be used", 500, &envHits)
	// Even when the environment points at a proxy, direct mode must reach the
	// target server itself (tr.Proxy is explicitly nil).
	t.Setenv("HTTP_PROXY", envProxy.URL)
	t.Setenv("HTTPS_PROXY", envProxy.URL)
	sub := &Sub{SourceType: SourceRemote, URL: srv.URL + "/sub", UpdateMode: UpdateModeDirect}
	f, mode, err := fetchWithMode(p, sub, "", nil)
	if err != nil || mode != UpdateModeDirect || !strings.Contains(string(f.data), "name: A") || atomic.LoadInt32(&hits) != 1 || atomic.LoadInt32(&envHits) != 0 {
		t.Fatalf("direct fetch: mode=%s hits=%d envHits=%d err=%v", mode, atomic.LoadInt32(&hits), atomic.LoadInt32(&envHits), err)
	}
}

func TestFetchModeProxyRequiresRunningCoreAndUsesIt(t *testing.T) {
	p := testPaths(t)
	var hits int32
	proxy := proxyServer(t, testSubscriptionYAML, 200, &hits)
	port := portFromURL(t, proxy.URL)
	sub := &Sub{SourceType: SourceRemote, URL: "http://sub.invalid/sub", UpdateMode: UpdateModeProxy}
	if _, mode, err := fetchWithMode(p, sub, "", nil); err == nil || mode != UpdateModeProxy || atomic.LoadInt32(&hits) != 0 {
		t.Fatalf("proxy mode without core: mode=%s hits=%d err=%v", mode, hits, err)
	}
	setRunningCore(t, p, port)
	f, mode, err := fetchWithMode(p, sub, "", nil)
	if err != nil || mode != UpdateModeProxy || !strings.Contains(string(f.data), "name: A") || atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("proxy mode with core: mode=%s hits=%d err=%v", mode, hits, err)
	}
}

func portFromURL(t *testing.T, raw string) int {
	t.Helper()
	i := strings.LastIndex(raw, ":")
	if i < 0 {
		t.Fatalf("no port in %q", raw)
	}
	port := 0
	for _, c := range raw[i+1:] {
		if c < '0' || c > '9' {
			t.Fatalf("bad port in %q", raw)
		}
		port = port*10 + int(c-'0')
	}
	return port
}

func TestFetchModeAutoRetriesOnlyRetryableOnce(t *testing.T) {
	p := testPaths(t)
	var hits int32
	proxy := proxyServer(t, testSubscriptionYAML2, 200, &hits)
	setRunningCore(t, p, portFromURL(t, proxy.URL))
	sub := &Sub{SourceType: SourceRemote, URL: closedLoopbackURL(t) + "/sub", UpdateMode: UpdateModeAuto}
	f, mode, err := fetchWithMode(p, sub, "", nil)
	if err != nil || mode != UpdateModeProxy || atomic.LoadInt32(&hits) != 1 || !strings.Contains(string(f.data), "name: B") {
		t.Fatalf("auto retry: mode=%s hits=%d err=%v", mode, atomic.LoadInt32(&hits), err)
	}
	// Proxy retry failing also happens exactly once.
	var failHits int32
	failProxy := proxyServer(t, "bad gateway", 502, &failHits)
	p2 := testPaths(t)
	setRunningCore(t, p2, portFromURL(t, failProxy.URL))
	if _, mode, err := fetchWithMode(p2, sub, "", nil); err == nil || mode != UpdateModeProxy || atomic.LoadInt32(&failHits) != 1 {
		t.Fatalf("failed proxy retry: mode=%s hits=%d err=%v", mode, atomic.LoadInt32(&failHits), err)
	}
}

func TestFetchModeAutoDoesNotRetryHTTPStatusOrValidation(t *testing.T) {
	p := testPaths(t)
	var proxyHits int32
	proxy := proxyServer(t, testSubscriptionYAML, 200, &proxyHits)
	setRunningCore(t, p, portFromURL(t, proxy.URL))
	for _, status := range []int{401, 403, 404} {
		var directHits int32
		direct := proxyServer(t, "nope", status, &directHits)
		sub := &Sub{SourceType: SourceRemote, URL: direct.URL + "/sub", UpdateMode: UpdateModeAuto}
		if _, mode, err := fetchWithMode(p, sub, "", nil); err == nil || mode != UpdateModeDirect || atomic.LoadInt32(&directHits) != 1 || atomic.LoadInt32(&proxyHits) != 0 {
			t.Fatalf("HTTP %d: mode=%s direct=%d proxy=%d err=%v", status, mode, directHits, proxyHits, err)
		}
	}
	var emptyHits int32
	empty := proxyServer(t, "proxies: []\n", 200, &emptyHits)
	sub := &Sub{SourceType: SourceRemote, URL: empty.URL + "/sub", UpdateMode: UpdateModeAuto}
	f, mode, err := fetchWithMode(p, sub, "", nil)
	if err != nil || mode != UpdateModeDirect || atomic.LoadInt32(&proxyHits) != 0 {
		t.Fatalf("empty node fetch should not retry: mode=%s proxy=%d err=%v", mode, proxyHits, err)
	}
	if _, verr := validateSubscription(f.data); verr == nil {
		t.Fatal("empty nodes should fail validation")
	}
	var yamlHits int32
	bad := proxyServer(t, "proxies: [unterminated\n", 200, &yamlHits)
	sub.URL = bad.URL + "/sub"
	f, mode, err = fetchWithMode(p, sub, "", nil)
	if err != nil || mode != UpdateModeDirect || atomic.LoadInt32(&proxyHits) != 0 {
		t.Fatalf("bad YAML fetch should not retry: mode=%s proxy=%d err=%v", mode, proxyHits, err)
	}
	if _, verr := validateSubscription(f.data); verr == nil {
		t.Fatal("bad YAML should fail validation")
	}
}

func TestFetchModeAutoRequiresRunningCoreForRetry(t *testing.T) {
	p := testPaths(t)
	proxy := proxyServer(t, testSubscriptionYAML, 200, new(int32))
	if err := os.WriteFile(p.RuntimeConfig(), []byte(fmt.Sprintf("mixed-port: %d\n", portFromURL(t, proxy.URL))), 0o600); err != nil {
		t.Fatal(err)
	}
	sub := &Sub{SourceType: SourceRemote, URL: closedLoopbackURL(t) + "/sub", UpdateMode: UpdateModeAuto}
	if _, mode, err := fetchWithMode(p, sub, "", nil); err == nil || mode != UpdateModeDirect {
		t.Fatalf("auto without running core: mode=%s err=%v", mode, err)
	}
}

func TestFetchModeOverrideIsOneShot(t *testing.T) {
	p := testPaths(t)
	var hits int32
	proxy := proxyServer(t, testSubscriptionYAML, 200, &hits)
	setRunningCore(t, p, portFromURL(t, proxy.URL))
	sub := &Sub{SourceType: SourceRemote, URL: "http://sub.invalid/sub", UpdateMode: UpdateModeDirect}
	f, mode, err := fetchWithMode(p, sub, UpdateModeProxy, nil)
	if err != nil || mode != UpdateModeProxy || f == nil || atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("override proxy: mode=%s hits=%d err=%v", mode, hits, err)
	}
	if sub.UpdateMode != UpdateModeDirect {
		t.Fatalf("one-shot override changed persistent UpdateMode: %q", sub.UpdateMode)
	}
}

func TestCurrentSubscriptionSelection(t *testing.T) {
	p := testPaths(t)
	uiA := &UserInfo{Upload: 100, Download: 200, Total: 1000, Expire: 1800000000}
	meta := &Meta{Subscriptions: map[string]*Sub{
		"甲": {Name: "甲", ProfileTitle: "机场甲", NodeCount: 3, UserInfo: uiA, UpdateMode: UpdateModeAuto, UpdateIntervalHours: 24},
		"乙": {Name: "乙", ProfileTitle: "机场乙", NodeCount: 2, UpdateMode: UpdateModeAuto, UpdateIntervalHours: 24},
	}}
	if err := SaveMeta(p, meta); err != nil {
		t.Fatal(err)
	}
	idx := &nodesx.Index{
		Schema: 2,
		Groups: []nodesx.Group{{Name: "PROXY", Type: "select", DefaultSelected: "[乙] 节点", Members: []string{"[甲] 节点", "[乙] 节点"}}},
		Nodes: map[string]nodesx.Node{
			"[甲] 节点": {Name: "[甲] 节点", DisplayName: "节点", Type: "vless", Provider: "甲"},
			"[乙] 节点": {Name: "[乙] 节点", DisplayName: "节点", Type: "vless", Provider: "乙"},
		},
	}
	if err := nodesx.Save(p, idx); err != nil {
		t.Fatal(err)
	}
	res, err := Current(p, "")
	if err != nil || res.Current == nil || res.Current.Name != "乙" || res.Current.Selection != "default_selected" || res.Count != 2 {
		t.Fatalf("unexpected default selection: %+v %+v err=%v", res, res.Current, err)
	}
	res, _ = Current(p, "[甲] 节点")
	if res.Current == nil || res.Current.Name != "甲" || res.Current.Selection != "node" {
		t.Fatalf("node hint not honored: %+v", res.Current)
	}
	if res.Current.Used != 300 || res.Current.Total != 1000 || res.Current.Remaining == nil || *res.Current.Remaining != 700 || res.Current.Expire != 1800000000 {
		t.Fatalf("usage math wrong: %+v", res.Current)
	}
	res, _ = Current(p, "Smart · 乙")
	if res.Current == nil || res.Current.Name != "乙" || res.Current.Selection != "smart_group" {
		t.Fatalf("smart hint wrong: %+v", res.Current)
	}
	res, _ = Current(p, "不存在")
	if res.Current == nil || res.Current.Name != "乙" || res.Current.Selection != "default_selected" {
		t.Fatalf("unknown hint fallback wrong: %+v", res.Current)
	}
}

func TestRedactedListHidesURL(t *testing.T) {
	s := &Sub{Name: "a", SourceType: SourceRemote, URL: "https://example.invalid/sub?token=secret", LastError: "https://secret.invalid/x"}
	r := s.Redacted()
	if strings.Contains(r.URL, "secret") || strings.Contains(r.URL, "example.invalid") || strings.Contains(r.LastError, "secret") {
		t.Fatalf("not redacted: %+v", r)
	}
	if s.URL == r.URL {
		t.Fatal("Redacted must return a copy")
	}
	if !reflect.DeepEqual(s.URL, "https://example.invalid/sub?token=secret") {
		t.Fatal("original mutated")
	}
}
