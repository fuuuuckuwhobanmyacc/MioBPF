// Package breakerx implements the protection circuit breaker (task #021,
// v3 stage 3). Three sliding-window signals are evaluated from a small
// append-only event feed:
//
//   - DNS timeout storm: >= 8 dns_timeout observations within 60s and a
//     success rate strictly below 50% (dns_ok observations in the window);
//   - captive portal oscillation: >= 3 portal observations within 5 minutes
//     and >= 2 state transitions (portal_detected <-> portal_ok);
//   - core instability: >= 4 core_restart/core_disconnect events within 2
//     minutes.
//
// When any signal crosses its threshold the breaker trips exactly once: the
// caller applies the pre-stage-2 full-exclusion fallback (uid 0 plus the
// 0:9999 platform range), persists the reason and the window evidence, and
// locks a 10-minute cooldown during which no observation, evaluation or trip
// happens. There is no automatic recovery: the fallback stays in effect until
// an explicit manual reset clears the breaker state and the event feed.
package breakerx

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/store"
)

const (
	// Signal names recorded in the event feed.
	SignalDNSTimeout     = "dns_timeout"
	SignalDNSSuccess     = "dns_ok"
	SignalPortalDetected = "portal_detected"
	SignalPortalOK       = "portal_ok"
	SignalCoreRestart    = "core_restart"
	SignalCoreDisconnect = "core_disconnect"

	// Trip reasons. When several signals cross their threshold in the same
	// evaluation the first one in this priority order wins.
	ReasonDNSTimeout    = "dns_timeout"
	ReasonCaptivePortal = "captive_portal"
	ReasonCoreUnstable  = "core_unstable"

	// Windows and thresholds (task #021 scope, fixed).
	DNSTimeoutWindow     = 60 * time.Second
	DNSTimeoutMinEvents  = 8
	DNSSuccessRateMax    = 0.5 // trip only when the success rate is strictly below 50%
	PortalWindow         = 5 * time.Minute
	PortalMinEvents      = 3
	PortalMinTransitions = 2 // a flip back and forth: one flip alone is not oscillation
	CoreWindow           = 2 * time.Minute
	CoreMinEvents        = 4
	Cooldown             = 10 * time.Minute

	// The feed is bounded: once it grows beyond feedTrimBytes it is trimmed to
	// the most recent feedKeep window / feedMaxEvents events. Window evaluation
	// always filters by timestamp, so the feed only needs to stay small.
	feedTrimBytes = 256 << 10
	feedKeep      = 15 * time.Minute
	feedMaxEvents = 2000

	maxTripHistory = 10
)

// Event is one signal observation. TS is unix seconds; the sliding windows
// filter on it, so out-of-order or stale lines never trip anything.
type Event struct {
	TS     int64  `json:"ts"`
	Signal string `json:"signal"`
	Source string `json:"source"` // monitor | sim | log
	Detail string `json:"detail,omitempty"`
}

// ValidSignal reports whether name is a known signal (accepting the hyphenated
// CLI spelling as well).
func ValidSignal(name string) bool {
	switch strings.ReplaceAll(name, "-", "_") {
	case SignalDNSTimeout, SignalDNSSuccess, SignalPortalDetected, SignalPortalOK, SignalCoreRestart, SignalCoreDisconnect:
		return true
	}
	return false
}

// NormalizeSignal maps a CLI spelling to the canonical signal name.
func NormalizeSignal(name string) string {
	return strings.ReplaceAll(strings.TrimSpace(name), "-", "_")
}

// WindowStat is one signal's sliding-window result at evaluation time.
type WindowStat struct {
	Signal      string  `json:"signal"`
	Count       int     `json:"count"`                  // threshold-relevant observations in the window
	Success     int     `json:"success,omitempty"`      // dns_ok count (DNS windows)
	SuccessRate float64 `json:"success_rate,omitempty"` // 0..1, DNS windows only
	Transitions int     `json:"transitions,omitempty"`  // state flips, portal windows only
	Window      string  `json:"window"`
}

// Evidence carries all three window statistics at trip time so the persisted
// snapshot explains exactly which window fired.
type Evidence struct {
	DNSTimeout *WindowStat `json:"dns_timeout,omitempty"`
	Portal     *WindowStat `json:"portal,omitempty"`
	Core       *WindowStat `json:"core,omitempty"`
}

