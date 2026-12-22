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
