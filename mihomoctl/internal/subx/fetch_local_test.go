package subx

import (
	"errors"
	"strings"
	"testing"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/localpath"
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

// The shared validation and read logic (allowlist, single decode, symlink
// recheck, post-open recheck, byte cap) lives in internal/localpath and is
// tested there once (localpath_test.go). These tests pin the subx-specific
// surface: the production wiring (fixed roots, no env backdoor) and the
// subscription wording/retryability mapping of shared rejections.

// TestSubscriptionRejectErrorMapping pins that every shared rejection kind is
// mapped to the M3 fix's codes and wording, and that every rejection is a
// non-retryable FetchError (auto never proxies a local read retry).
func TestSubscriptionRejectErrorMapping(t *testing.T) {
	cases := []struct {
		rej  *localpath.Reject
		code string
	}{
		{&localpath.Reject{Kind: localpath.KindEmpty}, errs.CodeUsage},
		{&localpath.Reject{Kind: localpath.KindEncoding}, errs.CodeUsage},
		{&localpath.Reject{Kind: localpath.KindScheme}, errs.CodeUsage},
		{&localpath.Reject{Kind: localpath.KindNUL}, errs.CodeUsage},
		{&localpath.Reject{Kind: localpath.KindOutside, Path: "/data/data/com.foo/db"}, "path_not_allowed"},
		{&localpath.Reject{Kind: localpath.KindSymlink, Path: "/sdcard/escape.yaml"}, "path_not_allowed"},
		{&localpath.Reject{Kind: localpath.KindMissing, Path: "/sdcard/gone.yaml"}, errs.CodeNotFound},
		{&localpath.Reject{Kind: localpath.KindOpen, Path: "/sdcard/locked.yaml"}, errs.CodeNotFound},
		{&localpath.Reject{Kind: localpath.KindNotRegular, Path: "/sdcard/dir"}, errs.CodeNotFound},
		{&localpath.Reject{Kind: localpath.KindTooLarge, Path: "/sdcard/big.yaml"}, errs.CodeFetch},
		{&localpath.Reject{Kind: localpath.KindRead, Path: "/sdcard/io.yaml", Err: errors.New("boom")}, errs.CodeFetch},
	}
	for _, c := range cases {
		err := subscriptionRejectError(c.rej, localSubAllowedRoots)
		if err == nil {
			t.Fatalf("kind %s must produce an error", c.rej.Kind)
		}
		if code := errCode(t, err); code != c.code {
			t.Fatalf("kind %s: code=%s want %s", c.rej.Kind, code, c.code)
		}
		var fe *FetchError
		if !errors.As(err, &fe) || fe.Retryable {
			t.Fatalf("kind %s rejection must be a non-retryable FetchError", c.rej.Kind)
		}
	}
	// Allowlist rejections carry the Chinese guidance naming the allowed
	// directories (M3 requirement).
	for _, kind := range []localpath.Kind{localpath.KindOutside, localpath.KindSymlink} {
		msg := subscriptionRejectError(&localpath.Reject{Kind: kind, Path: "/x"}, localSubAllowedRoots).Error()
		if !strings.Contains(msg, "/sdcard/") || !strings.Contains(msg, "/storage/emulated/0/") {
			t.Fatalf("kind %s message must name the allowed dirs: %s", kind, msg)
		}
	}
}

// TestFetchAttemptLocalUsesFixedProductionAllowlist exercises the production
// wiring: fetchAttempt passes the fixed localSubAllowedRoots (no injection),
// rejections carry path_not_allowed and are not retryable, unsupported schemes
// keep the existing usage error, and no environment variable can widen the
// allowlist (M3/#011 forbid env backdoors).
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
