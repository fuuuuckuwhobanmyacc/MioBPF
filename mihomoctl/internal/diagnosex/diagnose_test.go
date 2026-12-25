package diagnosex

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"mihomoctl/internal/apppolicy"
	"mihomoctl/internal/buildinfo"
	"mihomoctl/internal/paths"
)

func TestSelfCLIInfoReportsVersionAndHash(t *testing.T) {
	info := selfCLIInfo()
	if info.Version != buildinfo.Version {
		t.Fatalf("version = %q, want %q", info.Version, buildinfo.Version)
	}
	if info.SHA256 == "" {
		t.Fatal("sha256 is empty; running binary could not be hashed")
	}
	if len(info.SHA256) != 64 {
		t.Fatalf("sha256 = %q, want 64 hex chars", info.SHA256)
	}
	if info.Size <= 0 {
		t.Fatalf("size = %d, want positive", info.Size)
	}
}

func TestBuildIncludesCLIInfo(t *testing.T) {
	root := t.TempDir()
	p := paths.Paths{
		ModuleDir:  root,
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
	}
	b := Build(p)
	if b.CLI == nil {
		t.Fatal("bundle CLI section is nil")
	}
	if b.CLI.Version != buildinfo.Version {
		t.Fatalf("bundle CLI version = %q, want %q", b.CLI.Version, buildinfo.Version)
	}
	if b.CLI.SHA256 == "" {
		t.Fatal("bundle CLI sha256 is empty")
	}
}

func TestBuildIncludesCustomRulesFile(t *testing.T) {
	root := t.TempDir()
	p := paths.Paths{
		ModuleDir:  root,
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
	}
	find := func(b *Bundle, label string) *FileDiag {
		for i := range b.Files {
			if b.Files[i].Label == label {
				return &b.Files[i]
			}
		}
		return nil
	}
	b := Build(p)
	fd := find(b, "config/custom-rules.json")
	if fd == nil {
		t.Fatal("bundle is missing config/custom-rules.json")
	}
	if fd.Status != "missing" {
		t.Fatalf("absent file status = %q, want missing", fd.Status)
	}

	if err := os.MkdirAll(p.ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.CustomRulesFile(), []byte(`{"schema":1,"rules":[{"id":"r_0001","enabled":true,"action":"PROXY","type":"DOMAIN-SUFFIX","value":"example.com"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	b = Build(p)
	fd = find(b, "config/custom-rules.json")
	if fd == nil || fd.Status != "ok" || !fd.Exists {
		t.Fatalf("present file = %#v", fd)
	}

	if err := os.WriteFile(p.CustomRulesFile(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	b = Build(p)
	fd = find(b, "config/custom-rules.json")
	if fd == nil || fd.Status != "corrupt" {
		t.Fatalf("corrupt file = %#v, want corrupt", fd)
	}
}

func diagTestPaths(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	return paths.Paths{
		ModuleDir:  root,
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
	}
}

func pointDiagnoseAtServer(t *testing.T, p paths.Paths, rawURL, secret string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p.RuntimeConfig()), 0o755); err != nil {
		t.Fatal(err)
	}
	addr := strings.TrimPrefix(rawURL, "http://")
	body := "external-controller: " + addr + "\nsecret: " + secret + "\n"
	if err := os.WriteFile(p.RuntimeConfig(), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBuildIncludesEBPFWhenCoreNotRunning(t *testing.T) {
	p := diagTestPaths(t)
	b := Build(p)
	if b.EBPF == nil {
		t.Fatal("bundle ebpf section is nil")
	}
	if b.EBPF.Status != "core_not_running" || b.EBPF.HTTPStatus != 0 || b.EBPF.Data != nil {
		t.Fatalf("ebpf section = %+v, want core_not_running without data", b.EBPF)
	}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"ebpf":{`) {
		t.Fatalf("bundle JSON has no ebpf section: %s", raw[:min(len(raw), 300)])
	}
}

func TestBuildEBPFUsesDetailedEndpointAndRedacts(t *testing.T) {
	var gotMethod, gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotAuth = r.Method, r.URL.Path, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"inbounds":[{"id":1,"mode":"hybrid","resources":{"programs":[{"id":7,"name":"p"}],"maps":{"token":"very-secret"}}}]}`)
	}))
	defer srv.Close()
	p := diagTestPaths(t)
	pointDiagnoseAtServer(t, p, srv.URL, "test-secret")
	if err := os.MkdirAll(p.RuntimeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.PidFile(), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}

	b := Build(p)
	if b.EBPF == nil || b.EBPF.Status != "ok" || b.EBPF.HTTPStatus != http.StatusOK {
		t.Fatalf("ebpf section = %+v", b.EBPF)
	}
	if gotMethod != http.MethodGet || gotPath != "/ebpf" {
		t.Fatalf("request = %s %s, want GET /ebpf (not /ebpf/summary)", gotMethod, gotPath)
	}
	if gotAuth != "Bearer test-secret" {
		t.Fatalf("Authorization = %q, want bearer secret", gotAuth)
	}
	bp, _ := json.Marshal(b.EBPF.Data)
	if !strings.Contains(string(bp), `"inbounds"`) || !strings.Contains(string(bp), `"mode":"hybrid"`) {
		t.Fatalf("ebpf data missing detail: %s", bp)
	}
	if strings.Contains(string(bp), "very-secret") || !strings.Contains(string(bp), `"token":"***"`) {
		t.Fatalf("ebpf data not redacted: %s", bp)
	}
}

func TestCollectEBPF429DegradesToBusy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"message":"eBPF inspection is already in progress"}`)
	}))
	defer srv.Close()
	p := diagTestPaths(t)
	pointDiagnoseAtServer(t, p, srv.URL, "test-secret")

	d := collectEBPF(p, true)
	if d.Status != "busy" || d.HTTPStatus != http.StatusTooManyRequests || d.Data != nil {
		t.Fatalf("ebpf section = %+v, want busy with HTTP 429 and no data", d)
	}
	if d.Error == "" {
		t.Fatal("busy result should carry the redacted controller error")
	}
}

