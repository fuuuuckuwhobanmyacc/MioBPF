package localpath

import (
	"os"
	"path/filepath"
	"testing"
)

// TestAllowedRootsAreFixedUserStorageDirs pins the production list: exactly
// the two Android user-writable storage roots, in order. Widening it is a
// deliberate change, never a side effect of configuration (the package reads
// no environment variables or config).
func TestAllowedRootsAreFixedUserStorageDirs(t *testing.T) {
	want := []string{"/sdcard/", "/storage/emulated/0/"}
	if len(AllowedRoots) != len(want) {
		t.Fatalf("AllowedRoots=%v want %v", AllowedRoots, want)
	}
	for i, r := range want {
		if AllowedRoots[i] != r {
			t.Fatalf("AllowedRoots[%d]=%q want %q", i, AllowedRoots[i], r)
		}
	}
}

// TestWithinRootsPrefixSemantics pins that roots match as directory prefixes:
// the root itself and lookalike prefixes never match.
func TestWithinRootsPrefixSemantics(t *testing.T) {
	roots := []string{"/sdcard/", "/storage/emulated/0/"}
	inside := []string{"/sdcard/Download/a.mrs", "/storage/emulated/0/b.mrs", "/sdcard/sub/deep/c.mrs"}
	for _, p := range inside {
		if !WithinRoots(p, roots) {
			t.Errorf("%q should be inside roots", p)
		}
	}
	// The root directory itself never matches: roots are normalized to a
	// separator-terminated prefix, so a bare root path is not "inside".
	if WithinRoots("/sdcard", roots) {
		t.Error("/sdcard (bare root) must not match a directory root")
	}
	if WithinRoots("/storage/emulated/0", roots) {
		t.Error("/storage/emulated/0 (bare root) must not match a directory root")
	}
	lookalikes := []string{"/sdcardX/c.mrs", "/storage/emulated/01/d.mrs", "/storage/emulated/0x/e.mrs", "relative/f.mrs"}
	for _, p := range lookalikes {
		if WithinRoots(p, roots) {
			t.Errorf("%q must not match roots", p)
		}
	}
}