// TripRecord is one persisted trip in the state history.
type TripRecord struct {
	At       string   `json:"at"`
	Reason   string   `json:"reason"`
	Evidence Evidence `json:"evidence"`
}

// State is the persisted breaker record (cache/circuit-breaker.json). Tripped
// stays true until an explicit manual reset; there is no automatic recovery.
type State struct {
	Tripped       bool         `json:"tripped"`
	Reason        string       `json:"reason,omitempty"`
	TrippedAt     string       `json:"tripped_at,omitempty"`
	CooldownUntil string       `json:"cooldown_until,omitempty"`
	Evidence      Evidence     `json:"evidence,omitempty"`
	ResetAt       string       `json:"reset_at,omitempty"`
	Trips         []TripRecord `json:"trips,omitempty"`
	UpdatedAt     string       `json:"updated_at"`
}

// LoadState reads the persisted breaker state. A missing file is an empty
// (closed) state with no error; a corrupt file is an error so callers can
// degrade honestly instead of fabricating state.
func LoadState(path string) (*State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &State{}, nil
		}
		return nil, errs.Wrap(errs.CodeCorrupt, err, "read circuit breaker state")
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, errs.Wrap(errs.CodeCorrupt, err, "cache/circuit-breaker.json is corrupt")
	}
	return &st, nil
}

// SaveState atomically writes the breaker state, stamping UpdatedAt.
func SaveState(path string, st *State) error {
	if st == nil {
		return nil
	}
	st.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return store.WriteJSON(path, st, 0o600)
}

// Locked reports whether the breaker is tripped inside its cooldown window:
// during the lock no observation, evaluation or trip happens (task #021:
// "锁定冷却 10 分钟"), and afterwards the state stays tripped until a manual
// reset ("不自动切回").
func (s *State) Locked(now time.Time) bool {
	if !s.Tripped || s.CooldownUntil == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, s.CooldownUntil)
	if err != nil {
		return false
	}
	return now.Before(t)
}

// AddTrip appends a trip record, keeping the most recent maxTripHistory.
func (s *State) AddTrip(rec TripRecord) {
	s.Trips = append(s.Trips, rec)
	if len(s.Trips) > maxTripHistory {
		s.Trips = s.Trips[len(s.Trips)-maxTripHistory:]
	}
}

// InWindow reports whether an event belongs to the window ending at now.
// Future timestamps (clock skew) are excluded.
func InWindow(e Event, now time.Time, w time.Duration) bool {
	ts := time.Unix(e.TS, 0)
	if ts.After(now) {
		return false
	}
	return now.Sub(ts) < w
}

// DNSStat summarizes the DNS window: timeout count, success count and success
// rate over dns_timeout/dns_ok observations inside the window.
func DNSStat(events []Event, now time.Time) WindowStat {
	st := WindowStat{Signal: SignalDNSTimeout, Window: "60s"}
	var ok int
	for _, e := range events {
		if !InWindow(e, now, DNSTimeoutWindow) {
			continue
		}
		switch e.Signal {
		case SignalDNSTimeout:
			st.Count++
		case SignalDNSSuccess:
			ok++
		}
	}
	st.Success = ok
	if total := st.Count + ok; total > 0 {
		st.SuccessRate = float64(ok) / float64(total)
	}
	return st
}

// PortalStat summarizes the portal window: observation count and the number of
// state transitions (adjacent observations differing between detected and ok)
// inside the window. Transitions >= PortalMinTransitions is "状态震荡".
func PortalStat(events []Event, now time.Time) WindowStat {
	st := WindowStat{Signal: "portal", Window: "300s"}
	type obs struct {
		ts    int64
		class string
	}
	var seq []obs
	for _, e := range events {
		if !InWindow(e, now, PortalWindow) {
			continue
		}
		switch e.Signal {
		case SignalPortalDetected:
			seq = append(seq, obs{e.TS, "detected"})
		case SignalPortalOK:
			seq = append(seq, obs{e.TS, "ok"})
		}
	}
	sort.SliceStable(seq, func(i, j int) bool { return seq[i].ts < seq[j].ts })
	st.Count = len(seq)
	for i := 1; i < len(seq); i++ {
		if seq[i].class != seq[i-1].class {
			st.Transitions++
		}
	}
	return st
}

