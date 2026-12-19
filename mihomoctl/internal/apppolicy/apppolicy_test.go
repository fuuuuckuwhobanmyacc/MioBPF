package apppolicy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseAndResolveMultiUser(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "user-0.txt"), []byte(
		"package:com.android.phone uid:1001\npackage:com.example.app uid:10456\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "user-10.txt"), []byte(
		"package:com.android.phone uid:1001\npackage:com.example.app uid:1010456\n"), 0o644)
	t.Setenv("MIHOMO_PM_DIR", dir)
	ResetResolverForTests()
	defer ResetResolverForTests()

	pol, err := Parse(`# comment
0:com.android.phone bypass
0:com.example.app proxy
10:com.example.app bypass
10:com.android.phone bypass # inline comment
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(pol.Entries) != 4 {
		t.Fatalf("entries=%d", len(pol.Entries))
	}
	res := Resolve(pol)
	if res.Mode != "whitelist" {
		t.Errorf("mode=%s", res.Mode)
	}
	if len(res.IncludeUID) != 1 || res.IncludeUID[0] != 10456 {
		t.Errorf("include=%v", res.IncludeUID)
	}
	if len(res.ExcludeUID) != 2 || res.ExcludeUID[0] != 1001 || res.ExcludeUID[1] != 1010456 {
		t.Errorf("exclude=%v", res.ExcludeUID)
	}
	if len(res.Unresolved) != 0 {
		t.Errorf("unresolved=%v", res.Unresolved)
	}

	merged := map[string]any{
		"listeners": []any{
			map[string]any{"type": "ebpf", "name": "ebpf-inbound", "local": map[string]any{"data-plane": "cgroup"}},
		},
	}
	applied, err := Apply(merged, pol)
	if err != nil || !applied.Applied {
		t.Fatalf("apply err=%v applied=%v", err, applied)
	}
	local := merged["listeners"].([]any)[0].(map[string]any)["local"].(map[string]any)
	inc, _ := local["include-uid"].([]any)
	exc, _ := local["exclude-uid"].([]any)
	if len(inc) != 1 || inc[0] != 10456 || len(exc) != 3 || exc[0] != 0 || exc[1] != 1001 || exc[2] != 1010456 {
		t.Fatalf("injected local=%v", local)
	}
}

func TestApplyAlwaysExcludesRootUIDForDirectCLI(t *testing.T) {
	merged := map[string]any{
		"listeners": []any{
			map[string]any{"type": "ebpf", "name": "ebpf-inbound", "local": map[string]any{"data-plane": "cgroup"}},
		},
	}
	applied, err := Apply(merged, &Policy{})
	if err != nil || !applied.Applied {
		t.Fatalf("apply err=%v applied=%+v", err, applied)
	}
	local := merged["listeners"].([]any)[0].(map[string]any)["local"].(map[string]any)
	exc, _ := local["exclude-uid"].([]any)
	// UID 0 plus the fixed system-protection overlay (phone/telephony share 1001).
	if len(exc) != 2 || exc[0] != 0 || exc[1] != 1001 {
		t.Fatalf("root UID 0 and fixed protection must be excluded even for an empty policy: %v", local)
	}
	if len(applied.ExcludeUID) != 2 || applied.ExcludeUID[0] != 0 || applied.ExcludeUID[1] != 1001 {
		t.Fatalf("resolution does not report UID0 + fixed protection after Apply: %+v", applied.ExcludeUID)
	}
}

func TestBlacklistModeAndUnknownPackage(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "user-0.txt"), []byte("package:com.android.phone uid:1001\n"), 0o644)
	t.Setenv("MIHOMO_PM_DIR", dir)
	ResetResolverForTests()
	defer ResetResolverForTests()
	pol, err := Parse("0:com.android.phone bypass\n0:not.installed bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	res := Resolve(pol)
	if res.Mode != "blacklist" {
		t.Errorf("mode=%s", res.Mode)
	}
	if len(res.IncludeUID) != 0 || len(res.ExcludeUID) != 1 || res.ExcludeUID[0] != 1001 {
		t.Errorf("include=%v exclude=%v", res.IncludeUID, res.ExcludeUID)
	}
	if len(res.Unresolved) != 1 || res.Unresolved[0] != "0:not.installed" {
		t.Errorf("unresolved=%v", res.Unresolved)
	}
	if len(res.Warnings) == 0 {
		t.Errorf("expected warning for unresolved package")
	}
}

func TestParseErrors(t *testing.T) {
	cases := []string{
		"com.android.phone bypass",
		"x:com.foo bypass",
		"0:com.foo",
		"0:com.foo weird",
		"0:bad package!",
		"-1:com.foo bypass",
	}
	for _, c := range cases {
		if _, err := Parse(c); err == nil {
			t.Errorf("expected error for %q", c)
		}
	}
}

func TestExplicitModesAndLegacyInference(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "user-0.txt"), []byte(
		"package:com.android.phone uid:1001\npackage:com.example.a uid:10123\npackage:com.example.b uid:10124\n"), 0o644)
	t.Setenv("MIHOMO_PM_DIR", dir)
	InvalidateResolver()
	defer InvalidateResolver()

	// No header, empty policy: old empty semantics become the explicit "off" name.
	if got := EffectiveMode(&Policy{}); got != ModeOff {
		t.Fatalf("empty legacy effective mode = %q", got)
	}

	off, err := Parse("# app-policy-mode: off\n0:com.example.a proxy\n0:com.example.b bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	ro := Resolve(off)
	if ro.Mode != ModeOff || len(ro.IncludeUID) != 0 {
		t.Fatalf("off mode applied user entries: %+v", ro)
	}
	if len(ro.Entries) != 3 { // two dormant entries + synthetic hard-coded phone protection (1001)
		t.Logf("off entries: %+v", ro.Entries)
	}
	for _, uid := range ro.ExcludeUID {
		if uid == 10123 || uid == 10124 {
			t.Fatalf("off mode must not apply editable entries: exclude=%v", ro.ExcludeUID)
		}
	}

	black, err := Parse("# app-policy-mode: blacklist\n0:com.example.a bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	rb := Resolve(black)
	if rb.Mode != ModeBlacklist || len(rb.IncludeUID) != 0 || !containsUID(rb.ExcludeUID, 10123) {
		t.Fatalf("blacklist resolution = %+v", rb)
	}

	white, err := Parse("# app-policy-mode: whitelist\n0:com.example.a proxy\n0:com.example.b bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	rw := Resolve(white)
	if rw.Mode != ModeWhitelist || len(rw.IncludeUID) != 1 || rw.IncludeUID[0] != 10123 {
		t.Fatalf("whitelist resolution = %+v", rw)
	}
	if !containsUID(rw.ExcludeUID, 10124) {
		t.Fatalf("legacy explicit bypass exception lost in whitelist: %v", rw.ExcludeUID)
	}

	if _, err := Parse("# app-policy-mode: blacklist\n0:com.example.a proxy\n"); err == nil {
		t.Fatal("blacklist with proxy entry must be rejected")
	}
}

func TestProtectedOverridesEditableProxyAndAddsOverlay(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "user-0.txt"), []byte(
		"package:com.android.phone uid:1001\npackage:com.example.a uid:10123\n"), 0o644)
	t.Setenv("MIHOMO_PM_DIR", dir)
	InvalidateResolver()
	defer InvalidateResolver()

	pol, err := Parse("0:com.android.phone proxy\n0:com.example.a proxy\n")
	if err != nil {
		t.Fatal(err)
	}
	res := Resolve(pol)
	if res.Mode != ModeWhitelist {
		t.Fatalf("legacy mode=%s", res.Mode)
	}
	if containsUID(res.IncludeUID, 1001) {
		t.Fatalf("protected phone must never be included: %v", res.IncludeUID)
	}
	if !containsUID(res.ExcludeUID, 1001) {
		t.Fatalf("protected phone must be excluded: %v", res.ExcludeUID)
	}
	protectedSeen := false
	for _, e := range res.Entries {
		if e.UserID == 0 && e.Package == "com.android.phone" {
			if !e.Protected {
				t.Fatalf("phone entry not marked protected: %+v", e)
			}
			protectedSeen = true
		}
	}
	if !protectedSeen {
		t.Fatal("phone entry missing from resolution")
	}
}

func TestDuplicatePolicyKeyWarns(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "user-0.txt"), []byte("package:com.example.a uid:10123\n"), 0o644)
	t.Setenv("MIHOMO_PM_DIR", dir)
	InvalidateResolver()
	defer InvalidateResolver()
	pol, err := Parse("0:com.example.a bypass\n0:com.example.a bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	res := Resolve(pol)
	warned := false
	for _, w := range res.Warnings {
		if strings.HasPrefix(w, "duplicate policy") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("duplicate warning missing: %v", res.Warnings)
	}
}

func TestResolverRefreshesWhenPackagesListChanges(t *testing.T) {
	dir := t.TempDir()
	pl := filepath.Join(dir, "packages.list")
	if err := os.WriteFile(pl, []byte("com.example.a 10123 0 /data/user/0/com.example.a default\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MIHOMO_PM_DIR", "")
	t.Setenv("MIHOMO_PACKAGES_LIST", pl)
	InvalidateResolver()
	defer InvalidateResolver()

	pol, err := Parse("0:com.example.a bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	if r := Resolve(pol); !containsUID(r.ExcludeUID, 10123) {
		t.Fatalf("initial uid not resolved: %v", r.ExcludeUID)
	}
	if err := os.WriteFile(pl, []byte("com.example.a 10124 0 /data/user/0/com.example.a default\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Force a visible mtime change even on filesystems with coarse timestamps.
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(pl, future, future)
	// Do not call InvalidateResolver here: Resolve must notice the stamp change.
	r := Resolve(pol)
	if !containsUID(r.ExcludeUID, 10124) || containsUID(r.ExcludeUID, 10123) {
		t.Fatalf("resolver cache did not refresh: exclude=%v", r.ExcludeUID)
	}
}

func containsUID(list []uint32, want uint32) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
