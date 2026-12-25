package cmd

import (
	"os"
	"testing"

	"mihomoctl/internal/apppolicy"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
)

// Task #019 observability: status reports the effective exclude set from the
// snapshot published at commit time, without running package queries.
func TestStatusAppPolicySnapshotStates(t *testing.T) {
	setAutostartTestEnv(t)
	p := paths.Load()
	if err := p.EnsureDataDirs(); err != nil {
		t.Fatal(err)
	}
	rt := []byte("listeners:\n  - type: ebpf\n")
	if err := os.WriteFile(p.RuntimeConfig(), rt, 0o600); err != nil {
		t.Fatal(err)
	}

	statusAppPolicy := func(t *testing.T) map[string]any {
		t.Helper()
		got, err := cmdStatus(nil)
		if err != nil {
			t.Fatalf("status: %v", err)
		}
		configured, ok := got.(map[string]any)["configured"].(map[string]any)
		if !ok {
			t.Fatalf("status has no configured object: %#v", got)
		}
		ap, ok := configured["app_policy"].(map[string]any)
		if !ok {
			t.Fatalf("configured.app_policy missing: %#v", configured)
		}
		return ap
	}

	// Missing snapshot: an honest note instead of fabricated excludes.
	ap := statusAppPolicy(t)
	if ap["snapshot"] != "missing" {
		t.Fatalf("app_policy without snapshot = %#v, want snapshot=missing", ap)
	}

	// Published snapshot: effective excludes with layers, matched to runtime.
	// Task #020: uid 0 and the 0:9999 range are gone; the platform critical set
	// is attributed to critical_aid; the telephony/controller boundary is a
	// package-name list (exclude_packages).
	sha := fsx.SHA256Bytes(rt)
	res := &apppolicy.Resolution{
		Mode:           "blacklist",
		ExcludePackage: []string{"com.android.phone", "com.miobpf.manager"},
		Effective: []apppolicy.EffectiveExclude{
			{Kind: "uid", UID: 1000, Layer: apppolicy.LayerCriticalAID, Reason: "platform critical AID 1000 (user 0)"},
			{Kind: "uid", UID: 10311, Layer: apppolicy.LayerUserPolicy, Reason: "user policy: 0:com.miobpf.manager bypass entry"},
		},
	}
	if err := apppolicy.SaveSnapshot(p.AppPolicySnapshot(), apppolicy.SnapshotFrom(res, sha)); err != nil {
		t.Fatal(err)
	}
	ap = statusAppPolicy(t)
	if ap["runtime_match"] != true {
		t.Fatalf("runtime_match = %#v, want true", ap["runtime_match"])
	}
	if ap["mode"] != "blacklist" {
		t.Fatalf("mode = %#v", ap["mode"])
	}
	eff, ok := ap["effective_excludes"].([]apppolicy.EffectiveExclude)
	if !ok || len(eff) != 2 {
		t.Fatalf("effective_excludes = %#v", ap["effective_excludes"])
	}
	layers := map[string]bool{}
	for _, e := range eff {
		layers[e.Layer] = true
	}
	for _, want := range []string{apppolicy.LayerCriticalAID, apppolicy.LayerUserPolicy} {
		if !layers[want] {
			t.Fatalf("effective_excludes missing layer %q: %+v", want, eff)
		}
	}
	pkgs, ok := ap["exclude_packages"].([]string)
	if !ok || len(pkgs) != 2 {
		t.Fatalf("exclude_packages = %#v", ap["exclude_packages"])
	}
	for _, want := range []string{"com.android.phone", "com.miobpf.manager"} {
		found := false
		for _, p := range pkgs {
			if p == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("exclude_packages missing %s: %+v", want, pkgs)
		}
	}
	if gen, ok := ap["generation"].(int); !ok || gen != 0 {
		t.Fatalf("generation = %#v, want 0 (status carries the snapshot generation)", ap["generation"])
	}

	// Stale snapshot (runtime changed since commit): runtime_match false.
	if err := os.WriteFile(p.RuntimeConfig(), []byte("listeners:\n  - type: ebpf\n  - changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ap = statusAppPolicy(t)
	if ap["runtime_match"] != false {
		t.Fatalf("runtime_match after runtime change = %#v, want false", ap["runtime_match"])
	}
}