// CoreStat summarizes the core window: restart + disconnect events inside it.
func CoreStat(events []Event, now time.Time) WindowStat {
	st := WindowStat{Signal: "core", Window: "120s"}
	for _, e := range events {
		if !InWindow(e, now, CoreWindow) {
			continue
		}
		if e.Signal == SignalCoreRestart || e.Signal == SignalCoreDisconnect {
			st.Count++
		}
	}
	return st
}

// Evaluate runs all three windows over the feed and returns the first signal
// that crosses its threshold (priority: dns_timeout, captive_portal,
// core_unstable) together with the full evidence. hit=false means nothing
// crosses; the evidence still carries the window statistics for diagnostics.
func Evaluate(events []Event, now time.Time) (string, Evidence, bool) {
	dns := DNSStat(events, now)
	portal := PortalStat(events, now)
	core := CoreStat(events, now)
	ev := Evidence{DNSTimeout: &dns, Portal: &portal, Core: &core}
	if dns.Count >= DNSTimeoutMinEvents && dns.SuccessRate < DNSSuccessRateMax {
		return ReasonDNSTimeout, ev, true
	}
	if portal.Count >= PortalMinEvents && portal.Transitions >= PortalMinTransitions {
		return ReasonCaptivePortal, ev, true
	}
	if core.Count >= CoreMinEvents {
		return ReasonCoreUnstable, ev, true
	}
	return "", ev, false
}

// LoadEvents reads the JSONL feed in file order. A missing feed is empty with
// no error; malformed lines are skipped (a torn tail line must never break
// evaluation).
func LoadEvents(path string) ([]Event, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, errs.Wrap(errs.CodeCorrupt, err, "read breaker event feed")
	}
	defer f.Close()
	var out []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e Event
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue // skip torn or foreign lines
		}
		out = append(out, e)
	}
	if err := sc.Err(); err != nil {
		return nil, errs.Wrap(errs.CodeCorrupt, err, "read breaker event feed")
	}
	return out, nil
}

// AppendEvents appends events to the JSONL feed under the shared lock (the
// daemon monitor and the CLI injector are separate processes) and trims the
// feed when it outgrows feedTrimBytes.
func AppendEvents(feedPath, lockPath string, events ...Event) error {
	if len(events) == 0 {
		return nil
	}
	lock, err := fsx.AcquireLock(lockPath)
	if err != nil {
		return err
	}
	defer lock.Release()
	f, err := os.OpenFile(feedPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return errs.Wrap(errs.CodeInternal, err, "open breaker event feed")
	}
	for _, e := range events {
		line, err := json.Marshal(e)
		if err != nil {
			_ = f.Close()
			return errs.Wrap(errs.CodeInternal, err, "encode breaker event")
		}
		if _, err := f.Write(append(line, '\n')); err != nil {
			_ = f.Close()
			return errs.Wrap(errs.CodeInternal, err, "append breaker event")
		}
	}
	if err := f.Close(); err != nil {
		return errs.Wrap(errs.CodeInternal, err, "close breaker event feed")
	}
	st, err := os.Stat(feedPath)
	if err == nil && st.Size() > feedTrimBytes {
		return trimFeed(feedPath)
	}
	return nil
}

// trimFeed rewrites the feed keeping only the most recent feedKeep window
// (bounded by feedMaxEvents lines). It runs under the caller's lock.
func trimFeed(feedPath string) error {
	events, err := LoadEvents(feedPath)
	if err != nil {
		return err
	}
	if len(events) == 0 {
		return nil
	}
	maxTS := int64(0)
	for _, e := range events {
		if e.TS > maxTS {
			maxTS = e.TS
		}
	}
	cutoff := time.Unix(maxTS, 0).Add(-feedKeep).Unix()
	var kept []Event
	for _, e := range events {
		if e.TS >= cutoff {
			kept = append(kept, e)
		}
	}
	if len(kept) > feedMaxEvents {
		kept = kept[len(kept)-feedMaxEvents:]
	}
	if len(kept) == 0 {
		kept = events[len(events)-1:]
	}
	var b strings.Builder
	for _, e := range kept {
		line, err := json.Marshal(e)
		if err != nil {
			return errs.Wrap(errs.CodeInternal, err, "encode breaker event")
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	return fsx.AtomicWriteFile(feedPath, []byte(b.String()), 0o600)
}

// ClearFeed removes the event feed (manual reset: stale storm events must not
// immediately re-trip the freshly restored critical set).
func ClearFeed(feedPath string) error {
	if err := os.Remove(feedPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove breaker event feed: %w", err)
	}
	return nil
}
