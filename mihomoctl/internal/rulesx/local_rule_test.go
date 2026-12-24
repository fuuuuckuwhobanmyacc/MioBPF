package rulesx

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/localpath"
)

// ruleErrCode extracts the machine-readable code carried by an error chain.
func ruleErrCode(t *testing.T, err error) string {
	t.Helper()
	var ee *errs.Error
	if !errors.As(err, &ee) {
		t.Fatalf("error does not carry *errs.Error: %v", err)
	}
	return ee.Code
}

// ruleInjectRoot returns a canonical, existing directory usable as an injected
// allowlist root. Canonicalizing through EvalSymlinks keeps the prefix check
// stable on platforms where the temp dir path may resolve through a symlink
// or differ in case.
func ruleInjectRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// TestReadLocalRuleSetAllowsInjectedRoots pins the allow side of the #011
// fix: a regular file inside an injected root is accepted via a plain path,
// via a file:// URL and from a nested directory. roots is injectable; the
// production caller always passes the fixed localpath.AllowedRoots.
func TestReadLocalRuleSetAllowsInjectedRoots(t *testing.T) {
	rootA := ruleInjectRoot(t)
	rootB := ruleInjectRoot(t)
	roots := []string{rootA, rootB}

	plain := filepath.Join(rootB, "rule.mrs")
	content := fakeMRS(0x11)
	if err := os.WriteFile(plain, content, 0o600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(rootB, "rules", "demo.mrs")
	if err := os.MkdirAll(filepath.Dir(nested), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nested, content, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := readLocalRuleSet(plain, roots, localRuleMaxBytes)
	if err != nil {
		t.Fatalf("plain path inside root should be allowed: %v", err)
	}
	if string(got) != string(content) {
		t.Fatal("plain path content mismatch")
	}
	if _, err := readLocalRuleSet("file://"+filepath.ToSlash(plain), roots, localRuleMaxBytes); err != nil {
		t.Fatalf("file:// URL inside root should be allowed: %v", err)
	}
	if _, err := readLocalRuleSet(nested, roots, localRuleMaxBytes); err != nil {
		t.Fatalf("nested path inside root should be allowed: %v", err)
	}
}

// TestReadLocalRuleSetAllowsSymlinkInsideRoot pins that a symlink living
// inside the allowed root and resolving to another file inside the same root
// is not over-blocked (legitimate user-storage layouts).
func TestReadLocalRuleSetAllowsSymlinkInsideRoot(t *testing.T) {
	root := ruleInjectRoot(t)
	inner := filepath.Join(root, "inner.mrs")
	if err := os.WriteFile(inner, fakeMRS(0x21), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias.mrs")
	if err := os.Symlink(inner, alias); err != nil {
		t.Skipf("symlinks unavailable in this test environment: %v", err)
	}
	got, err := readLocalRuleSet(alias, []string{root}, localRuleMaxBytes)
	if err != nil {
		t.Fatalf("in-root symlink should be allowed: %v", err)
	}
	if string(got) != string(fakeMRS(0x21)) {
		t.Fatal("symlinked content mismatch")
	}
}

// TestReadLocalRuleSetRejectsSymlinkEscape pins that a symlink inside the
// allowed root pointing outside it is rejected after symlink resolution.
func TestReadLocalRuleSetRejectsSymlinkEscape(t *testing.T) {
	root := ruleInjectRoot(t)
	outside := filepath.Join(ruleInjectRoot(t), "secret.mrs")
	if err := os.WriteFile(outside, fakeMRS(0x31), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "escape.mrs")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable in this test environment: %v", err)
	}
	_, err := readLocalRuleSet(link, []string{root}, localRuleMaxBytes)
	if err == nil {
		t.Fatal("symlink escape outside the allowed root was not rejected")
	}
	if code := ruleErrCode(t, err); code != "path_not_allowed" {
		t.Fatalf("symlink escape code=%s want path_not_allowed", code)
	}
}

// TestReadLocalRuleSetRejectsSensitivePrefixes pins the production denylist
// behavior: module data dirs, /data/local/tmp, /data/adb, /data/system,
// /data/data, /proc, /sys and anything else outside user storage are rejected
// before the filesystem is touched. Rejection happens on the normalized
// prefix, so these cases are platform-independent.
func TestReadLocalRuleSetRejectsSensitivePrefixes(t *testing.T) {
	cases := []string{
		"/data/data/com.android.providers.telephony/databases/telephony.db",
		"/data/local/tmp/rule.mrs",
		"/data/adb/mihomo-ebpf/rule.mrs",
		"/data/system/packages.list",
		"/proc/self/cmdline",
		"/sys/fs/bpf/mihomo",
		"/etc/passwd",
		"/sdcardX/rule.mrs",             // lookalike prefix; roots end with the separator
		"/storage/emulated/01/rule.mrs", // lookalike under /storage/emulated
		"sdcard/rule.mrs",               // relative path never matches an absolute root
		"file:///data/data/com.foo/db",
		"file:///proc/self/cmdline",
		"file:///data/local/tmp/rule.mrs",
	}
	for _, src := range cases {
		_, err := readLocalRuleSet(src, localpath.AllowedRoots, localRuleMaxBytes)
		if err == nil {
			t.Fatalf("%q should be rejected", src)
		}
		if code := ruleErrCode(t, err); code != "path_not_allowed" {
			t.Fatalf("%q: code=%s want path_not_allowed", src, code)
		}
	}
}

// TestReadLocalRuleSetRejectsTraversal pins that ../ normalization and
// percent-encoded (%2e%2e) traversal are both rejected: file:// sources are
// decoded exactly once before Clean, so encoded traversal cannot sneak past
// the allowlist, and double-encoded input stays a literal (nonexistent)
// filename instead of decoding twice.
func TestReadLocalRuleSetRejectsTraversal(t *testing.T) {
	cases := []string{
		"/sdcard/../data/data/com.foo/db",
		"/storage/emulated/0/../../data/local/tmp/rule.mrs",
		"/sdcard/sub/../../etc/passwd",
		"file:///sdcard/%2e%2e/%2e%2e/data/data/com.foo/db",
		"file:///sdcard/..%2fdata%2fadb%2frule.mrs",
		"file:///storage/emulated/0/%2e%2e%2fproc%2fself%2fcmdline",
		"file:///data%2fdata%2fcom.foo%2fdb",
	}
	for _, src := range cases {
		_, err := readLocalRuleSet(src, localpath.AllowedRoots, localRuleMaxBytes)
		if err == nil {
			t.Fatalf("%q should be rejected", src)
		}
		if code := ruleErrCode(t, err); code != "path_not_allowed" {
			t.Fatalf("%q: code=%s want path_not_allowed", src, code)
		}
	}
	// Decoding happens exactly once: the double-encoded case stays a literal
	// filename. It passes the prefix check, then fails to resolve because it
	// does not exist -> not_found, never a read of the encoded target.
	if _, err := readLocalRuleSet("file:///sdcard/%252e%252e/rule.mrs", localpath.AllowedRoots, localRuleMaxBytes); err == nil || ruleErrCode(t, err) != errs.CodeNotFound {
		t.Fatalf("double-encoded traversal: err=%v want not_found", err)
	}
}

// TestReadLocalRuleSetRejectsDirectory pins that a directory inside an
// allowed root is rejected as not_found (non-regular file), keeping the
// "file not found" semantics for non-regular sources.
func TestReadLocalRuleSetRejectsDirectory(t *testing.T) {
	root := ruleInjectRoot(t)
	sub := filepath.Join(root, "adir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := readLocalRuleSet(sub, []string{root}, localRuleMaxBytes)
	if err == nil || ruleErrCode(t, err) != errs.CodeNotFound {
		t.Fatalf("directory source: err=%v want not_found", err)
	}
}

// TestReadLocalRuleSetEnforcesSizeCap pins the byte cap (fstat precheck +
// limited read + length recheck): content above the cap is rejected as
// fetch_failed; content exactly at the cap is allowed. maxBytes is injectable
// for tests; production always passes localRuleMaxBytes.
func TestReadLocalRuleSetEnforcesSizeCap(t *testing.T) {
	root := ruleInjectRoot(t)
	big := filepath.Join(root, "big.mrs")
	if err := os.WriteFile(big, make([]byte, 64), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readLocalRuleSet(big, []string{root}, 32); err == nil || ruleErrCode(t, err) != errs.CodeFetch {
		t.Fatalf("oversized local rule set: err=%v want fetch_failed", err)
	}
	if _, err := readLocalRuleSet(big, []string{root}, 64); err != nil {
		t.Fatalf("file at cap should be allowed: %v", err)
	}
}

// TestFetchRuleLocalUsesFixedProductionAllowlist exercises the production
// wiring: fetchRule passes the fixed localpath.AllowedRoots (no injection),
// rejections carry path_not_allowed, unsupported schemes and empty sources
// keep the existing usage errors, and no environment variable can widen the
// allowlist (#011 forbids env backdoors).
func TestFetchRuleLocalUsesFixedProductionAllowlist(t *testing.T) {
	p := ruleTestPaths(t)
	cases := []string{
		"/data/data/com.android.providers.telephony/databases/telephony.db",
		"file:///data/local/tmp/rule.mrs",
		"/sdcard/../data/adb/rule.mrs",
		"file:///proc/self/cmdline",
	}
	for _, src := range cases {
		_, _, err := fetchRule(p, src, "", false)
		if err == nil {
			t.Fatalf("%q should be rejected by the production allowlist", src)
		}
		if code := ruleErrCode(t, err); code != "path_not_allowed" {
			t.Fatalf("%q: code=%s want path_not_allowed", src, code)
		}
	}
	if _, _, err := fetchRule(p, "ftp://example.invalid/rule.mrs", "", false); err == nil || ruleErrCode(t, err) != errs.CodeUsage {
		t.Fatalf("ftp scheme: err=%v want usage error", err)
	}
	if _, _, err := fetchRule(p, "  ", "", false); err == nil || ruleErrCode(t, err) != errs.CodeUsage {
		t.Fatalf("empty source: err=%v want usage error", err)
	}
	t.Setenv("MIHOMOCTL_RULE_ROOTS", "/")
	t.Setenv("MIHOMOCTL_RULES_ALLOW_ROOTS", "/sdcard")
	t.Setenv("MIHOMOCTL_LOCAL_RULE_ROOTS", "/")
	if _, _, err := fetchRule(p, "/data/data/com.foo/db", "", false); err == nil || ruleErrCode(t, err) != "path_not_allowed" {
		t.Fatalf("environment override leaked into the allowlist: err=%v", err)
	}
}
