package apppolicy

import (
	"os"
	"path/filepath"
	"testing"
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
	if len(exc) != 1 || exc[0] != 0 {
		t.Fatalf("root UID 0 must be excluded even for an empty policy: %v", local)
	}
	if len(applied.ExcludeUID) != 1 || applied.ExcludeUID[0] != 0 {
		t.Fatalf("resolution does not report UID0 exclusion: %+v", applied.ExcludeUID)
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
