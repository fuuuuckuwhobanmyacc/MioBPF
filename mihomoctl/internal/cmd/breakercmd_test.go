package cmd

import (
	"os"
	"testing"
	"time"

	"mihomoctl/internal/breakerx"
	"mihomoctl/internal/paths"
)

// Task #021 (v3 stage 3): the breaker CLI surface. The full trip→commit→reset
// flow needs the real core binary for validation and is covered end-to-end by
// tests/integration.sh; these unit tests cover the CLI wiring, the feed, the
// state machine guards (already-tripped / cooldown lock) and manual-reset
// no-ops without invoking Build.

func breakerTestEnv(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	t.Setenv("MIHOMO_DEV_ROOT", root)
	t.Setenv("MIHOMO_MODULE_DIR", "")
	t.Setenv("MIHOMO_DATA_DIR", "")
	t.Setenv("MIHOMO_RUNTIME_DIR", "")
	p := paths.Load()
	if err := p.EnsureDataDirs(); err != nil {
		t.Fatalf("EnsureDataDirs: %v", err)
	}
	return p
}

func breakerOut(t *testing.T, val any) map[string]any {
	t.Helper()
	m, ok := val.(map[string]any)
	if !ok {
		t.Fatalf("breaker result = %#v, want map", val)
	}
	return m
}

func TestBreakerStatusClosedByDefault(t *testing.T) {
	breakerTestEnv(t)
	val, err := Dispatch([]string{"breaker", "status"}, nil)
	if err != nil {
		t.Fatalf("breaker status: %v", err)
	}
	out := breakerOut(t, val)
	if out["tripped"] != false || out["locked"] != false {
		t.Fatalf("closed breaker: %+v", out)
	}
	feed, _ := out["feed"].(map[string]any)
	if feed == nil || feed["events"] != 0 {
		t.Fatalf("feed summary = %+v, want 0 events", feed)
	}
}

func TestBreakerStatusUnreadableStateDegrades(t *testing.T) {
	p := breakerTestEnv(t)
	if err := writeCorruptBreakerState(t, p); err != nil {
		t.Fatal(err)
	}
	val, err := Dispatch([]string{"breaker", "status"}, nil)
	if err != nil {
		t.Fatalf("breaker status with corrupt state must degrade, got err %v", err)
	}
	out := breakerOut(t, val)
	if out["state"] != "unreadable" {
		t.Fatalf("corrupt state: %+v", out)
	}
}

func TestBreakerInjectAppendsFeed(t *testing.T) {
	p := breakerTestEnv(t)
	val, err := Dispatch([]string{"breaker", "inject", "dns-timeout", "--count", "24"}, nil)
	if err != nil {
		t.Fatalf("breaker inject: %v", err)
	}
	out := breakerOut(t, val)
	if out["injected"] != 24 || out["signal"] != breakerx.SignalDNSTimeout {
		t.Fatalf("inject result = %+v", out)
	}
	events, lerr := breakerx.LoadEvents(p.BreakerEvents())
	if lerr != nil || len(events) != 24 {
		t.Fatalf("feed = %d events (%v), want 24", len(events), lerr)
	}
	for _, e := range events {
		if e.Signal != breakerx.SignalDNSTimeout || e.Source != "sim" {
			t.Fatalf("event = %+v, want sim dns_timeout", e)
		}
	}
}

func TestBreakerInjectRejectsBadInput(t *testing.T) {
	breakerTestEnv(t)
	if _, err := Dispatch([]string{"breaker", "inject", "not-a-signal"}, nil); err == nil {
		t.Fatalf("unknown signal must be a usage error")
	}
	if _, err := Dispatch([]string{"breaker", "inject", "dns-timeout", "--count", "0"}, nil); err == nil {
		t.Fatalf("--count 0 must be a usage error")
	}
	if _, err := Dispatch([]string{"breaker", "inject", "dns-timeout", "--count", "201"}, nil); err == nil {
		t.Fatalf("--count 201 must be a usage error")
	}
	if _, err := Dispatch([]string{"breaker", "inject"}, nil); err == nil {
		t.Fatalf("missing signal must be a usage error")
	}
}

func TestBreakerCheckOnceNoStorm(t *testing.T) {
	p := breakerTestEnv(t)
	out, err := BreakerCheckOnce(p)
	if err != nil {
		t.Fatalf("breaker check: %v", err)
	}
	if out["triggered"] != false || out["reason"] != "" {
		t.Fatalf("empty feed must not trigger: %+v", out)
	}
	if _, has := out["trip_result"]; has {
		t.Fatalf("no trip must occur: %+v", out)
	}
}

