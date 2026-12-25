package breakerx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mihomoctl/internal/paths"
)

func ev(signal string, at time.Time) Event {
	return Event{TS: at.Unix(), Signal: signal, Source: "test"}
}

func evs(signal string, n int, at time.Time, step time.Duration) []Event {
	out := make([]Event, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, ev(signal, at.Add(-time.Duration(i)*step)))
	}
	return out
}

// --- DNS window -----------------------------------------------------------

func TestDNSWindowThresholds(t *testing.T) {
	now := time.Unix(1700000000, 0)

	t.Run("8 timeouts no successes trips", func(t *testing.T) {
		_, evd, hit := Evaluate(evs(SignalDNSTimeout, 8, now, time.Second), now)
		if !hit {
			t.Fatalf("8 timeouts in 60s must trip")
		}
		if evd.DNSTimeout.Count != 8 || evd.DNSTimeout.SuccessRate != 0 {
			t.Fatalf("dns stat = %+v", evd.DNSTimeout)
		}
	})

	t.Run("7 timeouts do not trip", func(t *testing.T) {
		_, _, hit := Evaluate(evs(SignalDNSTimeout, 7, now, time.Second), now)
		if hit {
			t.Fatalf("7 timeouts must not trip (threshold is 8)")
		}
	})

	t.Run("exactly 50% success does not trip", func(t *testing.T) {
		list := evs(SignalDNSTimeout, 8, now, time.Second)
		list = append(list, evs(SignalDNSSuccess, 8, now, time.Second)...)
		_, evd, hit := Evaluate(list, now)
		if hit {
			t.Fatalf("50%% success rate must not trip (strictly below required)")
		}
		if evd.DNSTimeout.SuccessRate != 0.5 {
			t.Fatalf("success rate = %v, want 0.5", evd.DNSTimeout.SuccessRate)
		}
	})

	t.Run("46.7% success trips", func(t *testing.T) {
		list := evs(SignalDNSTimeout, 8, now, time.Second)
		list = append(list, evs(SignalDNSSuccess, 7, now, time.Second)...)
		reason, _, hit := Evaluate(list, now)
		if !hit || reason != ReasonDNSTimeout {
			t.Fatalf("hit=%v reason=%q, want dns_timeout", hit, reason)
		}
	})

	t.Run("timeouts older than the window are ignored", func(t *testing.T) {
		list := evs(SignalDNSTimeout, 8, now.Add(-61*time.Second), time.Second)
		if _, _, hit := Evaluate(list, now); hit {
			t.Fatalf("events outside the 60s window must not trip")
		}
	})
}

// --- Portal window ---------------------------------------------------------

func TestPortalWindowOscillation(t *testing.T) {
	now := time.Unix(1700000000, 0)

	t.Run("3 observations with 2 transitions trips", func(t *testing.T) {
		list := []Event{
			ev(SignalPortalDetected, now.Add(-20*time.Second)),
			ev(SignalPortalOK, now.Add(-10*time.Second)),
			ev(SignalPortalDetected, now.Add(-5*time.Second)),
		}
		reason, evd, hit := Evaluate(list, now)
		if !hit || reason != ReasonCaptivePortal {
			t.Fatalf("hit=%v reason=%q, want captive_portal", hit, reason)
		}
		if evd.Portal.Count != 3 || evd.Portal.Transitions != 2 {
			t.Fatalf("portal stat = %+v", evd.Portal)
		}
	})

	t.Run("sustained failure without transitions does not trip", func(t *testing.T) {
		list := evs(SignalPortalDetected, 5, now, 10*time.Second)
		if _, _, hit := Evaluate(list, now); hit {
			t.Fatalf("no oscillation must not trip")
		}
	})

	t.Run("2 oscillating observations do not trip (count < 3)", func(t *testing.T) {
		list := []Event{
			ev(SignalPortalDetected, now.Add(-10*time.Second)),
			ev(SignalPortalOK, now.Add(-5*time.Second)),
		}
		if _, _, hit := Evaluate(list, now); hit {
			t.Fatalf("2 observations must not trip (threshold is 3)")
		}
	})

	t.Run("portal events older than 5 minutes are ignored", func(t *testing.T) {
		list := []Event{
			ev(SignalPortalDetected, now.Add(-6*time.Minute)),
			ev(SignalPortalOK, now.Add(-5*time.Minute-30*time.Second)),
			ev(SignalPortalDetected, now.Add(-5*time.Minute-20*time.Second)),
		}
		if _, _, hit := Evaluate(list, now); hit {
			t.Fatalf("events outside the 5min window must not trip")
		}
	})
}

