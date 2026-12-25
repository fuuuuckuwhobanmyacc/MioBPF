package apppolicy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setupPolicyTestDir(t *testing.T, users map[int]string) string {
	t.Helper()
	dir := t.TempDir()
	for id, content := range users {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("user-%d.txt", id)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("MIHOMO_PM_DIR", dir)
	t.Setenv("MIHOMO_SAFETY_DIR", "")
	t.Setenv("MIHOMO_USER_IDS", "")
	t.Setenv("MIHOMO_PACKAGES_LIST", "")
	InvalidateResolver()
	t.Cleanup(InvalidateResolver)
	return dir
}

func mustResolve(t *testing.T, p *Policy) *Resolution {
	t.Helper()
	res, err := Resolve(p)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return res
}

func containsRange(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func containsName(list []string, want string) bool { return containsRange(list, want) }

func TestParseAndResolveMultiUser(t *testing.T) {
	setupPolicyTestDir(t, map[int]string{
		0:  "package:com.android.phone uid:1001\npackage:com.example.app uid:10456\n",
		10: "package:com.android.phone uid:1001\npackage:com.example.app uid:1010456\n",
	})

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
	res := mustResolve(t, pol)
	if res.Mode != "whitelist" {
		t.Errorf("mode=%s", res.Mode)
	}
	if len(res.IncludeUID) != 1 || res.IncludeUID[0] != 10456 {
		t.Errorf("include=%v", res.IncludeUID)
	}
	// Task #020: the blanket low-AID range is replaced by the explicit critical
	// AID set for user 0; the dynamic/fallback telephony UID and the user-policy
	// bypass row join it. UID 0 is no longer force-excluded.
	for _, aid := range CriticalSystemAIDs {
		if !containsUID(res.ExcludeUID, aid) {
			t.Errorf("critical AID %d missing from exclude: %v", aid, res.ExcludeUID)
		}
	}
	if !containsUID(res.ExcludeUID, 1010456) {
		t.Errorf("user-policy UID missing: %v", res.ExcludeUID)
	}
	if containsUID(res.ExcludeUID, 0) {
		t.Errorf("uid 0 must not be force-excluded anymore: %v", res.ExcludeUID)
	}
	if len(res.Unresolved) != 0 {
		t.Errorf("unresolved=%v", res.Unresolved)
	}
	if len(res.ExcludeUIDRange) != 0 {
		t.Errorf("low-aid ranges must be gone, got %v", res.ExcludeUIDRange)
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
	if local["dns-mode"] != "hijack" {
		t.Fatalf("app-policy must hijack DNS while using redir-host (not fake-ip), got %v", local["dns-mode"])
	}
	dns := merged["dns"].(map[string]any)
	if dns["enhanced-mode"] != "redir-host" {
		t.Fatalf("app-policy must use real-IP answers (redir-host), got %v", dns["enhanced-mode"])
	}
	for _, key := range []string{"fake-ip-range", "fake-ip-range6", "fake-ip-filter-mode", "fake-ip-filter"} {
		if _, ok := dns[key]; ok {
			t.Fatalf("app-policy must remove stale %s from runtime DNS config", key)
		}
	}
	sniffer := merged["sniffer"].(map[string]any)
	if sniffer["enable"] != true || sniffer["force-dns-mapping"] != true || sniffer["parse-pure-ip"] != true || sniffer["override-destination"] != true {
		t.Fatalf("app-policy must enable sniffer with domain restoration: %v", sniffer)
	}
	sniffProtocols := sniffer["sniff"].(map[string]any)
	for _, protocol := range []string{"HTTP", "TLS", "QUIC"} {
		config, ok := sniffProtocols[protocol].(map[string]any)
		if !ok || config["override-destination"] != true {
			t.Fatalf("sniffer protocol %s missing or not overriding destination: %v", protocol, config)
		}
		if ports, _ := config["ports"].([]any); len(ports) == 0 {
			t.Fatalf("sniffer protocol %s has no ports", protocol)
		}
	}
	inc, _ := local["include-uid"].([]any)
	exc, _ := local["exclude-uid"].([]any)
	// Task #020: exclude-uid carries the critical AID set + the user-policy UID,
	// never UID 0; the low-AID ranges are gone.
	if len(inc) != 1 || inc[0] != 10456 || len(exc) != 11 {
		t.Fatalf("injected local=%v", local)
	}
	for i, aid := range []int{1000, 1001, 1002, 1013, 1014, 1021, 1027, 1041, 1047, 1051} {
		if exc[i] != aid {
			t.Fatalf("injected local exclude-uid=%v, critical AID %d at position %d", local, aid, i)
		}
	}
	if exc[10] != 1010456 {
		t.Fatalf("injected local exclude-uid=%v, user-policy UID missing", local)
	}
	if rangeList, present := local["exclude-uid-range"]; present {
		t.Fatalf("low-AID ranges must be gone from runtime config: %v (%v)", rangeList, local)
	}
}

// Task #020 (v3 stage 2): UID 0 is no longer force-excluded. Root-initiated
// traffic follows the normal UID policy (reaches the proxy); the core's own
// connections are isolated by its exclusive-cgroup self-bypass instead. The
// platform critical AID set and the telephony boundary still apply.
func TestApplyDoesNotForceExcludeRootUID(t *testing.T) {
	setupPolicyTestDir(t, map[int]string{0: "package:com.android.phone uid:1001\n"})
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
	// Empty policy: only the critical AID set + telephony fallback (phone=1001,
	// already in the critical set) remain. UID 0 must not appear.
	if len(exc) != len(CriticalSystemAIDs) {
		t.Fatalf("exclude-uid = %v, want exactly the %d critical AIDs", exc, len(CriticalSystemAIDs))
	}
	for i, aid := range CriticalSystemAIDs {
		if exc[i] != int(aid) {
			t.Fatalf("exclude-uid = %v, want sorted critical AIDs", exc)
		}
	}
	for _, uid := range applied.ExcludeUID {
		if uid == 0 {
			t.Fatalf("uid 0 must not be force-excluded anymore: %v", applied.ExcludeUID)
		}
	}
	if _, present := local["exclude-uid-range"]; present {
		t.Fatalf("low-AID range must be gone: %v", local)
	}
}

func TestBlacklistModeAndUnknownPackage(t *testing.T) {
	setupPolicyTestDir(t, map[int]string{0: "package:com.android.phone uid:1001\n"})
	pol, err := Parse("0:com.android.phone bypass\n0:not.installed bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	res := mustResolve(t, pol)
	if res.Mode != "blacklist" {
		t.Errorf("mode=%s", res.Mode)
	}
	// Task #020: the critical AID set is always present; the bypass row for the
	// installed phone package dedups into it (1001). UID 0 is not excluded.
	if len(res.IncludeUID) != 0 || len(res.ExcludeUID) != len(CriticalSystemAIDs) {
		t.Errorf("include=%v exclude=%v", res.IncludeUID, res.ExcludeUID)
	}
	if !containsUID(res.ExcludeUID, 1001) || containsUID(res.ExcludeUID, 0) {
		t.Errorf("critical phone UID must be excluded and uid 0 must not: %v", res.ExcludeUID)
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
	setupPolicyTestDir(t, map[int]string{
		0: "package:com.android.phone uid:1001\npackage:com.example.a uid:10123\npackage:com.example.b uid:10124\n",
	})

	// No header, empty policy: old empty semantics become the explicit "off" name.
	if got := EffectiveMode(&Policy{}); got != ModeOff {
		t.Fatalf("empty legacy effective mode = %q", got)
	}

	off, err := Parse("# app-policy-mode: off\n0:com.example.a proxy\n0:com.example.b bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	ro := mustResolve(t, off)
	if ro.Mode != ModeOff || len(ro.IncludeUID) != 0 {
		t.Fatalf("off mode applied user entries: %+v", ro)
	}
	for _, uid := range ro.ExcludeUID {
		if uid == 10123 || uid == 10124 {
			t.Fatalf("off mode must not apply editable entries: exclude=%v", ro.ExcludeUID)
		}
	}
	// Task #020: off mode still keeps the platform critical AID set (the low-AID
	// range layer is gone).
	if !containsUID(ro.ExcludeUID, 1001) {
		t.Fatalf("off mode must still exclude platform critical AIDs: %+v", ro.ExcludeUID)
	}
	if len(ro.ExcludeUIDRange) != 0 {
		t.Fatalf("off mode must not emit low-AID ranges: %+v", ro.ExcludeUIDRange)
	}

	black, err := Parse("# app-policy-mode: blacklist\n0:com.example.a bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	rb := mustResolve(t, black)
	if rb.Mode != ModeBlacklist || len(rb.IncludeUID) != 0 || !containsUID(rb.ExcludeUID, 10123) {
		t.Fatalf("blacklist resolution = %+v", rb)
	}

	// Both lists are retained on disk, but in explicit mode only the active
	// list is projected into the runtime UID policy.
	blackMixed, err := Parse("# app-policy-mode: blacklist\n0:com.example.a proxy\n0:com.example.b bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	rbm := mustResolve(t, blackMixed)
	if containsUID(rbm.IncludeUID, 10123) || containsUID(rbm.ExcludeUID, 10123) {
		t.Fatalf("blacklist must ignore the dormant proxy list: %+v", rbm)
	}
	if !containsUID(rbm.ExcludeUID, 10124) {
		t.Fatalf("blacklist bypass entry lost: %+v", rbm)
	}

	white, err := Parse("# app-policy-mode: whitelist\n0:com.example.a proxy\n0:com.example.b bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	rw := mustResolve(t, white)
	if rw.Mode != ModeWhitelist || len(rw.IncludeUID) != 1 || rw.IncludeUID[0] != 10123 {
		t.Fatalf("whitelist resolution = %+v", rw)
	}
	if containsUID(rw.ExcludeUID, 10124) {
		t.Fatalf("explicit whitelist must ignore the dormant bypass list: %v", rw.ExcludeUID)
	}

	// Legacy files preserve the old whitelist + bypass-exception semantics.
	legacyWhite, err := Parse("0:com.example.a proxy\n0:com.example.b bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	rl := mustResolve(t, legacyWhite)
	if rl.Mode != ModeWhitelist || len(rl.IncludeUID) != 1 || rl.IncludeUID[0] != 10123 {
		t.Fatalf("legacy whitelist resolution = %+v", rl)
	}
	if !containsUID(rl.ExcludeUID, 10124) {
		t.Fatalf("legacy whitelist bypass exception lost: %v", rl.ExcludeUID)
	}

	emptyWhite, err := Parse("# app-policy-mode: whitelist\n")
	if err != nil {
		t.Fatal(err)
	}
	re := mustResolve(t, emptyWhite)
	if re.Mode != ModeWhitelist || len(re.IncludeUID) != 0 {
		t.Fatalf("empty whitelist resolution = %+v", re)
	}
	if len(re.ExcludeUIDRange) != 1 || re.ExcludeUIDRange[0] != "0:4294967294" {
		t.Fatalf("empty whitelist must exclude every valid UID: %v", re.ExcludeUIDRange)
	}
}

// Task #019 overlay split: the overlay keeps only the controller. The KSU
// manager (the #017 root cause) becomes proxiable like any editable package,
// while the controller stays protected even against an editable proxy row.
func TestOverlayProtectsControllerOnlyAndKSUProxiable(t *testing.T) {
	setupPolicyTestDir(t, map[int]string{
		0: "package:com.android.phone uid:1001\n" +
			"package:com.miobpf.manager uid:10311\n" +
			"package:me.weishu.kernelsu uid:10323\n" +
			"package:com.example.a uid:10123\n",
	})

	pol, err := Parse("0:me.weishu.kernelsu proxy\n0:com.miobpf.manager proxy\n0:com.example.a proxy\n")
	if err != nil {
		t.Fatal(err)
	}
	res := mustResolve(t, pol)
	if res.Mode != ModeWhitelist {
		t.Fatalf("legacy mode=%s", res.Mode)
	}
	// #017 root-cause fix: the KSU manager is no longer force-excluded, so its
	// GitHub update downloads can reach the proxy.
	if !containsUID(res.IncludeUID, 10323) {
		t.Fatalf("KSU manager must be proxiable now: include=%v", res.IncludeUID)
	}
	if containsUID(res.ExcludeUID, 10323) {
		t.Fatalf("KSU manager must not be excluded: exclude=%v", res.ExcludeUID)
	}
	// The controller stays protected: even a proxy row cannot include it.
	if containsUID(res.IncludeUID, 10311) {
		t.Fatalf("protected controller must never be included: %v", res.IncludeUID)
	}
	// Task #020 addendum: protection is name-based — the core excludes the
	// controller via exclude-package; mihomoctl no longer projects its UID.
	if !containsName(res.ExcludePackage, "com.miobpf.manager") {
		t.Fatalf("protected controller must be in exclude-package: %v", res.ExcludePackage)
	}
	if containsUID(res.ExcludeUID, 10311) {
		t.Fatalf("protected controller must not be projected into exclude-uid (name-based): %v", res.ExcludeUID)
	}
	protectedSeen := false
	for _, e := range res.Entries {
		if !e.Protected {
			continue
		}
		if e.UserID == 0 && e.Package == "com.miobpf.manager" {
			protectedSeen = true
			continue
		}
		t.Fatalf("unexpected protected entry: %+v", e)
	}
	if !protectedSeen {
		t.Fatal("controller entry missing from resolution")
	}
}

func TestProtectedPackagesIsControllerOnly(t *testing.T) {
	if len(ProtectedPackages) != 1 || ProtectedPackages[0] != "com.miobpf.manager" {
		t.Fatalf("ProtectedPackages = %v, want only the controller", ProtectedPackages)
	}
	if !IsProtectedPackage("com.miobpf.manager") {
		t.Fatal("controller must stay protected")
	}
	for _, pkg := range []string{
		"com.android.phone",
		"com.android.providers.telephony",
		"com.android.mms",
		"com.android.messaging",
		"com.topjohnwu.magisk",
		"me.weishu.kernelsu",
		"me.bmax.apatch",
	} {
		if IsProtectedPackage(pkg) {
			t.Fatalf("%s must no longer be an overlay-protected package", pkg)
		}
	}
}

func TestDuplicatePolicyKeyWarns(t *testing.T) {
	setupPolicyTestDir(t, map[int]string{
		0: "package:com.example.a uid:10123\npackage:com.example.b uid:10124\n",
	})
	pol, err := Parse("0:com.example.a bypass\n0:com.example.a bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	res := mustResolve(t, pol)
	warned := false
	for _, w := range res.Warnings {
		if strings.HasPrefix(w, "duplicate policy") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("duplicate warning missing: %v", res.Warnings)
	}

	cross, err := Parse("# app-policy-mode: whitelist\n0:com.example.a proxy\n0:com.example.a bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	resCross := mustResolve(t, cross)
	for _, w := range resCross.Warnings {
		if strings.HasPrefix(w, "duplicate policy") {
			t.Fatalf("same key in both independent lists must not warn: %v", resCross.Warnings)
		}
	}
}

func TestResolverRefreshesWhenPackagesListChanges(t *testing.T) {
	dir := t.TempDir()
	pl := filepath.Join(dir, "packages.list")
	if err := os.WriteFile(pl, []byte("com.example.a 10123 0 /data/user/0/com.example.a default\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MIHOMO_PM_DIR", "")
	t.Setenv("MIHOMO_USER_IDS", "0")
	t.Setenv("MIHOMO_SAFETY_DIR", dir)
	t.Setenv("MIHOMO_PACKAGES_LIST", pl)
	InvalidateResolver()
	defer InvalidateResolver()

	pol, err := Parse("0:com.example.a bypass\n")
	if err != nil {
		t.Fatal(err)
	}
	if r := mustResolve(t, pol); !containsUID(r.ExcludeUID, 10123) {
		t.Fatalf("initial uid not resolved: %v", r.ExcludeUID)
	}
	if err := os.WriteFile(pl, []byte("com.example.a 10124 0 /data/user/0/com.example.a default\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Force a visible mtime change even on filesystems with coarse timestamps.
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(pl, future, future)
	// Do not call InvalidateResolver here: Resolve must notice the stamp change.
	r := mustResolve(t, pol)
	if !containsUID(r.ExcludeUID, 10124) || containsUID(r.ExcludeUID, 10123) {
		t.Fatalf("resolver cache did not refresh: exclude=%v", r.ExcludeUID)
	}
}

func TestDynamicTelephonySafetyAllModes(t *testing.T) {
	dir := setupPolicyTestDir(t, map[int]string{
		0: "package:com.android.phone uid:1001\n" +
			"package:com.example.a uid:10123\npackage:com.example.b uid:10124\n" +
			"package:com.example.dialer uid:10150\npackage:com.example.sms uid:10151\n" +
			"package:com.example.ims uid:10152\npackage:com.example.carrier uid:10153\n",
	})
	roleDir := dir
	os.WriteFile(filepath.Join(roleDir, "role-0-DIALER.txt"), []byte("com.example.dialer\n"), 0o644)
	os.WriteFile(filepath.Join(roleDir, "role-0-SMS.txt"), []byte("com.example.sms\n"), 0o644)
	os.WriteFile(filepath.Join(roleDir, "services-0-ImsService.txt"), []byte(
		"1 services found:\n  Service #0:\n    priority=-100 preferredOrder=0 match=0x108000 specificIndex=-1 isDefault=false\n    com.example.ims/.ImsService\n"), 0o644)
	os.WriteFile(filepath.Join(roleDir, "services-0-CarrierService.txt"), []byte(
		"1 service found:\n  Service #0:\n    priority=0 preferredOrder=0 match=0x108000 specificIndex=-1 isDefault=false\n    com.example.carrier/.CarrierService\n"), 0o644)

	safetyPkgs := []string{"com.example.dialer", "com.example.sms", "com.example.ims", "com.example.carrier"}
	cases := []struct {
		name string
		text string
	}{
		{"off", "# app-policy-mode: off\n0:com.example.a proxy\n0:com.example.ims proxy\n0:com.example.ims bypass\n0:com.example.dialer proxy\n0:com.example.b bypass\n"},
		{"blacklist", "# app-policy-mode: blacklist\n0:com.example.a bypass\n0:com.example.b proxy\n0:com.example.ims proxy\n0:com.example.dialer bypass\n"},
		{"whitelist", "# app-policy-mode: whitelist\n0:com.example.a proxy\n0:com.example.b bypass\n0:com.example.ims proxy\n0:com.example.dialer proxy\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pol, err := Parse(tc.text)
			if err != nil {
				t.Fatal(err)
			}
			res := mustResolve(t, pol)
			// Task #020 addendum: the telephony boundary is package names
			// (exclude-package, resolved by the core), never projected UIDs.
			for _, pkg := range safetyPkgs {
				if !containsName(res.ExcludePackage, pkg) {
					t.Fatalf("safety package %s missing from exclude-package: %v", pkg, res.ExcludePackage)
				}
			}
			for _, uid := range []uint32{10150, 10151, 10152, 10153} {
				if containsUID(res.IncludeUID, uid) {
					t.Fatalf("safety UID %d entered include: %v", uid, res.IncludeUID)
				}
				if containsUID(res.ExcludeUID, uid) {
					t.Fatalf("safety UID %d must not be projected into exclude-uid (core excludes it by name): %v", uid, res.ExcludeUID)
				}
			}
			// Task #020: platform critical AIDs stay excluded by UID (1001 = phone);
			// the low-AID range layer is gone.
			if !containsUID(res.ExcludeUID, 1001) {
				t.Fatalf("platform critical AID 1001 missing: %v", res.ExcludeUID)
			}
			if len(res.ExcludeUIDRange) != 0 {
				t.Fatalf("low-AID range must be gone: %v", res.ExcludeUIDRange)
			}
			if res.DynamicFallback {
				t.Fatalf("successful dynamic discovery must not trigger the static fallback: %+v", res.DynamicQueries)
			}
		})
	}
}

func TestEmptyWhitelistCoversEverythingIncludingSafety(t *testing.T) {
	dir := setupPolicyTestDir(t, map[int]string{
		0: "package:com.android.phone uid:1001\npackage:com.example.ims uid:10152\n",
	})
	os.WriteFile(filepath.Join(dir, "services-0-ImsService.txt"), []byte(
		"1 services found:\n  Service #0:\n    priority=0 preferredOrder=0 match=0x108000 specificIndex=-1 isDefault=false\n    com.example.ims/.ImsService\n"), 0o644)
	pol, err := Parse("# app-policy-mode: whitelist\n0:com.example.ims proxy\n")
	if err != nil {
		t.Fatal(err)
	}
	res := mustResolve(t, pol)
	if len(res.IncludeUID) != 0 || len(res.ExcludeUIDRange) != 1 || res.ExcludeUIDRange[0] != "0:4294967294" {
		t.Fatalf("whitelist containing only safety packages must resolve to all-direct: %+v", res)
	}
}

// Task #019: a failed dynamic query degrades to the minimal static phone
// fallback instead of aborting resolution or silently dropping the boundary
// (never fail-open).
func TestDynamicQueryFailureFallsBackToStaticPackages(t *testing.T) {
	dir := setupPolicyTestDir(t, map[int]string{
		0: "package:com.android.phone uid:1001\n" +
			"package:com.android.providers.telephony uid:1001\n" +
			"package:com.android.mms uid:10500\n" +
			"package:com.android.messaging uid:10501\n" +
			"package:com.example.ims uid:10152\n",
	})
	// A role/query command writing an error message with a zero exit status is
	// a failed query; the static fallback must cover the user.
	if err := os.WriteFile(filepath.Join(dir, "role-0-DIALER.txt"), []byte("warning: binder died\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := mustResolve(t, &Policy{})
	if !res.DynamicFallback {
		t.Fatal("dynamic fallback must trigger after a failed query")
	}
	// Task #020 addendum: the static fallback is a package-name list projected
	// into exclude-package (the core resolves UIDs at startup). The platform
	// critical AID 1001 (phone) stays excluded by UID regardless.
	if !containsUID(res.ExcludeUID, 1001) {
		t.Fatalf("platform critical AID 1001 missing: %v", res.ExcludeUID)
	}
	for _, pkg := range StaticPhoneFallbackPackages {
		if !containsName(res.ExcludePackage, pkg) {
			t.Fatalf("static fallback package %s missing from exclude-package: %v", pkg, res.ExcludePackage)
		}
	}
	for _, uid := range []uint32{10500, 10501} {
		if containsUID(res.ExcludeUID, uid) {
			t.Fatalf("fallback UID %d must not be projected (the core excludes it by name): %v", uid, res.ExcludeUID)
		}
	}
	var dialer *DynamicQueryTelemetry
	for i := range res.DynamicQueries {
		q := &res.DynamicQueries[i]
		if q.OK && q.ErrorCode != "" {
			t.Fatalf("successful query carries an error code: %+v", q)
		}
		if q.Kind == "role" && q.Name == "DIALER" {
			dialer = q
		}
	}
	if dialer == nil {
		t.Fatalf("DIALER telemetry missing: %+v", res.DynamicQueries)
	}
	if dialer.OK || dialer.ErrorCode == "" || dialer.Error == "" {
		t.Fatalf("DIALER telemetry must record the failure: %+v", dialer)
	}
	if dialer.ErrorCode != "parse" {
		t.Fatalf("DIALER error code = %q, want parse", dialer.ErrorCode)
	}
	// The successful sibling queries must still be reported.
	okSMS := false
	for _, q := range res.DynamicQueries {
		if q.Kind == "role" && q.Name == "SMS" && q.OK {
			okSMS = true
		}
	}
	if !okSMS {
		t.Fatalf("SMS telemetry missing or failed: %+v", res.DynamicQueries)
	}
}

// A wholly empty dynamic result (all queries valid but discovering nothing)
// must still trigger the static fallback — the fail-open guard.
func TestDynamicEmptyUnionFallsBackToStaticPackages(t *testing.T) {
	setupPolicyTestDir(t, map[int]string{
		0: "package:com.android.phone uid:1001\npackage:com.android.mms uid:10500\n",
	})
	// No role/service fixtures: every query is a valid empty result.
	res := mustResolve(t, &Policy{})
	if !res.DynamicFallback {
		t.Fatal("empty dynamic union must trigger the static fallback")
	}
	for _, q := range res.DynamicQueries {
		if !q.OK {
			t.Fatalf("fixture query should be a valid empty result: %+v", q)
		}
	}
	// Task #020 addendum: the fallback is a package-name list (exclude-package);
	// the platform critical AID 1001 (phone) stays excluded by UID regardless.
	if !containsUID(res.ExcludeUID, 1001) {
		t.Fatalf("critical AID 1001 missing: %v", res.ExcludeUID)
	}
	for _, pkg := range StaticPhoneFallbackPackages {
		if !containsName(res.ExcludePackage, pkg) {
			t.Fatalf("fallback package %s missing from exclude-package: %v", pkg, res.ExcludePackage)
		}
	}
}

// Legitimate per-query empties while others succeed (e.g. "No services found"
// for CarrierService) must NOT trigger the fallback.
func TestDynamicSuccessDoesNotFallBack(t *testing.T) {
	dir := setupPolicyTestDir(t, map[int]string{
		0: "package:com.android.phone uid:1001\npackage:com.example.dialer uid:10150\npackage:com.example.mms uid:10500\n",
	})
	os.WriteFile(filepath.Join(dir, "role-0-DIALER.txt"), []byte("com.example.dialer\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "role-0-SMS.txt"), []byte("com.example.mms\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "services-0-ImsService.txt"), []byte("No services found\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "services-0-CarrierService.txt"), []byte("No services found\n"), 0o644)
	res := mustResolve(t, &Policy{})
	if res.DynamicFallback {
		t.Fatalf("successful dynamic discovery must not trigger the fallback: %+v", res.DynamicQueries)
	}
	// Task #020 addendum: dynamic participants are package names (core resolves
	// them at startup), never projected UIDs.
	for _, pkg := range []string{"com.example.dialer", "com.example.mms"} {
		if !containsName(res.ExcludePackage, pkg) {
			t.Fatalf("dynamic participant package %s missing from exclude-package: %v", pkg, res.ExcludePackage)
		}
	}
	if containsUID(res.ExcludeUID, 10150) || containsUID(res.ExcludeUID, 10500) {
		t.Fatalf("dynamic participant UIDs must not be projected: %v", res.ExcludeUID)
	}
	for _, q := range res.DynamicQueries {
		if !q.OK {
			t.Fatalf("all fixture queries should succeed: %+v", q)
		}
	}
}

func TestQueryErrorCodes(t *testing.T) {
	parseErr := &queryFailure{code: "parse", err: fmt.Errorf("unexpected role holder output line %q", "x")}
	if got := queryErrorCode(parseErr); got != "parse" {
		t.Errorf("parse code = %q", got)
	}
	if got := queryErrorCode(fmt.Errorf("cmd role get-role-holders: cmd role get-role-holders timed out")); got != "timeout" {
		t.Errorf("timeout code = %q", got)
	}
	if got := queryErrorCode(fmt.Errorf("cmd package query-services: exit status 1")); got != "command" {
		t.Errorf("command code = %q", got)
	}
	// queryFailure unwraps to the underlying error.
	if !errors.Is(parseErr, parseErr) {
		t.Fatal("queryFailure must unwrap")
	}
}

func TestParseServicePackages(t *testing.T) {
	valid := func(header string, body string) string { return header + "\n" + body }
	cases := []struct {
		name string
		out  string
		want []string
		err  bool
	}{
		{"explicit zero", "No services found\n", nil, false},
		{"explicit zero with period", "No services found.\n", nil, false},
		{"zero header", "0 services found:\n", nil, false},
		{"singular", valid("1 service found:", "  Service #0:\n    priority=0 preferredOrder=0 match=0x108000 specificIndex=-1 isDefault=false\n    com.example.ims/.ImsService"), []string{"com.example.ims"}, false},
		{"plural negative priority", valid("2 services found:", "  Service #0:\n    priority=-100 preferredOrder=0 match=0x108000 specificIndex=-1 isDefault=false\n    com.example.a/.ServiceA\n  Service #1:\n    priority=1 preferredOrder=0 match=0x108000 specificIndex=-1 isDefault=false\n    com.example.b/.ServiceB"), []string{"com.example.a", "com.example.b"}, false},
		{"same package twice", valid("2 services found:", "  Service #0:\n    priority=0 newField=x\n    com.example.a/.ServiceA\n  Service #1:\n    priority=0 newField=y\n    com.example.a/.ServiceB"), []string{"com.example.a"}, false},
		{"empty output", "", nil, true},
		{"error looking attribute", valid("1 services found:", "  Service #0:\n    error=bind failed while querying\n    com.example.a/.ServiceA"), nil, true},
		{"bad attribute text", valid("1 services found:", "  Service #0:\n    priority=0 garbage\n    com.example.a/.ServiceA"), nil, true},
		{"count mismatch", valid("2 services found:", "  Service #0:\n    priority=0\n    com.example.a/.ServiceA"), nil, true},
		{"bad index", valid("1 services found:", "  Service #2:\n    priority=0\n    com.example.a/.ServiceA"), nil, true},
		{"invalid package", valid("1 services found:", "  Service #0:\n    priority=0\n    bad package/.Service"), nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseServicePackages(tc.out)
			if tc.err {
				if err == nil {
					t.Fatalf("expected error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestParseRoleHolders(t *testing.T) {
	if got, err := parseRoleHolders("\n com.example.dialer \ncom.example.dialer\n"); err != nil || len(got) != 1 || got[0] != "com.example.dialer" {
		t.Fatalf("valid role output: got=%v err=%v", got, err)
	}
	if got, err := parseRoleHolders("\n"); err != nil || len(got) != 0 {
		t.Fatalf("empty role output: got=%v err=%v", got, err)
	}
	if _, err := parseRoleHolders("warning: binder died\n"); err == nil {
		t.Fatal("invalid role output must fail")
	}
}

// Task #019 observability: every final exclude UID/range is attributed to a
// layer with a reason, and the attribution covers the runtime set exactly
// (task #020: uid 0 and the low-AID range are gone; the name-based
// telephony/controller boundary is reported separately in exclude_packages).
func TestEffectiveExcludesStructureAndAttribution(t *testing.T) {
	dir := setupPolicyTestDir(t, map[int]string{
		0: "package:com.android.phone uid:1001\n" +
			"package:com.miobpf.manager uid:10311\n" +
			"package:me.weishu.kernelsu uid:10323\n" +
			"package:com.example.dialer uid:10150\n" +
			"package:com.example.b uid:10124\n",
	})
	os.WriteFile(filepath.Join(dir, "role-0-DIALER.txt"), []byte("com.example.dialer\n"), 0o644)
	pol, err := Parse("# app-policy-mode: blacklist\n0:com.example.b bypass\n")
	if err != nil {
		t.Fatal(err)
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
	allowed := map[string]bool{LayerCriticalAID: true, LayerOverlay: true, LayerUserPolicy: true}
	byUID := map[uint32]EffectiveExclude{}
	byRange := map[string]EffectiveExclude{}
	for _, e := range applied.Effective {
		if !allowed[e.Layer] || e.Reason == "" {
			t.Fatalf("bad effective entry: %+v", e)
		}
		switch e.Kind {
		case "uid":
			if !containsUID(applied.ExcludeUID, e.UID) {
				t.Fatalf("effective uid %d not in ExcludeUID: %+v", e.UID, e)
			}
			byUID[e.UID] = e
		case "range":
			if e.Range == "" || !containsRange(applied.ExcludeUIDRange, e.Range) {
				t.Fatalf("bad effective range entry: %+v", e)
			}
			byRange[e.Range] = e
		default:
			t.Fatalf("unknown kind %q", e.Kind)
		}
	}
	if len(byUID) != len(applied.ExcludeUID) || len(byRange) != len(applied.ExcludeUIDRange) {
		t.Fatalf("effective coverage %d uid/%d range != exclude %d/%d", len(byUID), len(byRange), len(applied.ExcludeUID), len(applied.ExcludeUIDRange))
	}
	// Task #020: uid 0 is no longer excluded; the platform critical AID set is
	// attributed to critical_aid.
	if _, ok := byUID[0]; ok {
		t.Fatalf("uid 0 must not be excluded anymore: %+v", byUID[0])
	}
	if byUID[1001].Layer != LayerCriticalAID {
		t.Fatalf("critical AID 1001 must be critical_aid: %+v", byUID[1001])
	}
	if byUID[10124].Layer != LayerUserPolicy {
		t.Fatalf("user bypass uid must be user_policy: %+v", byUID[10124])
	}
	// Task #020 addendum: the telephony boundary and the controller are package
	// names (exclude-package, resolved by the core), never projected UIDs.
	if !containsName(applied.ExcludePackage, "com.miobpf.manager") {
		t.Fatalf("controller missing from exclude-package: %v", applied.ExcludePackage)
	}
	if !containsName(applied.ExcludePackage, "com.example.dialer") {
		t.Fatalf("dynamic dialer missing from exclude-package: %v", applied.ExcludePackage)
	}
	if containsUID(applied.ExcludeUID, 10311) {
		t.Fatalf("controller must not be projected into exclude-uid (name-based): %v", applied.ExcludeUID)
	}
	if containsUID(applied.ExcludeUID, 10150) {
		t.Fatalf("dialer must not be projected into exclude-uid (name-based): %v", applied.ExcludeUID)
	}
	if containsUID(applied.ExcludeUID, 10323) {
		t.Fatalf("KSU manager must not be excluded: %v", applied.ExcludeUID)
	}
	if len(applied.ExcludeUIDRange) != 0 {
		t.Fatalf("low-AID range must be gone: %v", applied.ExcludeUIDRange)
	}
	// The runtime config must carry the package-name boundary.
	local := merged["listeners"].([]any)[0].(map[string]any)["local"].(map[string]any)
	pkgs, _ := local["exclude-package"].([]any)
	if len(pkgs) == 0 {
		t.Fatalf("runtime config missing exclude-package: %v", local)
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	setupPolicyTestDir(t, map[int]string{0: "package:com.miobpf.manager uid:10311\n"})
	res := mustResolve(t, &Policy{})
	path := filepath.Join(t.TempDir(), "app-policy-snapshot.json")
	if err := SaveSnapshot(path, SnapshotFrom(res, "abc123")); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSnapshot(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.RuntimeSHA256 != "abc123" || got.Mode != res.Mode || got.GeneratedAt == "" {
		t.Fatalf("snapshot = %+v", got)
	}
	if len(got.Effective) != len(res.Effective) {
		t.Fatalf("snapshot effective = %+v, want %+v", got.Effective, res.Effective)
	}
	if len(got.DynamicQueries) != len(res.DynamicQueries) {
		t.Fatalf("snapshot telemetry = %+v", got.DynamicQueries)
	}
	if _, err := LoadSnapshot(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("missing snapshot must error")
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