// injectRoot returns a canonical, existing directory usable as an injected
// allowlist root (canonicalized so prefix checks are stable on platforms
// where the temp dir path resolves through a symlink or differs in case).
func injectRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// TestValidateAllowsInjectedRoots pins the allow side: a regular file inside
// an injected root is accepted via a plain path, a file:// URL and a nested
// directory, and the returned path is the cleaned input.
func TestValidateAllowsInjectedRoots(t *testing.T) {
	rootA := injectRoot(t)
	rootB := injectRoot(t)
	roots := []string{rootA, rootB}

	plain := filepath.Join(rootB, "rule.mrs")
	if err := os.WriteFile(plain, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(rootB, "rules", "demo.mrs")
	if err := os.MkdirAll(filepath.Dir(nested), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nested, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, rej := Validate(plain, roots)
	if rej != nil {
		t.Fatalf("plain path inside root should be allowed: %+v", rej)
	}
	if got != plain {
		t.Fatalf("returned path %q want %q", got, plain)
	}
	if _, rej := Validate("file://"+filepath.ToSlash(plain), roots); rej != nil {
		t.Fatalf("file:// URL inside root should be allowed: %+v", rej)
	}
	if _, rej := Validate(nested, roots); rej != nil {
		t.Fatalf("nested path inside root should be allowed: %+v", rej)
	}
}

// TestValidateAllowsSymlinkInsideRoot pins that a symlink living inside the
// allowed root and resolving to another path inside the same root is not
// over-blocked (legitimate user-storage layouts).
func TestValidateAllowsSymlinkInsideRoot(t *testing.T) {
	root := injectRoot(t)
	inner := filepath.Join(root, "inner.mrs")
	if err := os.WriteFile(inner, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias.mrs")
	if err := os.Symlink(inner, alias); err != nil {
		t.Skipf("symlinks unavailable in this test environment: %v", err)
	}
	got, rej := Validate(alias, []string{root})
	if rej != nil {
		t.Fatalf("in-root symlink should be allowed: %+v", rej)
	}
	if got != alias {
		t.Fatalf("returned path %q want %q", got, alias)
	}
}

// TestValidateRejectsSymlinkEscape pins that a symlink inside the allowed root
// pointing outside it is rejected after symlink resolution.
func TestValidateRejectsSymlinkEscape(t *testing.T) {
	root := injectRoot(t)
	outside := filepath.Join(injectRoot(t), "secret.mrs")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "escape.mrs")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable in this test environment: %v", err)
	}
	_, rej := Validate(link, []string{root})
	if rej == nil {
		t.Fatal("symlink escape outside the allowed root was not rejected")
	}
	if rej.Kind != KindSymlink || rej.Kind.Code() != "path_not_allowed" {
		t.Fatalf("symlink escape: kind=%q code=%q want symlink/path_not_allowed", rej.Kind, rej.Kind.Code())
	}
}

// TestValidateRejectKinds pins the rejection classification and its code
// mapping: malformed input is usage, allowlist violations are
// path_not_allowed, unresolvable paths are not_found. Rejection of sensitive
// prefixes happens on the normalized prefix before any filesystem access, so
// the cases are platform-independent.
func TestValidateRejectKinds(t *testing.T) {
	cases := []struct {
		src  string
		kind Kind
		code string
	}{
		{"", KindEmpty, "usage"},
		{"   ", KindEmpty, "usage"},
		{"file:///sdcard/%zz", KindEncoding, "usage"},
		{"ftp://example.invalid/rule.mrs", KindScheme, "usage"},
		{"file://file:///sdcard/rule.mrs", KindScheme, "usage"}, // double scheme stays residual
		{"sdcard\x00/rule.mrs", KindNUL, "usage"},
		{"/data/data/com.foo/db", KindOutside, "path_not_allowed"},
		{"/data/local/tmp/rule.mrs", KindOutside, "path_not_allowed"},
		{"/data/adb/mihomo-ebpf/rule.mrs", KindOutside, "path_not_allowed"},
		{"/data/system/packages.list", KindOutside, "path_not_allowed"},
		{"/proc/self/cmdline", KindOutside, "path_not_allowed"},
		{"/sys/fs/bpf/mihomo", KindOutside, "path_not_allowed"},
		{"/etc/passwd", KindOutside, "path_not_allowed"},
		{"/sdcardX/rule.mrs", KindOutside, "path_not_allowed"},
		{"/storage/emulated/01/rule.mrs", KindOutside, "path_not_allowed"},
		{"sdcard/rule.mrs", KindOutside, "path_not_allowed"}, // relative never matches an absolute root
		{"file:///data/data/com.foo/db", KindOutside, "path_not_allowed"},
		{"file:///proc/self/cmdline", KindOutside, "path_not_allowed"},
	}
	for _, c := range cases {
		_, rej := Validate(c.src, AllowedRoots)
		if rej == nil {
			t.Fatalf("%q should be rejected", c.src)
		}
		if rej.Kind != c.kind || rej.Kind.Code() != c.code {
			t.Fatalf("%q: kind=%q code=%q want kind=%q code=%q", c.src, rej.Kind, rej.Kind.Code(), c.kind, c.code)
		}
	}
}

// TestValidateRejectsTraversal pins that ../ normalization and percent-encoded
// (%2e%2e) traversal are both rejected, and that decoding happens exactly
// once: double-encoded input stays a literal (nonexistent) filename instead
// of decoding twice.
func TestValidateRejectsTraversal(t *testing.T) {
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
		_, rej := Validate(src, AllowedRoots)
		if rej == nil {
			t.Fatalf("%q should be rejected", src)
		}
		if rej.Kind != KindOutside || rej.Kind.Code() != "path_not_allowed" {
			t.Fatalf("%q: kind=%q want outside/path_not_allowed", src, rej.Kind)
		}
	}
	// Decoding happens exactly once: the double-encoded case stays a literal
	// filename. It passes the prefix check, then fails to resolve because it
	// does not exist -> missing/not_found, never a read of the encoded target.
	_, rej := Validate("file:///sdcard/%252e%252e/rule.mrs", AllowedRoots)
	if rej == nil || rej.Kind != KindMissing || rej.Kind.Code() != "not_found" {
		t.Fatalf("double-encoded traversal: rej=%+v want missing/not_found", rej)
	}
}