// --- Core window -----------------------------------------------------------

func TestCoreWindowThreshold(t *testing.T) {
	now := time.Unix(1700000000, 0)

	t.Run("4 mixed events trip", func(t *testing.T) {
		list := []Event{
			ev(SignalCoreRestart, now.Add(-90*time.Second)),
			ev(SignalCoreDisconnect, now.Add(-60*time.Second)),
			ev(SignalCoreRestart, now.Add(-30*time.Second)),
			ev(SignalCoreDisconnect, now.Add(-10*time.Second)),
		}
		reason, evd, hit := Evaluate(list, now)
		if !hit || reason != ReasonCoreUnstable {
			t.Fatalf("hit=%v reason=%q, want core_unstable", hit, reason)
		}
		if evd.Core.Count != 4 {
			t.Fatalf("core stat = %+v", evd.Core)
		}
	})

	t.Run("3 events do not trip", func(t *testing.T) {
		list := evs(SignalCoreDisconnect, 3, now, 10*time.Second)
		if _, _, hit := Evaluate(list, now); hit {
			t.Fatalf("3 events must not trip (threshold is 4)")
		}
	})

	t.Run("events older than 2 minutes are ignored", func(t *testing.T) {
		list := evs(SignalCoreDisconnect, 4, now.Add(-3*time.Minute), time.Second)
		if _, _, hit := Evaluate(list, now); hit {
			t.Fatalf("events outside the 2min window must not trip")
		}
	})
}

func TestEvaluatePriorityDNSFirst(t *testing.T) {
	now := time.Unix(1700000000, 0)
	list := evs(SignalDNSTimeout, 8, now, time.Second)
	list = append(list, ev(SignalCoreDisconnect, now.Add(-5*time.Second)),
		ev(SignalCoreDisconnect, now.Add(-4*time.Second)),
		ev(SignalCoreDisconnect, now.Add(-3*time.Second)),
		ev(SignalCoreDisconnect, now.Add(-2*time.Second)))
	reason, _, hit := Evaluate(list, now)
	if !hit || reason != ReasonDNSTimeout {
		t.Fatalf("dns storm must win priority: hit=%v reason=%q", hit, reason)
	}
}

// --- State persistence -----------------------------------------------------

func TestStateRoundTripAndCorruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "circuit-breaker.json")

	st, err := LoadState(path)
	if err != nil || st.Tripped {
		t.Fatalf("missing state: st=%+v err=%v", st, err)
	}
	st.Tripped = true
	st.Reason = ReasonDNSTimeout
	if err := SaveState(path, st); err != nil {
		t.Fatal(err)
	}
	got, err := LoadState(path)
	if err != nil || !got.Tripped || got.Reason != ReasonDNSTimeout || got.UpdatedAt == "" {
		t.Fatalf("round trip: got=%+v err=%v", got, err)
	}

	if err := os.WriteFile(path, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadState(path); err == nil {
		t.Fatalf("corrupt state must return an error, not fabricated state")
	}
}

func TestLockedWindow(t *testing.T) {
	now := time.Unix(1700000000, 0)
	st := &State{Tripped: true, TrippedAt: now.Format(time.RFC3339),
		CooldownUntil: now.Add(Cooldown).Format(time.RFC3339)}
	if !st.Locked(now) {
		t.Fatalf("tripped inside cooldown must be locked")
	}
	if st.Locked(now.Add(Cooldown + time.Minute)) {
		t.Fatalf("after cooldown the lock must be released (state stays tripped)")
	}
	st.Tripped = false
	if st.Locked(now) {
		t.Fatalf("closed breaker must never be locked")
	}
}

