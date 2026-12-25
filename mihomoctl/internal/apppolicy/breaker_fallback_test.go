package apppolicy

import (
	"testing"
)

// Task #021 (v3 stage 3): the circuit breaker fallback re-applies the
// pre-stage-2 full-exclusion set (uid 0 + the blanket 0:9999 range) on top of
// the resolved critical set, keeps the package-name boundary and any
// include-uid list, attributes the added entries to the circuit_breaker layer,
// and marks the resolution so the committed snapshot records the reason.

func TestCircuitBreakerFallbackRestoresFullExclusion(t *testing.T) {
	setupPolicyTestDir(t, map[int]string{0: "package:com.android.phone uid:1001\n"})
	merged := map[string]any{
		"listeners": []any{
			map[string]any{"type": "ebpf", "name": "ebpf-inbound", "local": map[string]any{"data-plane": "cgroup"}},
		},
	}
	res, err := Apply(merged, &Policy{})
	if err != nil || !res.Applied {
		t.Fatalf("apply err=%v applied=%+v", err, res)
	}
	// Baseline (stage 2 semantics): no uid 0, no blanket range.
	if hasUID(res.ExcludeUID, 0) {
		t.Fatalf("baseline must not exclude uid 0: %v", res.ExcludeUID)
	}
	local := merged["listeners"].([]any)[0].(map[string]any)["local"].(map[string]any)
	if _, present := local["exclude-uid-range"]; present {
		t.Fatalf("baseline must not carry a range: %v", local)
	}

	ApplyCircuitBreakerFallback(res, merged)

	// Full exclusion restored: uid 0 + 0:9999, critical set kept.
	if !hasUID(res.ExcludeUID, 0) {
		t.Fatalf("fallback must restore uid 0: %v", res.ExcludeUID)
	}
	if !hasRange(res.ExcludeUIDRange, "0:9999") {
		t.Fatalf("fallback must restore the 0:9999 range: %v", res.ExcludeUIDRange)
	}
	for _, aid := range CriticalSystemAIDs {
		if !hasUID(res.ExcludeUID, uint32(aid)) {
			t.Fatalf("critical AID %d must survive the fallback: %v", aid, res.ExcludeUID)
		}
	}
	// The package-name boundary is kept (old-set safety UIDs equivalent).
	if len(res.ExcludePackage) == 0 {
		t.Fatalf("package boundary must survive the fallback")
	}
	// Listener fields in sync.
	exc, _ := local["exclude-uid"].([]any)
	found0 := false
	for _, v := range exc {
		if n, ok := v.(int); ok && n == 0 {
			found0 = true
		}
	}
	if !found0 {
		t.Fatalf("local exclude-uid must contain 0: %v", exc)
	}
	rng, _ := local["exclude-uid-range"].([]any)
	foundRange := false
	for _, v := range rng {
		if s, ok := v.(string); ok && s == "0:9999" {
			foundRange = true
		}
	}
	if !foundRange {
		t.Fatalf("local exclude-uid-range must contain 0:9999: %v", rng)
	}
	pkg, _ := local["exclude-package"].([]any)
	if len(pkg) == 0 {
		t.Fatalf("local exclude-package must survive: %v", local)
	}
	// Attribution: the added entries carry the circuit_breaker layer.
	var uid0Layer, rangeLayer bool
	for _, e := range res.Effective {
		if e.Layer != LayerCircuitBreaker {
			continue
		}
		if e.Kind == "uid" && e.UID == 0 {
			uid0Layer = true
		}
		if e.Kind == "range" && e.Range == "0:9999" {
			rangeLayer = true
		}
	}
	if !uid0Layer || !rangeLayer {
		t.Fatalf("fallback entries must be attributed to circuit_breaker: %+v", res.Effective)
	}
	// The resolution is marked for the snapshot.
	if res.BreakerReason != "circuit_breaker" {
		t.Fatalf("BreakerReason = %q, want circuit_breaker", res.BreakerReason)
	}
	// Idempotent: applying again changes nothing.
	before := len(res.Effective)
	ApplyCircuitBreakerFallback(res, merged)
	if len(res.Effective) != before {
		t.Fatalf("fallback must be idempotent: effective %d -> %d", before, len(res.Effective))
	}
	// The snapshot carries the reason.
	snap := SnapshotFrom(res, "sha-test")
	if snap.BreakerReason != "circuit_breaker" {
		t.Fatalf("snapshot BreakerReason = %q, want circuit_breaker", snap.BreakerReason)
	}
}

func TestCircuitBreakerFallbackKeepsIncludeAndPackages(t *testing.T) {
	res := &Resolution{
		Mode:           "whitelist",
		IncludeUID:     []uint32{10200},
		ExcludeUID:     []uint32{1000},
		ExcludePackage: []string{"com.android.phone", "com.miobpf.manager"},
	}
	merged := map[string]any{
		"listeners": []any{
			map[string]any{"type": "ebpf", "local": map[string]any{}},
		},
	}
	ApplyCircuitBreakerFallback(res, merged)
	// include-uid list untouched (exclude wins over include in the core).
	if len(res.IncludeUID) != 1 || res.IncludeUID[0] != 10200 {
		t.Fatalf("include-uid must be kept: %v", res.IncludeUID)
	}
	if len(res.ExcludePackage) != 2 {
		t.Fatalf("package boundary must be kept: %v", res.ExcludePackage)
	}
	if !hasUID(res.ExcludeUID, 0) || !hasRange(res.ExcludeUIDRange, "0:9999") {
		t.Fatalf("fallback entries missing: exclude=%v range=%v", res.ExcludeUID, res.ExcludeUIDRange)
	}
	local := merged["listeners"].([]any)[0].(map[string]any)["local"].(map[string]any)
	exc, _ := local["exclude-uid"].([]any)
	if len(exc) != 2 || exc[0] != 0 || exc[1] != 1000 {
		t.Fatalf("local exclude-uid = %v, want sorted [0 1000]", exc)
	}
}
