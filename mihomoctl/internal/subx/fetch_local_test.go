package subx

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"mihomoctl/internal/errs"
)

// errCode extracts the machine-readable code carried by a fetch error chain.
func errCode(t *testing.T, err error) string {
	t.Helper()
	var ee *errs.Error
	if !errors.As(err, &ee) {
		t.Fatalf("error does not carry *errs.Error: %v", err)
	}
	return ee.Code
}

// injectRoot returns a canonical, existing directory usable as an injected
// allowlist root. Canonicalizing through EvalSymlinks keeps the prefix check
// stable on platforms where the temp dir path may resolve through a symlink
// or differ in case.
func injectRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// TestValidateLocalSubPathAllowsInjectedRoots pins the allow side of the M3
// fix: a regular file inside an injected root is accepted, via a plain path,
// via a file:// URL, and from a nested directory. roots is injectable; the
// production caller always passes the fixed localSubAllowedRoots.
func TestValidateLocalSubPathAllowsInjectedRoots(t *testing.T) {
	rootA := injectRoot(t)
	rootB := injectRoot(t)
	roots := []string{rootA, rootB}

	sub := filepath.Join(rootB, "sub.yaml")
	if err := os.WriteFile(sub, []byte("proxies: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(rootB, "subs", "demo.yaml")
	if err := os.MkdirAll(filepath.Dir(nested), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nested, []byte("proxies: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := validateLocalSubPath(sub, roots)
	if err != nil {
		t.Fatalf("plain path inside root should be allowed: %v", err)
	}
	if got != sub {
		t.Fatalf("returned path %q want %q", got, sub)
	}
	if _, err := validateLocalSubPath("file://"+filepath.ToSlash(sub), roots); err != nil {
		t.Fatalf("file:// URL inside root should be allowed: %v", err)
	}
	if _, err := validateLocalSubPath(nested, roots); err != nil {
		t.Fatalf("nested path inside root should be allowed: %v", err)
	}
}

// TestValidateLocalSubPathAllowsSymlinkInsideRoot pins that a symlink living
// inside the allowed root and resolving to another file inside the same root
// is not over-blocked (legitimate user-storage layouts).
func TestValidateLocalSubPathAllowsSymlinkInsideRoot(t *testing.T) {
	root := injectRoot(t)
	inner := filepath.Join(root, "inner.yaml")
	if err := os.WriteFile(inner, []byte("proxies: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias.yaml")
	if err := os.Symlink(inner, alias); err != nil {
		t.Skipf("symlinks unavailable in this test environment: %v", err)
	}
	got, err := validateLocalSubPath(alias, []string{root})
	if err != nil {
		t.Fatalf("in-root symlink should be allowed: %v", err)
	}
	if got != alias {
		t.Fatalf("returned path %q want %q", got, alias)
	}
}

// TestValidateLocalSubPathRejectsSymlinkEscape pins that a symlink inside the
// allowed root pointing outside it is rejected after symlink resolution.
func TestValidateLocalSubPathRejectsSymlinkEscape(t *testing.T) {
	root := injectRoot(t)
	outside := filepath.Join(injectRoot(t), "secret.yaml")
	if err := os.WriteFile(outside, []byte("secret: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "escape.yaml")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable in this test environment: %v", err)
	}
	_, err := validateLocalSubPath(link, []string{root})
	if err == nil {
		t.Fatal("symlink escape outside the allowed root was not rejected")
	}
	if code := errCode(t, err); code != "path_not_allowed" {
		t.Fatalf("symlink escape code=%s want path_not_allowed", code)
	}
}

// TestValidateLocalSubPathRejectsSensitivePrefixes pins the production
// denylist behavior: module data dirs, /data/local/tmp, /data/adb,
// /data/system, /data/data, /proc, /sys and anything else outside user
// storage are rejected before the filesystem is touched. Rejection happens on
// the normalized prefix, so these cases are platform-independent.
func TestValidateLocalSubPathRejectsSensitivePrefixes(t *testing.T) {
	cases := []string{
		"/data/data/com.android.providers.telephony/databases/telephony.db",
		"/data/local/tmp/sub.yaml",
		"/data/adb/mihomo-ebpf/sub.yaml",
		"/data/system/packages.list",
		"/proc/self/cmdline",
		"/sys/fs/bpf/mihomo",
		"/etc/passwd",
		"/sdcardX/sub.yaml",             // lookalike prefix; roots end with the separator
		"/storage/emulated/01/sub.yaml", // lookalike under /storage/emulated
		"sdcard/sub.yaml",               // relative path never matches an absolute root
		"file:///data/data/com.foo/db",
		"file:///proc/self/cmdline",
		"file:///data/local/tmp/sub.yaml",
	}
	for _, src := range cases {
		_, err := validateLocalSubPath(src, localSubAllowedRoots)
		if err == nil {
			t.Fatalf("%q should be rejected", src)
		}
		if code := errCode(t, err); code != "path_not_allowed" {
			t.Fatalf("%q: code=%s want path_not_allowed", src, code)
		}
	}
}

// TestValidateLocalSubPathRejectsTraversal pins that ../ normalization and
// percent-encoded (%2e%2e) traversal are both rejected: file:// sources are
// decoded exactly once before Clean, so encoded traversal cannot sneak past
// the allowlist, and double-encoded input stays a literal (nonexistent)
// filename instead of decoding twice.
func TestValidateLocalSubPathRejectsTraversal(t *testing.T) {
	cases := []string{
		"/sdcard/../data/data/com.android.providers.telephony/databases/telephony.db",
		"/storage/emulated/0/../../data/local/tmp/sub.yaml",
		"/sdcard/sub/../../etc/passwd",
		"file:///sdcard/%2e%2e/%2e%2e/data/data/com.foo/db",
		"file:///sdcard/..%2fdata%2fadb%2fsub.yaml",
		"file:///storage/emulated/0/%2e%2e%2fproc%2fself%2fcmdline",
		"file:///data%2fdata%2fcom.foo%2fdb",
	}
	for _, src := range cases {
		_, err := validateLocalSubPath(src, localSubAllowedRoots)
		if err == nil {
			t.Fatalf("%q should be rejected", src)
		}
		if code := errCode(t, err); code != "path_not_allowed" {
			t.Fatalf("%q: code=%s want path_not_allowed", src, code)
		}
	}
	// Decoding happens exactly once: the double-encoded case stays a literal
	// filename. It passes the prefix check, then fails to resolve because it
	// does not exist -> not_found, never a read of the encoded target.
	if _, err := validateLocalSubPath("file:///sdcard/%252e%252e/x.yaml", localSubAllowedRoots); err == nil || errCode(t, err) != errs.CodeNotFound {
		t.Fatalf("double-encoded traversal: err=%v want not_found", err)
	}
}

// TestFetchAttemptLocalUsesFixedProductionAllowlist exercises the production
// wiring: fetchAttempt passes the fixed localSubAllowedRoots (no injection),
// rejections carry path_not_allowed and are not retryable, unsupported schemes
// keep the existing usage error, and no environment variable can widen the
// allowlist (M3 forbids env backdoors).
func TestFetchAttemptLocalUsesFixedProductionAllowlist(t *testing.T) {
	p := testPaths(t)
	cases := []string{
		"/data/data/com.android.providers.telephony/databases/telephony.db",
		"file:///data/local/tmp/sub.yaml",
		"/sdcard/../data/adb/sub.yaml",
		"file:///proc/self/cmdline",
	}
	for _, src := range cases {
		_, err := fetchAttempt(p, src, nil, fetchRoute{})
		if err == nil {
			t.Fatalf("%q should be rejected by the production allowlist", src)
		}
		if code := errCode(t, err); code != "path_not_allowed" {
			t.Fatalf("%q: code=%s want path_not_allowed", src, code)
		}
		var fe *FetchError
		if !errors.As(err, &fe) || fe.Retryable {
			t.Fatalf("%q rejection must be a non-retryable FetchError", src)
		}
	}
	if _, err := fetchAttempt(p, "ftp://example.invalid/sub", nil, fetchRoute{}); err == nil || errCode(t, err) != errs.CodeUsage {
		t.Fatalf("ftp scheme: err=%v want usage error", err)
	}
	t.Setenv("MIHOMOCTL_LOCAL_SUB_ROOTS", "/")
	t.Setenv("MIHOMOCTL_SUB_ALLOW_ROOTS", "/sdcard")
	if _, err := fetchAttempt(p, "/data/data/com.foo/db", nil, fetchRoute{}); err == nil || errCode(t, err) != "path_not_allowed" {
		t.Fatalf("environment override leaked into the allowlist: err=%v", err)
	}
}