// An already-tripped breaker never trips a second time (只触发一次), and the
// cooldown lock rejects trips inside the window — both guards run before any
// Build/Commit, so no core binary is needed here.
func TestBreakerTripGuardsNoSecondCommit(t *testing.T) {
	p := breakerTestEnv(t)
	now := time.Now()
	trippedAt := now.Add(-time.Minute).UTC().Format(time.RFC3339)
	cooldown := now.Add(9 * time.Minute).UTC().Format(time.RFC3339)
	if err := breakerx.SaveState(p.BreakerState(), &breakerx.State{
		Tripped:       true,
		Reason:        breakerx.ReasonDNSTimeout,
		TrippedAt:     trippedAt,
		CooldownUntil: cooldown,
	}); err != nil {
		t.Fatal(err)
	}
	out, err := BreakerTrip(p, breakerx.ReasonDNSTimeout, breakerx.Evidence{})
	if err != nil {
		t.Fatalf("trip on tripped breaker: %v", err)
	}
	if out["already_tripped"] != true || out["tripped"] != true {
		t.Fatalf("already-tripped guard: %+v", out)
	}
	st, lerr := breakerx.LoadState(p.BreakerState())
	if lerr != nil || !st.Tripped || st.TrippedAt != trippedAt {
		t.Fatalf("state must be unchanged: %+v (%v)", st, lerr)
	}
}

func TestBreakerTripCooldownLockRejects(t *testing.T) {
	p := breakerTestEnv(t)
	now := time.Now()
	if err := breakerx.SaveState(p.BreakerState(), &breakerx.State{
		Tripped:       true,
		Reason:        breakerx.ReasonDNSTimeout,
		TrippedAt:     now.Add(-time.Minute).UTC().Format(time.RFC3339),
		CooldownUntil: now.Add(9 * time.Minute).UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	out, err := BreakerTrip(p, breakerx.ReasonCaptivePortal, breakerx.Evidence{})
	if err != nil {
		t.Fatalf("trip inside cooldown: %v", err)
	}
	if out["already_tripped"] != true || out["locked"] != true {
		t.Fatalf("cooldown lock guard: %+v", out)
	}
}

// Manual reset on a closed breaker is a no-op success (no Build/Commit, no
// generation bump): recovery is only meaningful while tripped.
func TestBreakerResetNotTrippedIsNoOp(t *testing.T) {
	breakerTestEnv(t)
	val, err := Dispatch([]string{"breaker", "reset"}, nil)
	if err != nil {
		t.Fatalf("breaker reset on closed breaker: %v", err)
	}
	out := breakerOut(t, val)
	if out["reset"] != false || out["tripped_before"] != false {
		t.Fatalf("reset no-op: %+v", out)
	}
}

func TestBreakerStatusShowsTrippedStateAndFeedSummary(t *testing.T) {
	p := breakerTestEnv(t)
	now := time.Now()
	if err := breakerx.SaveState(p.BreakerState(), &breakerx.State{
		Tripped:       true,
		Reason:        breakerx.ReasonDNSTimeout,
		TrippedAt:     now.Add(-30 * time.Second).UTC().Format(time.RFC3339),
		CooldownUntil: now.Add(breakerx.Cooldown - 30*time.Second).UTC().Format(time.RFC3339),
		Evidence:      breakerx.Evidence{DNSTimeout: &breakerx.WindowStat{Signal: breakerx.SignalDNSTimeout, Count: 24, Window: "60s"}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Dispatch([]string{"breaker", "inject", "dns-timeout", "--count", "3"}, nil); err != nil {
		t.Fatal(err)
	}
	val, err := Dispatch([]string{"breaker", "status"}, nil)
	if err != nil {
		t.Fatalf("breaker status: %v", err)
	}
	out := breakerOut(t, val)
	if out["tripped"] != true || out["reason"] != breakerx.ReasonDNSTimeout || out["locked"] != true {
		t.Fatalf("tripped status: %+v", out)
	}
	if rem, ok := out["cooldown_remaining_sec"].(int); !ok || rem <= 0 || rem > 600 {
		t.Fatalf("cooldown_remaining_sec = %v", out["cooldown_remaining_sec"])
	}
	feed, _ := out["feed"].(map[string]any)
	counts, _ := feed["recent_by_signal"].(map[string]any)
	if n, _ := counts[breakerx.SignalDNSTimeout].(int); n != 3 {
		t.Fatalf("feed recent_by_signal = %+v, want 3 dns_timeout", counts)
	}
}

func TestStatusCommandShowsCircuitBreaker(t *testing.T) {
	p := breakerTestEnv(t)
	// status must include the breaker summary even without a runtime config.
	val, err := Dispatch([]string{"status"}, nil)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	out := breakerOut(t, val)
	configured, _ := out["configured"].(map[string]any)
	cb, _ := configured["circuit_breaker"].(map[string]any)
	if cb == nil {
		t.Fatalf("status must expose configured.circuit_breaker: %+v", configured)
	}
	if cb["tripped"] != false || cb["locked"] != false {
		t.Fatalf("closed breaker in status: %+v", cb)
	}
	_ = p
}

func writeCorruptBreakerState(t *testing.T, p paths.Paths) error {
	t.Helper()
	return os.WriteFile(p.BreakerState(), []byte("{corrupt"), 0o600)
}
