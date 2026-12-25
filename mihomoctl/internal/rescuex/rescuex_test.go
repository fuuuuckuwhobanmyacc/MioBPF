package rescuex

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Task #022a (v3 stage 3-2a): the TTL rescue state machine. TTL bounds,
// corrupt-state degradation and the active/expiry semantics are the contract
// the CLI, the build overlay and the daemon watch all rely on.

func TestParseTTLBoundaries(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
		ok   bool
	}{
		{"", DefaultTTL, true}, // default 10 minutes
		{"  10m  ", 10 * time.Minute, true},
		{"1m", MinTTL, true},            // lower bound inclusive
		{"60m", MaxTTL, true},           // upper bound inclusive
		{"90s", 90 * time.Second, true}, // within bounds
		{"30s", 0, false},               // below the 1m floor
		{"0s", 0, false},
		{"0", 0, false},
		{"-5m", 0, false},
		{"61m", 0, false}, // above the 60m ceiling
		{"2h", 0, false},
		{"abc", 0, false},
		{"10", 0, false}, // unit-less duration is invalid
		{"10x", 0, false},
	}
	for _, c := range cases {
		got, err := ParseTTL(c.in)
		if c.ok && err != nil {
			t.Fatalf("ParseTTL(%q) = error %v, want %v", c.in, err, c.want)
		}
		if !c.ok && err == nil {
			t.Fatalf("ParseTTL(%q) = %v, want an error", c.in, got)
		}
		if c.ok && got != c.want {
			t.Fatalf("ParseTTL(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestLoadSaveStateRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rescue-state.json")
	st, err := LoadState(path)
	if err != nil {
		t.Fatalf("missing state must load empty without error: %v", err)
	}
	if st.Enabled {
		t.Fatal("missing state must be disabled")
	}
	now := time.Now()
	st.Enabled = true
	st.EnabledAt = now.UTC().Format(time.RFC3339)
	st.TTL = (10 * time.Minute).String()
	st.ExpiresAt = now.Add(10 * time.Minute).UTC().Format(time.RFC3339)
	st.Source = SourceCLI
	if err := SaveState(path, st); err != nil {
		t.Fatalf("SaveState: %v", err)
	}
	if st.UpdatedAt == "" {
		t.Fatal("SaveState must stamp UpdatedAt")
	}
	back, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if !back.Enabled || back.Source != SourceCLI || back.ExpiresAt != st.ExpiresAt {
		t.Fatalf("round trip mismatch: %+v", back)
	}
}

func TestLoadStateCorruptDegrades(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rescue-state.json")
	if err := os.WriteFile(path, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadState(path); err == nil {
		t.Fatal("corrupt state must be an error so callers degrade honestly")
	}
}

func TestActiveAndRemaining(t *testing.T) {
	now := time.Now()
	active := &State{Enabled: true, ExpiresAt: now.Add(5 * time.Minute).UTC().Format(time.RFC3339)}
	if !active.Active(now) {
		t.Fatal("enabled window inside its TTL must be active")
	}
	if got := active.RemainingSec(now); got <= 0 || got > 300 {
		t.Fatalf("RemainingSec = %d, want within (0, 300]", got)
	}
	expired := &State{Enabled: true, ExpiresAt: now.Add(-time.Second).UTC().Format(time.RFC3339)}
	if expired.Active(now) {
		t.Fatal("expired window must not be active (next build revokes the overlay)")
	}
	if expired.RemainingSec(now) != 0 {
		t.Fatalf("expired RemainingSec = %d, want 0", expired.RemainingSec(now))
	}
	off := &State{Enabled: false, ExpiresAt: now.Add(time.Hour).UTC().Format(time.RFC3339)}
	if off.Active(now) || off.RemainingSec(now) != 0 {
		t.Fatal("disabled state must be inactive with zero remaining")
	}
	bad := &State{Enabled: true, ExpiresAt: "not-a-time"}
	if bad.Active(now) || bad.RemainingSec(now) != 0 {
		t.Fatal("unparseable expiry must never activate the overlay")
	}
}

func TestSummaryFields(t *testing.T) {
	now := time.Now()
	st := &State{
		Enabled:   true,
		EnabledAt: now.Add(-time.Minute).UTC().Format(time.RFC3339),
		TTL:       "10m0s",
		ExpiresAt: now.Add(9 * time.Minute).UTC().Format(time.RFC3339),
		Source:    SourceCLI,
	}
	m := st.Summary(now)
	if m["enabled"] != true || m["source"] != SourceCLI || m["ttl"] != "10m0s" {
		t.Fatalf("summary missing enabled/source/ttl: %+v", m)
	}
	if m["expired"] != false {
		t.Fatalf("summary expired = %v, want false inside the window", m["expired"])
	}
	if sec, ok := m["remaining_sec"].(int); !ok || sec <= 0 {
		t.Fatalf("summary remaining_sec = %v, want positive", m["remaining_sec"])
	}
	expired := &State{Enabled: true, ExpiresAt: now.Add(-time.Second).UTC().Format(time.RFC3339)}
	if expired.Summary(now)["expired"] != true {
		t.Fatal("summary must report expired once the TTL passed")
	}
}
