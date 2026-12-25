package breakerx

import (
	"context"
	"fmt"
	"time"

	"mihomoctl/internal/paths"
)

// MonitorOptions configures the daemon-side breaker monitor. Every observer is
// optional (nil disables that signal) and every observation is best-effort: a
// failing probe degrades independently and never trips anything by itself.
// Trip is called exactly once per storm; the executor owns the cooldown lock,
// the fallback commit and the persisted snapshot.
type MonitorOptions struct {
	Paths paths.Paths
	Tick  time.Duration // observation + evaluation interval (default 5s)
	Now   func() time.Time

	// ObserveCore reports the core process state: pid (0 when unknown),
	// running, controller-API reachable, and whether a user stop marker is
	// present. The monitor derives restart events from PID changes that happen
	// without a user stop, and disconnect events from API-unreachable-while-
	// running.
	ObserveCore func() (pid int, running bool, apiReachable bool, stopMarker bool)

	// ObserveDNS returns a dns signal (SignalDNSTimeout / SignalDNSSuccess)
	// and a detail string; an empty signal means "unavailable this tick". It is
	// only invoked while the core is running and its API is reachable, so an
	// API outage produces disconnect events, never fake DNS timeouts.
	ObserveDNS func() (signal string, detail string)

	// ObservePortal returns a portal signal (SignalPortalDetected /
	// SignalPortalOK) and a detail string; an empty signal means "unavailable
	// this tick".
	ObservePortal func() (signal string, detail string)

	// Trip executes the trip action (fallback commit + snapshot + cooldown).
	// It must be idempotent: the executor re-checks the persisted state under
	// the CLI lock before committing.
	Trip func(reason string, evidence Evidence) error

	Logf func(format string, args ...any)
}

// Monitor is the sliding-window signal monitor. It keeps a little in-memory
// state (last seen core PID, whether a stop was seen in between) so a daemon
// restart under-counts events — never over-counts them.
type Monitor struct {
	opt         MonitorOptions
	lastPID     int
	userStopped bool
	crashed     bool
}

func NewMonitor(opt MonitorOptions) *Monitor {
	if opt.Tick <= 0 {
		opt.Tick = 5 * time.Second
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.Logf == nil {
		opt.Logf = func(string, ...any) {}
	}
	return &Monitor{opt: opt}
}

// Run ticks until ctx is canceled. It never returns an error: every step
// degrades and logs.
func (m *Monitor) Run(ctx context.Context) {
	t := time.NewTicker(m.opt.Tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.Tick()
		}
	}
}

// Tick performs one observation + evaluation pass. Run drives it on a ticker;
// tests (and one-shot diagnostics) call it directly.
func (m *Monitor) Tick() {
	p := m.opt.Paths
	st, err := LoadState(p.BreakerState())
	if err != nil {
		// Corrupt state degrades to a closed breaker (honest warning); the next
		// successful trip/save rewrites the file.
		m.opt.Logf("breaker: state file unreadable (%v); treating breaker as closed", err)
		st = &State{}
	}
	now := m.opt.Now()
	if st.Tripped && st.Locked(now) {
		// Cooldown lock (task #021): no observation, no evaluation, no action
		// for the whole 10-minute window after a trip.
		return
	}

	// Core observations: restarts (PID change without a user stop) and
	// disconnects (API unreachable while the process is running).
	coreRunning, coreReachable := false, false
	if m.opt.ObserveCore != nil {
		pid, running, reachable, stopMarker := m.opt.ObserveCore()
		coreRunning, coreReachable = running, reachable
		var evs []Event
		switch {
		case !running:
			if stopMarker {
				// User-initiated stop: the next start is a clean start, not a
				// restart-storm event.
				m.userStopped = true
			} else if m.lastPID > 0 {
				// The core vanished without a user stop marker: crash.
				m.crashed = true
			}
			// lastPID is kept so the restart after a crash is detected as a PID
			// change even though an intermediate tick saw the core down.
		case pid > 0:
			if m.lastPID > 0 && pid != m.lastPID && m.crashed && !m.userStopped {
				evs = append(evs, Event{TS: now.Unix(), Signal: SignalCoreRestart, Source: "monitor",
					Detail: fmt.Sprintf("core pid %d -> %d without user stop", m.lastPID, pid)})
			}
			m.lastPID = pid
			m.crashed = false
			m.userStopped = false
		}
		if running && !reachable {
			evs = append(evs, Event{TS: now.Unix(), Signal: SignalCoreDisconnect, Source: "monitor",
				Detail: "controller API unreachable while core running"})
		}
		m.append(evs)
	}

	// DNS observations only while the core API is reachable (see ObserveDNS).
	if m.opt.ObserveDNS != nil && coreRunning && coreReachable {
		if signal, detail := m.opt.ObserveDNS(); signal == SignalDNSTimeout || signal == SignalDNSSuccess {
			m.append([]Event{{TS: now.Unix(), Signal: signal, Source: "monitor", Detail: detail}})
		}
	}

	// Portal observations are independent of the core (the probe is a direct
	// probe from the daemon, like the system's own portal probe).
	if m.opt.ObservePortal != nil {
		if signal, detail := m.opt.ObservePortal(); signal == SignalPortalDetected || signal == SignalPortalOK {
			m.append([]Event{{TS: now.Unix(), Signal: signal, Source: "monitor", Detail: detail}})
		}
	}

	// Evaluate the feed (including events injected by the CLI) and trip once.
	events, err := LoadEvents(p.BreakerEvents())
	if err != nil {
		m.opt.Logf("breaker: event feed unreadable (%v); skipping evaluation", err)
		return
	}
	reason, evidence, hit := Evaluate(events, now)
	if !hit || st.Tripped {
		return // already tripped: no automatic recovery, no second commit
	}
	if m.opt.Trip == nil {
		return
	}
	if err := m.opt.Trip(reason, evidence); err != nil {
		m.opt.Logf("breaker: trip failed for %s: %v", reason, err)
	}
}

func (m *Monitor) append(evs []Event) {
	if len(evs) == 0 {
		return
	}
	p := m.opt.Paths
	if err := AppendEvents(p.BreakerEvents(), p.BreakerEventsLock(), evs...); err != nil {
		m.opt.Logf("breaker: event append failed: %v", err)
	}
}