func TestCollectEBPFUnreachableDegrades(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()
	p := diagTestPaths(t)
	pointDiagnoseAtServer(t, p, url, "test-secret")

	d := collectEBPF(p, true)
	if d.Status != "unreachable" || d.HTTPStatus != 0 || d.Data != nil || d.Error == "" {
		t.Fatalf("ebpf section = %+v, want unreachable with an error", d)
	}
}

// Task #019 observability: the bundle always carries an exclude_snapshot
// section; when resolution is impossible it degrades to a recorded failure
// instead of failing the bundle.
func TestBuildIncludesExcludeSnapshotResolveFailed(t *testing.T) {
	p := diagTestPaths(t)
	t.Setenv("MIHOMO_PM_DIR", "")
	t.Setenv("MIHOMO_SAFETY_DIR", "")
	t.Setenv("MIHOMO_USER_IDS", "not-a-user-id")
	t.Setenv("MIHOMO_PACKAGES_LIST", "")
	apppolicy.InvalidateResolver()
	t.Cleanup(apppolicy.InvalidateResolver)

	b := Build(p)
	es := b.ExcludeSnapshot
	if es == nil {
		t.Fatal("bundle is missing exclude_snapshot")
	}
	if es.Status != "resolve_failed" || es.Error == "" {
		t.Fatalf("exclude_snapshot = %+v, want resolve_failed with a recorded error", es)
	}
	if es.Switches["autostart"] != "off" {
		t.Fatalf("autostart switch = %#v, want off (missing file default)", es.Switches["autostart"])
	}
	if es.Switches["app_policy_mode"] != "unknown" {
		t.Fatalf("app_policy_mode switch = %#v, want unknown", es.Switches["app_policy_mode"])
	}
	if len(es.ProtectedPackages) != 1 || es.ProtectedPackages[0] != "com.miobpf.manager" {
		t.Fatalf("protected_packages = %v, want controller only", es.ProtectedPackages)
	}
	if len(es.StaticFallbackPackages) != 4 {
		t.Fatalf("static_fallback_packages = %v, want the four phone packages", es.StaticFallbackPackages)
	}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"exclude_snapshot"`) {
		t.Fatal("bundle JSON lacks the exclude_snapshot section")
	}
}

// With package fixtures the snapshot resolves live: switch values, per-query
// telemetry, layer attribution, and no runtime cross-check without a runtime.
func TestExcludeSnapshotWithFixtures(t *testing.T) {
	root := t.TempDir()
	pm := filepath.Join(root, "pm")
	if err := os.MkdirAll(pm, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pm, "user-0.txt"), []byte(
		"package:com.android.phone uid:1001\n"+
			"package:com.miobpf.manager uid:10311\n"+
			"package:me.weishu.kernelsu uid:10323\n"+
			"package:com.example.dialer uid:10150\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pm, "role-0-DIALER.txt"), []byte("com.example.dialer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MIHOMO_PM_DIR", pm)
	t.Setenv("MIHOMO_SAFETY_DIR", pm)
	t.Setenv("MIHOMO_USER_IDS", "0")
	t.Setenv("MIHOMO_PACKAGES_LIST", "")
	apppolicy.InvalidateResolver()
	t.Cleanup(apppolicy.InvalidateResolver)

	p := paths.Paths{ModuleDir: root, DataDir: filepath.Join(root, "data"), RuntimeDir: filepath.Join(root, "runtime")}
	if err := os.MkdirAll(p.ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.ConfigFragment("app-policy.conf"), []byte("0:com.miobpf.manager bypass\n0:me.weishu.kernelsu bypass\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	b := Build(p)
	es := b.ExcludeSnapshot
	if es == nil || es.Status != "ok" {
		t.Fatalf("exclude_snapshot = %+v, want ok", es)
	}
	if es.Switches["app_policy_mode"] != "blacklist" {
		t.Fatalf("app_policy_mode = %#v, want blacklist (legacy inference)", es.Switches["app_policy_mode"])
	}
	if es.DynamicFallback {
		t.Fatal("dynamic discovery succeeded; fallback must not trigger")
	}
	if len(es.DynamicQueries) != 4 {
		t.Fatalf("dynamic_queries = %d, want 4 (2 roles + 2 services)", len(es.DynamicQueries))
	}
	for _, q := range es.DynamicQueries {
		if !q.OK || q.DurationMS < 0 {
			t.Fatalf("query telemetry malformed: %+v", q)
		}
	}
	byUID := map[uint32]apppolicy.EffectiveExclude{}
	for _, e := range es.Effective {
		if e.Kind == "uid" {
			byUID[e.UID] = e
		}
	}
	// Task #020: uid 0 is no longer excluded; the controller uid (10311) moved
	// to the name-based layer and is no longer projected into effective UIDs.
	if _, ok := byUID[0]; ok {
		t.Fatalf("uid 0 must not be excluded anymore: %+v", byUID[0])
	}
	if _, ok := byUID[10311]; ok {
		t.Fatalf("controller uid must not be projected anymore: %+v", byUID[10311])
	}
	if byUID[1001].Layer != apppolicy.LayerCriticalAID {
		t.Fatalf("phone AID 1001 must be critical_aid: %+v", byUID[1001])
	}
	if byUID[10323].Layer != apppolicy.LayerUserPolicy {
		t.Fatalf("KSU bypass entry uid must be user_policy: %+v", byUID[10323])
	}
	// Task #020 addendum: the telephony boundary and the controller are
	// reported as package names (the core resolves them at startup).
	for _, pkg := range []string{"com.miobpf.manager", "com.example.dialer"} {
		found := false
		for _, p := range es.ExcludePackages {
			if p == pkg {
				found = true
			}
		}
		if !found {
			t.Fatalf("exclude_packages missing %s: %v", pkg, es.ExcludePackages)
		}
	}
	if _, ok := byUID[10150]; ok {
		t.Fatalf("dynamic dialer uid must not be projected anymore: %+v", byUID[10150])
	}
	if es.Consistent != nil {
		t.Fatal("without a runtime config the snapshot must not claim consistency")
	}
	if es.CoreVersion == "" {
		t.Fatal("exclude_snapshot must carry the core version")
	}
}
