package configx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomoctl/internal/apppolicy"
	"mihomoctl/internal/breakerx"
	"mihomoctl/internal/paths"
)

// Task #021 (v3 stage 3): every build re-applies the full-exclusion fallback
// while the protection circuit breaker is tripped, so later merges cannot
// silently switch back. A closed breaker changes nothing; a corrupt breaker
// state degrades with a warning instead of fabricating state.

func breakerTestPaths(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	p := paths.Paths{
		ModuleDir:  filepath.Join(root, "module"),
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
	}
	if err := os.MkdirAll(p.CacheDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func ebpfMerged() map[string]any {
	return map[string]any{
		"listeners": []any{
			map[string]any{"type": "ebpf", "local": map[string]any{}},
		},
	}
}

func listHas(list []any, want string) bool {
	for _, v := range list {
		if s, ok := v.(string); ok && s == want {
			return true
		}
	}
	return false
}

func uidListHas(list []any, want int) bool {
	for _, v := range list {
		if n, ok := v.(int); ok && n == want {
			return true
		}
	}
	return false
}

func TestApplyBreakerFallbackClosedChangesNothing(t *testing.T) {
	p := breakerTestPaths(t)
	merged := ebpfMerged()
	appRes := &apppolicy.Resolution{Mode: "blacklist", ExcludeUID: []uint32{1000}}
	if w := applyBreakerFallback(p, merged, appRes); w != "" {
		t.Fatalf("closed breaker must not warn, got %q", w)
	}
	if appRes.BreakerReason != "" {
		t.Fatalf("closed breaker must not mark the resolution: %q", appRes.BreakerReason)
	}
	for _, uid := range appRes.ExcludeUID {
		if uid == 0 {
			t.Fatalf("closed breaker must not add uid 0: %v", appRes.ExcludeUID)
		}
	}
}

func TestApplyBreakerFallbackTrippedAppliesOverlay(t *testing.T) {
	p := breakerTestPaths(t)
	if err := breakerx.SaveState(p.BreakerState(), &breakerx.State{
		Tripped: true, Reason: breakerx.ReasonDNSTimeout,
	}); err != nil {
		t.Fatal(err)
	}
	merged := ebpfMerged()
	appRes := &apppolicy.Resolution{Mode: "blacklist", ExcludeUID: []uint32{1000}}
	w := applyBreakerFallback(p, merged, appRes)
	if w == "" || !strings.Contains(w, "circuit breaker active") {
		t.Fatalf("tripped breaker must warn, got %q", w)
	}
	if appRes.BreakerReason != "circuit_breaker" {
		t.Fatalf("BreakerReason = %q, want circuit_breaker", appRes.BreakerReason)
	}
	local := merged["listeners"].([]any)[0].(map[string]any)["local"].(map[string]any)
	exc, _ := local["exclude-uid"].([]any)
	if !uidListHas(exc, 0) || !uidListHas(exc, 1000) {
		t.Fatalf("local exclude-uid = %v, want 0 + the critical set", exc)
	}
	rng, _ := local["exclude-uid-range"].([]any)
	if !listHas(rng, "0:9999") {
		t.Fatalf("local exclude-uid-range = %v, want 0:9999", rng)
	}
}

func TestApplyBreakerFallbackCorruptStateDegrades(t *testing.T) {
	p := breakerTestPaths(t)
	if err := os.WriteFile(p.BreakerState(), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	merged := ebpfMerged()
	appRes := &apppolicy.Resolution{Mode: "blacklist", ExcludeUID: []uint32{1000}}
	w := applyBreakerFallback(p, merged, appRes)
	if w == "" || !strings.Contains(w, "unreadable") {
		t.Fatalf("corrupt state must warn about degradation, got %q", w)
	}
	if appRes.BreakerReason != "" {
		t.Fatalf("corrupt state must not fabricate a tripped breaker: %q", appRes.BreakerReason)
	}
}

// The committed snapshot carries the breaker reason so status/diagnose can
// explain why the full exclusion is back, together with the generation bump.
func TestCommitSnapshotCarriesBreakerReason(t *testing.T) {
	p := commitTestPaths(t) // previous snapshot at generation 3
	b := &BuildResult{
		Merged: map[string]any{"proxies": []any{map[string]any{"name": "n1", "type": "ss"}}},
		Bytes:  []byte("runtime-new"),
		SHA256: "sha-new",
		AppPolicy: &apppolicy.Resolution{
			Mode:            "blacklist",
			ExcludeUID:      []uint32{0, 1000},
			ExcludeUIDRange: []string{"0:9999"},
			BreakerReason:   "circuit_breaker",
			Effective: []apppolicy.EffectiveExclude{
				{Kind: "uid", UID: 0, Layer: apppolicy.LayerCircuitBreaker, Reason: "circuit breaker fallback: uid 0 direct (pre-stage-2 full exclusion)"},
				{Kind: "range", Range: "0:9999", Layer: apppolicy.LayerCircuitBreaker, Reason: "circuit breaker fallback: platform AIDs below 10000 direct (pre-stage-2 full exclusion)"},
				{Kind: "uid", UID: 1000, Layer: apppolicy.LayerCriticalAID, Reason: "platform critical AID 1000 (user 0)"},
			},
		},
	}
	if err := Commit(p, b); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	snap, err := apppolicy.LoadSnapshot(p.AppPolicySnapshot())
	if err != nil {
		t.Fatalf("LoadSnapshot: %v", err)
	}
	if snap.BreakerReason != "circuit_breaker" {
		t.Fatalf("snapshot BreakerReason = %q, want circuit_breaker", snap.BreakerReason)
	}
	if snap.Generation != 4 {
		t.Fatalf("snapshot generation = %d, want 4 (previous + 1)", snap.Generation)
	}
	var uid0, rng bool
	for _, e := range snap.Effective {
		if e.Layer != apppolicy.LayerCircuitBreaker {
			continue
		}
		if e.Kind == "uid" && e.UID == 0 {
			uid0 = true
		}
		if e.Kind == "range" && e.Range == "0:9999" {
			rng = true
		}
	}
	if !uid0 || !rng {
		t.Fatalf("snapshot effective excludes must carry the circuit_breaker entries: %+v", snap.Effective)
	}
}
