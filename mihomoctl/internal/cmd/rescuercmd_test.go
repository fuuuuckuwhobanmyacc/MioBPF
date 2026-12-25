package cmd

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"mihomoctl/internal/paths"
	"mihomoctl/internal/rescuex"
)

// Task #022a (v3 stage 3-2a): the rescue CLI surface. The full on→commit→
// reload flow needs the real core binary for validation and is covered on the
// device; these unit tests cover the CLI wiring, the TTL validation errors,
// the corrupt-state degradation, the off/expiry no-op guards and the state
// rollback when the build fails (no core binary present).

func rescueTestEnv(t *testing.T) paths.Paths {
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

func rescueOut(t *testing.T, val any) map[string]any {
	t.Helper()
	m, ok := val.(map[string]any)
	if !ok {
		t.Fatalf("rescue result = %#v, want map", val)
	}
	return m
}

func TestRescueStatusDefaults(t *testing.T) {
	rescueTestEnv(t)
	val, err := Dispatch([]string{"rescue", "status"}, nil)
	if err != nil {
		t.Fatalf("rescue status: %v", err)
	}
	out := rescueOut(t, val)
	if out["enabled"] != false || out["remaining_sec"] != 0 || out["source"] != "" {
		t.Fatalf("default rescue status = %+v, want disabled/0/no source", out)
	}
}

func TestRescueStatusCorruptDegrades(t *testing.T) {
	p := rescueTestEnv(t)
	if err := os.WriteFile(p.RescueState(), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	val, err := Dispatch([]string{"rescue", "status"}, nil)
	if err != nil {
		t.Fatalf("rescue status with corrupt state must degrade, got err %v", err)
	}
	out := rescueOut(t, val)
	if out["state"] != "unreadable" || out["note"] == nil {
		t.Fatalf("corrupt rescue status = %+v, want unreadable + note", out)
	}
	if _, fabricated := out["enabled"]; fabricated {
		t.Fatal("corrupt rescue status must not fabricate an enabled window")
	}
}

func TestRescueStatusEnabled(t *testing.T) {
	p := rescueTestEnv(t)
	now := time.Now()
	st := &rescuex.State{
		Enabled:   true,
		EnabledAt: now.UTC().Format(time.RFC3339),
		TTL:       "10m0s",
		ExpiresAt: now.Add(10 * time.Minute).UTC().Format(time.RFC3339),
		Source:    rescuex.SourceCLI,
	}
	if err := rescuex.SaveState(p.RescueState(), st); err != nil {
		t.Fatal(err)
	}
	val, err := Dispatch([]string{"rescue", "status"}, nil)
	if err != nil {
		t.Fatalf("rescue status: %v", err)
	}
	out := rescueOut(t, val)
	if out["enabled"] != true || out["source"] != rescuex.SourceCLI {
		t.Fatalf("enabled rescue status = %+v", out)
	}
	sec, ok := out["remaining_sec"].(int)
	if !ok || sec <= 0 || sec > 600 {
		t.Fatalf("remaining_sec = %v, want within (0, 600]", out["remaining_sec"])
	}
	if out["expired"] != false {
		t.Fatalf("expired = %v, want false inside the window", out["expired"])
	}
}

func TestRescueOnRejectsInvalidTTL(t *testing.T) {
	rescueTestEnv(t)
	for _, bad := range []string{"30s", "0", "-5m", "61m", "abc", "10", "1h"} {
		if _, err := Dispatch([]string{"rescue", "on", "--ttl", bad}, nil); err == nil {
			t.Fatalf("rescue on --ttl %q must be rejected", bad)
		}
	}
	// --ttl without a value, stray positional, unknown subcommand, no args.
	if _, err := Dispatch([]string{"rescue", "on", "--ttl"}, nil); err == nil {
		t.Fatal("rescue on --ttl without value must fail")
	}
	if _, err := Dispatch([]string{"rescue", "on", "extra"}, nil); err == nil {
		t.Fatal("rescue on with a positional must fail")
	}
	if _, err := Dispatch([]string{"rescue", "nope"}, nil); err == nil {
		t.Fatal("unknown rescue subcommand must fail")
	}
	if _, err := Dispatch([]string{"rescue"}, nil); err == nil {
		t.Fatal("rescue without a subcommand must fail")
	}
}

// rescue on with no core binary present must fail and roll the state back to
// the previous (disabled) window — the persisted state never claims an active
// rescue that was never committed.
func TestRescueOnBuildFailureRollsBack(t *testing.T) {
	p := rescueTestEnv(t)
	if _, err := Dispatch([]string{"rescue", "on", "--ttl", "10m"}, nil); err == nil {
		t.Fatal("rescue on without a core binary must fail")
	}
	st, lerr := rescuex.LoadState(p.RescueState())
	if lerr != nil {
		t.Fatalf("LoadState: %v", lerr)
	}
	if st.Enabled {
		t.Fatalf("state must roll back to disabled after a failed build: %+v", st)
	}
}

func TestRescueOffNoOpWhenDisabled(t *testing.T) {
	rescueTestEnv(t)
	val, err := Dispatch([]string{"rescue", "off"}, nil)
	if err != nil {
		t.Fatalf("rescue off: %v", err)
	}
	out := rescueOut(t, val)
	if out["rescued"] != false {
		t.Fatalf("disabled rescue off = %+v, want rescued=false", out)
	}
}

func TestRescueOffCorruptClears(t *testing.T) {
	p := rescueTestEnv(t)
	if err := os.WriteFile(p.RescueState(), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	val, err := Dispatch([]string{"rescue", "off"}, nil)
	if err != nil {
		t.Fatalf("rescue off with corrupt state: %v", err)
	}
	out := rescueOut(t, val)
	if out["rescued"] != false {
		t.Fatalf("corrupt rescue off = %+v, want rescued=false", out)
	}
	st, lerr := rescuex.LoadState(p.RescueState())
	if lerr != nil {
		t.Fatalf("corrupt state must be replaced by a clean file: %v", lerr)
	}
	if st.Enabled {
		t.Fatal("cleared state must be disabled")
	}
}

func TestRescueExpireGuards(t *testing.T) {
	p := rescueTestEnv(t)
	// No window at all: nothing to expire, no rebuild.
	out, err := RescueExpire(p)
	if err != nil {
		t.Fatalf("RescueExpire: %v", err)
	}
	if out["expired"] != false {
		t.Fatalf("RescueExpire without a window = %+v, want expired=false", out)
	}
	// Enabled but still inside the TTL: no-op with a remaining count.
	now := time.Now()
	st := &rescuex.State{
		Enabled:   true,
		EnabledAt: now.UTC().Format(time.RFC3339),
		TTL:       "10m0s",
		ExpiresAt: now.Add(10 * time.Minute).UTC().Format(time.RFC3339),
		Source:    rescuex.SourceCLI,
	}
	if err := rescuex.SaveState(p.RescueState(), st); err != nil {
		t.Fatal(err)
	}
	out, err = RescueExpire(p)
	if err != nil {
		t.Fatalf("RescueExpire inside the window: %v", err)
	}
	if out["expired"] != false {
		t.Fatalf("RescueExpire inside the window = %+v, want expired=false", out)
	}
	if sec, ok := out["remaining_sec"].(int); !ok || sec <= 0 {
		t.Fatalf("remaining_sec = %v, want positive", out["remaining_sec"])
	}
}

// The rescue state file lives in cache/ next to the breaker state and never
// collides with it.
func TestRescueStatePathSeparateFromBreaker(t *testing.T) {
	p := rescueTestEnv(t)
	if filepath.Base(p.RescueState()) != "rescue-state.json" {
		t.Fatalf("rescue state path = %s", p.RescueState())
	}
	if p.RescueState() == p.BreakerState() {
		t.Fatal("rescue and breaker states must be separate files")
	}
}
