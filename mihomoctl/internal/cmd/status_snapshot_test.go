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
	sha := fsx.SHA256Bytes(rt)
	res := &apppolicy.Resolution{
		Mode: "blacklist",
		Effective: []apppolicy.EffectiveExclude{
			{Kind: "uid", UID: 0, Layer: apppolicy.LayerOverlay, Reason: "root uid escape for direct CLI/daemon fetches (no SO_MARK bypass in the fixed fork)"},
			{Kind: "uid", UID: 10311, Layer: apppolicy.LayerOverlay, Reason: "protected overlay: com.miobpf.manager"},
			{Kind: "uid", UID: 10150, Layer: apppolicy.LayerDynamicTelephony, Reason: "dynamic telephony: com.example.dialer via role DIALER"},
			{Kind: "range", Range: "0:9999", Layer: apppolicy.LayerLowAID, Reason: "platform AIDs (< 10000) of user 0 are always direct"},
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
	if !ok || len(eff) != 4 {
		t.Fatalf("effective_excludes = %#v", ap["effective_excludes"])
	}
	layers := map[string]bool{}
	for _, e := range eff {
		layers[e.Layer] = true
	}
	for _, want := range []string{apppolicy.LayerOverlay, apppolicy.LayerDynamicTelephony, apppolicy.LayerLowAID} {
		if !layers[want] {
			t.Fatalf("effective_excludes missing layer %q: %+v", want, eff)
		}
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