// TestValidateMissingPath pins that an allowed-root path that does not exist
// resolves to the missing/not_found classification (kept distinct from
// allowlist violations).
func TestValidateMissingPath(t *testing.T) {
	root := injectRoot(t)
	_, rej := Validate(filepath.Join(root, "no-such-file.mrs"), []string{root})
	if rej == nil || rej.Kind != KindMissing || rej.Kind.Code() != "not_found" {
		t.Fatalf("missing file: rej=%+v want missing/not_found", rej)
	}
}

// TestOpenAndReadReturnsContent pins the happy path of the shared read:
// plain path, file:// URL and nested paths inside an injected root all read
// back the exact bytes.
func TestOpenAndReadReturnsContent(t *testing.T) {
	root := injectRoot(t)
	plain := filepath.Join(root, "rule.mrs")
	content := []byte("0123456789abcdef")
	if err := os.WriteFile(plain, content, 0o600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "rules", "demo.mrs")
	if err := os.MkdirAll(filepath.Dir(nested), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nested, content, 0o600); err != nil {
		t.Fatal(err)
	}
	got, rej := OpenAndRead(plain, []string{root}, 1<<20)
	if rej != nil {
		t.Fatalf("plain path read failed: %+v", rej)
	}
	if string(got) != string(content) {
		t.Fatalf("content = %q want %q", got, content)
	}
	if _, rej := OpenAndRead("file://"+filepath.ToSlash(plain), []string{root}, 1<<20); rej != nil {
		t.Fatalf("file:// URL read failed: %+v", rej)
	}
	if _, rej := OpenAndRead(nested, []string{root}, 1<<20); rej != nil {
		t.Fatalf("nested path read failed: %+v", rej)
	}
}

// TestOpenAndReadMissingFile pins the not_found classification for a path
// inside an allowed root that does not exist.
func TestOpenAndReadMissingFile(t *testing.T) {
	root := injectRoot(t)
	_, rej := OpenAndRead(filepath.Join(root, "no-such.mrs"), []string{root}, 1<<20)
	if rej == nil || rej.Kind != KindMissing || rej.Kind.Code() != "not_found" {
		t.Fatalf("missing file: rej=%+v want missing/not_found", rej)
	}
}

// TestOpenAndReadRejectsDirectory pins that a directory inside an allowed
// root is rejected (not a regular file) as not_found, keeping the old
// "file not found" semantics for non-regular sources.
func TestOpenAndReadRejectsDirectory(t *testing.T) {
	root := injectRoot(t)
	sub := filepath.Join(root, "adir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	_, rej := OpenAndRead(sub, []string{root}, 1<<20)
	if rej == nil || rej.Kind != KindNotRegular || rej.Kind.Code() != "not_found" {
		t.Fatalf("directory source: rej=%+v want not_regular/not_found", rej)
	}
}

// TestOpenAndReadEnforcesSizeCap pins the byte cap: content above maxBytes is
// rejected as fetch_failed before being returned (fstat precheck + limited
// read + length recheck).
func TestOpenAndReadEnforcesSizeCap(t *testing.T) {
	root := injectRoot(t)
	big := filepath.Join(root, "big.mrs")
	if err := os.WriteFile(big, make([]byte, 64), 0o600); err != nil {
		t.Fatal(err)
	}
	_, rej := OpenAndRead(big, []string{root}, 32)
	if rej == nil || rej.Kind != KindTooLarge || rej.Kind.Code() != "fetch_failed" {
		t.Fatalf("oversized file: rej=%+v want too_large/fetch_failed", rej)
	}
	// Exactly at the cap is allowed.
	if _, rej := OpenAndRead(big, []string{root}, 64); rej != nil {
		t.Fatalf("file at cap should be allowed: %+v", rej)
	}
}