func TestAddTripHistoryCap(t *testing.T) {
	st := &State{}
	for i := 0; i < maxTripHistory+5; i++ {
		st.AddTrip(TripRecord{At: time.Unix(1700000000+int64(i), 0).Format(time.RFC3339), Reason: ReasonDNSTimeout})
	}
	if len(st.Trips) != maxTripHistory {
		t.Fatalf("trip history = %d, want cap %d", len(st.Trips), maxTripHistory)
	}
}

// --- Event feed -------------------------------------------------------------

func TestFeedRoundTripAndTornLines(t *testing.T) {
	dir := t.TempDir()
	feed := filepath.Join(dir, "breaker-events.jsonl")
	lock := filepath.Join(dir, "breaker-events.lock")
	now := time.Unix(1700000000, 0)

	got, err := LoadEvents(feed)
	if err != nil || len(got) != 0 {
		t.Fatalf("missing feed: got=%v err=%v", got, err)
	}
	if err := AppendEvents(feed, lock, ev(SignalDNSTimeout, now), ev(SignalDNSSuccess, now)); err != nil {
		t.Fatal(err)
	}
	// A torn line must be skipped, never break evaluation.
	f, err := os.OpenFile(feed, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("{torn\n")
	_ = f.Close()

	got, err = LoadEvents(feed)
	if err != nil || len(got) != 2 {
		t.Fatalf("feed after torn line: got=%d err=%v", len(got), err)
	}
	if err := ClearFeed(feed); err != nil {
		t.Fatal(err)
	}
	got, err = LoadEvents(feed)
	if err != nil || len(got) != 0 {
		t.Fatalf("cleared feed: got=%v err=%v", got, err)
	}
}

func TestTrimFeedKeepsRecentWindow(t *testing.T) {
	dir := t.TempDir()
	feed := filepath.Join(dir, "breaker-events.jsonl")
	now := time.Unix(1700000000, 0)

	var b strings.Builder
	// Old events beyond feedKeep plus a recent burst beyond feedMaxEvents.
	for i := 0; i < 3000; i++ {
		e := Event{TS: now.Add(-time.Hour).Unix(), Signal: SignalDNSTimeout, Source: "test"}
		line, _ := json.Marshal(e)
		b.Write(line)
		b.WriteByte('\n')
	}
	for i := 0; i < feedMaxEvents+50; i++ {
		e := Event{TS: now.Unix(), Signal: SignalDNSTimeout, Source: "test"}
		line, _ := json.Marshal(e)
		b.Write(line)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(feed, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := trimFeed(feed); err != nil {
		t.Fatal(err)
	}
	got, err := LoadEvents(feed)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != feedMaxEvents {
		t.Fatalf("trimmed feed = %d events, want %d", len(got), feedMaxEvents)
	}
	for _, e := range got {
		if e.TS != now.Unix() {
			t.Fatalf("trim kept an out-of-window event ts=%d", e.TS)
		}
	}
}

// --- Monitor ----------------------------------------------------------------

func testPaths(t *testing.T) paths.Paths {
	t.Helper()
	p := paths.Paths{DataDir: t.TempDir()}
	if err := os.MkdirAll(p.CacheDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMonitorTripsOnceThenCooldownLocksThenStaysTripped(t *testing.T) {
	p := testPaths(t)
	base := time.Unix(1700000000, 0)
	cur := base
	trips := 0
	// The fake trip executor mirrors the real one: it persists the tripped
	// state so the cooldown lock and the no-auto-recovery rules apply.
	tripFn := func(reason string, evd Evidence) error {
		trips++
		st, err := LoadState(p.BreakerState())
		if err != nil {
			return err
		}
		st.Tripped = true
		st.Reason = reason
		st.TrippedAt = cur.Format(time.RFC3339)
		st.CooldownUntil = cur.Add(Cooldown).Format(time.RFC3339)
		st.Evidence = evd
		return SaveState(p.BreakerState(), st)
	}
	mon := NewMonitor(MonitorOptions{
		Paths: p,
		Now:   func() time.Time { return cur },
		Trip:  tripFn,
	})

	// A simulated DNS storm (as `breaker inject` would write it).
	if err := AppendEvents(p.BreakerEvents(), p.BreakerEventsLock(), evs(SignalDNSTimeout, 24, cur, time.Second)...); err != nil {
		t.Fatal(err)
	}
	mon.Tick()
	if trips != 1 {
		t.Fatalf("trips = %d, want 1", trips)
	}
	st, err := LoadState(p.BreakerState())
	if err != nil || !st.Tripped || st.Reason != ReasonDNSTimeout {
		t.Fatalf("state after trip: %+v err=%v", st, err)
	}
	wantCooldown := cur.Add(Cooldown)
	if got, _ := time.Parse(time.RFC3339, st.CooldownUntil); !got.Equal(wantCooldown) {
		t.Fatalf("cooldown_until = %v, want %v", st.CooldownUntil, wantCooldown)
	}

	// Inside the cooldown the monitor is fully locked: another storm must not
	// produce a second trip (task: 冷却内不重复触发).
	cur = cur.Add(5 * time.Minute)
	if err := AppendEvents(p.BreakerEvents(), p.BreakerEventsLock(), evs(SignalDNSTimeout, 12, cur, time.Second)...); err != nil {
		t.Fatal(err)
	}
	mon.Tick()
	if trips != 1 {
		t.Fatalf("trips after in-cooldown storm = %d, want 1", trips)
	}

	// After the cooldown there is still no automatic recovery (不自动切回).
	cur = cur.Add(6 * time.Minute) // now = trip + 11min
	mon.Tick()
	if trips != 1 {
		t.Fatalf("trips after cooldown = %d, want 1 (no auto re-trip)", trips)
	}
	st, _ = LoadState(p.BreakerState())
	if !st.Tripped {
		t.Fatalf("breaker must stay tripped until manual reset")
	}

	// Manual reset (state cleared + feed cleared) re-arms the breaker.
	if err := SaveState(p.BreakerState(), &State{Tripped: false}); err != nil {
		t.Fatal(err)
	}
	if err := ClearFeed(p.BreakerEvents()); err != nil {
		t.Fatal(err)
	}
	if err := AppendEvents(p.BreakerEvents(), p.BreakerEventsLock(), evs(SignalDNSTimeout, 8, cur, time.Second)...); err != nil {
		t.Fatal(err)
	}
	mon.Tick()
	if trips != 2 {
		t.Fatalf("trips after manual reset + new storm = %d, want 2", trips)
	}
}

func TestMonitorCoreRestartAndDisconnectEvents(t *testing.T) {
	p := testPaths(t)
	cur := time.Unix(1700000000, 0)
	trips := 0
	tripReason := ""
	var last struct {
		pid                        int
		running, reachable, marker bool
	}
	observe := func() (int, bool, bool, bool) { return last.pid, last.running, last.reachable, last.marker }
	mon := NewMonitor(MonitorOptions{
		Paths:       p,
		Now:         func() time.Time { return cur },
		ObserveCore: observe,
		Trip: func(reason string, evd Evidence) error {
			trips++
			tripReason = reason
			return nil
		},
	})
	advance := func(pid int, running, reachable, marker bool) {
		last.pid, last.running, last.reachable, last.marker = pid, running, reachable, marker
		cur = cur.Add(10 * time.Second)
		mon.Tick()
	}

	advance(100, true, true, false)  // baseline
	advance(100, true, false, false) // disconnect #1
	advance(0, false, false, false)  // crash observed (no marker)
	advance(200, true, true, false)  // restart #2
	advance(200, true, false, false) // disconnect #3
	advance(200, true, false, false) // disconnect #4 -> core window full -> trip

	if trips != 1 || tripReason != ReasonCoreUnstable {
		t.Fatalf("trips = %d reason = %q, want 1 core_unstable", trips, tripReason)
	}
}

func TestMonitorUserStopIsNotARestart(t *testing.T) {
	p := testPaths(t)
	cur := time.Unix(1700000000, 0)
	var last struct {
		pid                        int
		running, reachable, marker bool
	}
	observe := func() (int, bool, bool, bool) { return last.pid, last.running, last.reachable, last.marker }
	mon := NewMonitor(MonitorOptions{
		Paths:       p,
		Now:         func() time.Time { return cur },
		ObserveCore: observe,
		Trip:        func(string, Evidence) error { t.Fatalf("must not trip"); return nil },
	})
	advance := func(pid int, running, reachable, marker bool) {
		last.pid, last.running, last.reachable, last.marker = pid, running, reachable, marker
		cur = cur.Add(10 * time.Second)
		mon.Tick()
	}
	advance(100, true, true, false)
	advance(0, false, false, true)  // user stop (marker present)
	advance(200, true, true, false) // clean start: not a restart event
	events, err := LoadEvents(p.BreakerEvents())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if e.Signal == SignalCoreRestart {
			t.Fatalf("user stop+start must not record a restart event: %+v", e)
		}
	}
}

func TestMonitorGatesDNSObservationOnCoreAPI(t *testing.T) {
	p := testPaths(t)
	cur := time.Unix(1700000000, 0)
	dnsCalls := 0
	running, reachable := false, false
	mon := NewMonitor(MonitorOptions{
		Paths: p,
		Now:   func() time.Time { return cur },
		ObserveCore: func() (int, bool, bool, bool) {
			pid := 0
			if running {
				pid = 100
			}
			return pid, running, reachable, false
		},
		ObserveDNS: func() (string, string) { dnsCalls++; return SignalDNSSuccess, "" },
		Trip:       func(string, Evidence) error { return nil },
	})
	// Core stopped: DNS must not be probed.
	mon.Tick()
	if dnsCalls != 0 {
		t.Fatalf("dns probed while core stopped: %d calls", dnsCalls)
	}
	// Core running but API unreachable: DNS must not be probed (disconnect
	// events cover the outage, not fake DNS timeouts).
	running, reachable = true, false
	mon.Tick()
	if dnsCalls != 0 {
		t.Fatalf("dns probed while API unreachable: %d calls", dnsCalls)
	}
	// Healthy: DNS probed once per tick.
	reachable = true
	mon.Tick()
	if dnsCalls != 1 {
		t.Fatalf("dns probed when healthy: %d calls, want 1", dnsCalls)
	}
}

func TestMonitorCooldownLockSkipsObservation(t *testing.T) {
	p := testPaths(t)
	base := time.Unix(1700000000, 0)
	cur := base
	// Pre-trip state so the cooldown lock applies immediately.
	if err := SaveState(p.BreakerState(), &State{Tripped: true, Reason: ReasonDNSTimeout,
		TrippedAt:     base.Format(time.RFC3339),
		CooldownUntil: base.Add(Cooldown).Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	portalCalls := 0
	mon := NewMonitor(MonitorOptions{
		Paths:         p,
		Now:           func() time.Time { return cur },
		ObservePortal: func() (string, string) { portalCalls++; return SignalPortalOK, "" },
		Trip:          func(string, Evidence) error { t.Fatalf("must not trip while tripped"); return nil },
	})
	mon.Tick()
	if portalCalls != 0 {
		t.Fatalf("observations must be skipped inside the cooldown lock: %d calls", portalCalls)
	}
	feedExists := func() bool { _, err := os.Stat(p.BreakerEvents()); return err == nil }
	if feedExists() {
		t.Fatalf("locked tick must not append events")
	}
}
