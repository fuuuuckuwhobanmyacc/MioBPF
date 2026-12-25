package configx

import (
	"os"
	"strings"
	"testing"
	"time"

	"mihomoctl/internal/apppolicy"
	"mihomoctl/internal/breakerx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/rescuex"
)

// Task #022a (v3 stage 3-2a): the TTL rescue overlay composes with the circuit
// breaker fallback at the same build level. An open window re-applies the full
// exclusion on every build; an expired window revokes it on the next build; a
// corrupt state degrades with a warning instead of fabricating state; both
// overlays together record both reasons and never duplicate the entries.

func rescueTestPaths(t *testing.T) paths.Paths {
	t.Helper()
	return breakerTestPaths(t) // same layout: temp module/data/runtime dirs
}

func enableRescue(t *testing.T, p paths.Paths, ttl time.Duration) *rescuex.State {
	t.Helper()
	now := time.Now()
	st := &rescuex.State{
		Enabled:   true,
		EnabledAt: now.UTC().Format(time.RFC3339),
		TTL:       ttl.String(),
		ExpiresAt: now.Add(ttl).UTC().Format(time.RFC3339),
		Source:    rescuex.SourceCLI,
	}
	if err := rescuex.SaveState(p.RescueState(), st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestApplyRescueFallbackClosedChangesNothing(t *testing.T) {
	p := rescueTestPaths(t)
	merged := ebpfMerged()
	appRes := &apppolicy.Resolution{Mode: "blacklist", ExcludeUID: []uint32{1000}}
	if w := applyRescueFallback(p, merged, appRes); w != "" {
		t.Fatalf("closed rescue must not warn, got %q", w)
	}
	if appRes.RescueReason != "" {
		t.Fatalf("closed rescue must not mark the resolution: %q", appRes.RescueReason)
	}
	for _, uid := range appRes.ExcludeUID {
		if uid == 0 {
			t.Fatalf("closed rescue must not add uid 0: %v", appRes.ExcludeUID)
		}
	}
}

func TestApplyRescueFallbackActiveAppliesOverlay(t *testing.T) {
	p := rescueTestPaths(t)
	enableRescue(t, p, 10*time.Minute)
	merged := ebpfMerged()
	appRes := &apppolicy.Resolution{Mode: "blacklist", ExcludeUID: []uint32{1000}}
	w := applyRescueFallback(p, merged, appRes)
	if w == "" || !strings.Contains(w, "ttl rescue active") {
		t.Fatalf("active rescue must warn, got %q", w)
	}
	if appRes.RescueReason != "ttl_rescue" {
		t.Fatalf("RescueReason = %q, want ttl_rescue", appRes.RescueReason)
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
	// Attribution: the added entries carry the ttl_rescue layer.
	var uid0, rng09999 bool
	for _, e := range appRes.Effective {
		if e.Layer != apppolicy.LayerTTLRescue {
			continue
		}
		if e.Kind == "uid" && e.UID == 0 {
			uid0 = true
		}
		if e.Kind == "range" && e.Range == "0:9999" {
			rng09999 = true
		}
	}
	if !uid0 || !rng09999 {
		t.Fatalf("overlay entries must be attributed to ttl_rescue: %+v", appRes.Effective)
	}
}

func TestApplyRescueFallbackExpiredRevokesOnNextBuild(t *testing.T) {
	p := rescueTestPaths(t)
	now := time.Now()
	// A window that already passed: the next build must NOT re-apply it.
	st := &rescuex.State{
		Enabled:   true,
		EnabledAt: now.Add(-11 * time.Minute).UTC().Format(time.RFC3339),
		TTL:       "10m0s",
		ExpiresAt: now.Add(-1 * time.Minute).UTC().Format(time.RFC3339),
		Source:    rescuex.SourceCLI,
	}
	if err := rescuex.SaveState(p.RescueState(), st); err != nil {
		t.Fatal(err)
	}
	merged := ebpfMerged()
	appRes := &apppolicy.Resolution{Mode: "blacklist", ExcludeUID: []uint32{1000}}
	if w := applyRescueFallback(p, merged, appRes); w != "" {
		t.Fatalf("expired rescue must not warn (overlay revoked), got %q", w)
	}
	if appRes.RescueReason != "" {
		t.Fatalf("expired rescue must not mark the resolution: %q", appRes.RescueReason)
	}
	for _, uid := range appRes.ExcludeUID {
		if uid == 0 {
			t.Fatalf("expired rescue must not add uid 0: %v", appRes.ExcludeUID)
		}
	}
}

func TestApplyRescueFallbackCorruptStateDegrades(t *testing.T) {
	p := rescueTestPaths(t)
	if err := os.WriteFile(p.RescueState(), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	merged := ebpfMerged()
	appRes := &apppolicy.Resolution{Mode: "blacklist", ExcludeUID: []uint32{1000}}
	w := applyRescueFallback(p, merged, appRes)
	if w == "" || !strings.Contains(w, "unreadable") {
		t.Fatalf("corrupt state must warn about degradation, got %q", w)
	}
	if appRes.RescueReason != "" {
		t.Fatalf("corrupt state must not fabricate an active rescue: %q", appRes.RescueReason)
	}
}

// Build-level idempotency: applying the rescue overlay twice on the same
// resolution changes nothing (the breaker path already proves its own).
func TestApplyRescueFallbackIdempotent(t *testing.T) {
	p := rescueTestPaths(t)
	enableRescue(t, p, 10*time.Minute)
	merged := ebpfMerged()
	appRes := &apppolicy.Resolution{Mode: "blacklist", ExcludeUID: []uint32{1000}}
	if w := applyRescueFallback(p, merged, appRes); w == "" {
		t.Fatal("first apply must warn")
	}
	before := len(appRes.Effective)
	if w := applyRescueFallback(p, merged, appRes); w == "" {
		t.Fatal("second apply must warn (window still active)")
	}
	if len(appRes.Effective) != before {
		t.Fatalf("overlay must be idempotent: effective %d -> %d", before, len(appRes.Effective))
	}
}

// Breaker tripped + rescue active: both overlays compose, both reasons are
// recorded, and the full-exclusion entries appear exactly once.
func TestRescueAndBreakerComposeWithoutDuplication(t *testing.T) {
	p := rescueTestPaths(t)
	enableRescue(t, p, 10*time.Minute)
	if err := breakerx.SaveState(p.BreakerState(), &breakerx.State{
		Tripped: true, Reason: breakerx.ReasonDNSTimeout,
	}); err != nil {
		t.Fatal(err)
	}
	merged := ebpfMerged()
	appRes := &apppolicy.Resolution{Mode: "blacklist", ExcludeUID: []uint32{1000}}
	if w := applyBreakerFallback(p, merged, appRes); w == "" {
		t.Fatal("breaker overlay must apply")
	}
	if w := applyRescueFallback(p, merged, appRes); w == "" {
		t.Fatal("rescue overlay must apply alongside the breaker")
	}
	if appRes.BreakerReason != "circuit_breaker" || appRes.RescueReason != "ttl_rescue" {
		t.Fatalf("both reasons must be recorded: breaker=%q rescue=%q", appRes.BreakerReason, appRes.RescueReason)
	}
	var uid0Count, rangeCount int
	for _, e := range appRes.Effective {
		if e.Kind == "uid" && e.UID == 0 {
			uid0Count++
		}
		if e.Kind == "range" && e.Range == "0:9999" {
			rangeCount++
		}
	}
	if uid0Count != 1 || rangeCount != 1 {
		t.Fatalf("full-exclusion entries must appear exactly once: uid0=%d range=%d", uid0Count, rangeCount)
	}
	// The breaker applied first, so attribution belongs to it; the rescue
	// reason still rides on the resolution/snapshot.
	var uid0Layer string
	for _, e := range appRes.Effective {
		if e.Kind == "uid" && e.UID == 0 {
			uid0Layer = e.Layer
		}
	}
	if uid0Layer != apppolicy.LayerCircuitBreaker {
		t.Fatalf("uid 0 attribution = %q, want circuit_breaker (first overlay wins)", uid0Layer)
	}
}

// Neither side clears the other: closing the rescue window leaves the breaker
// tripped, and clearing the breaker leaves the rescue window open.
func TestRescueAndBreakerDoNotClearEachOther(t *testing.T) {
	p := rescueTestPaths(t)
	enableRescue(t, p, 10*time.Minute)
	if err := breakerx.SaveState(p.BreakerState(), &breakerx.State{
		Tripped: true, Reason: breakerx.ReasonDNSTimeout,
	}); err != nil {
		t.Fatal(err)
	}
	// Manual rescue off (state-only; the CLI rebuilds afterwards).
	rst, err := rescuex.LoadState(p.RescueState())
	if err != nil {
		t.Fatal(err)
	}
	rst.Enabled = false
	rst.OffAt = time.Now().UTC().Format(time.RFC3339)
	rst.OffReason = rescuex.OffManual
	if err := rescuex.SaveState(p.RescueState(), rst); err != nil {
		t.Fatal(err)
	}
	bst, err := breakerx.LoadState(p.BreakerState())
	if err != nil {
		t.Fatal(err)
	}
	if !bst.Tripped {
		t.Fatal("rescue off must not clear the circuit breaker")
	}
	// Breaker reset (state-only) while a rescue window is open.
	if err := breakerx.SaveState(p.BreakerState(), &breakerx.State{Tripped: false}); err != nil {
		t.Fatal(err)
	}
	rst2, err := rescuex.LoadState(p.RescueState())
	if err != nil {
		t.Fatal(err)
	}
	enableRescue(t, p, 10*time.Minute)
	rst2, err = rescuex.LoadState(p.RescueState())
	if err != nil {
		t.Fatal(err)
	}
	if !rst2.Enabled {
		t.Fatal("breaker reset must not clear the rescue window")
	}
}

// The committed snapshot carries the rescue reason alongside the breaker
// reason so status/diagnose can explain each overlay.
func TestCommitSnapshotCarriesRescueReason(t *testing.T) {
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
			RescueReason:    "ttl_rescue",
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
	if snap.BreakerReason != "circuit_breaker" || snap.RescueReason != "ttl_rescue" {
		t.Fatalf("snapshot must carry both reasons: breaker=%q rescue=%q", snap.BreakerReason, snap.RescueReason)
	}
	if snap.Generation != 4 {
		t.Fatalf("snapshot generation = %d, want 4 (previous + 1)", snap.Generation)
	}
}
