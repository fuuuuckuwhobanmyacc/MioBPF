// Package rescuex implements the TTL temporary direct-connect rescue (task
// #022a, v3 stage 3-2a). When the core is alive but the proxy path is
// unusable, the user (or a future App action) opens a rescue window: every
// build re-applies the pre-stage-2 full-exclusion overlay (uid 0 plus the
// 0:9999 platform range, same mechanism as the circuit breaker fallback) on
// top of the critical set. The window carries a TTL (default 10 minutes,
// bounds 1m..60m); once it passes, the next Build/merge no longer applies the
// overlay and the daemon watch actively triggers one rebuild + hot reload so
// the critical exclude set comes back without any user action.
//
// The state lives in cache/rescue-state.json next to the breaker state. A
// missing file is an empty (closed) state; a corrupt file is an error so
// callers degrade honestly (rescue not applied + warning) instead of
// fabricating state.
package rescuex

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/store"
)

const (
	// DefaultTTL is the rescue window used when no --ttl is supplied.
	DefaultTTL = 10 * time.Minute
	// MinTTL and MaxTTL bound the accepted window (task #022a: 下限 1 分钟，
	// 上限 60 分钟).
	MinTTL = 1 * time.Minute
	MaxTTL = 60 * time.Minute

	// Source values recorded in the state file. SourceApp is reserved for a
	// future App-triggered rescue; this task only wires SourceCLI.
	SourceCLI = "cli"
	SourceApp = "app"

	// OffReason values: the window ended manually (`rescue off`) or by TTL
	// expiry (daemon watch / next build bookkeeping).
	OffManual  = "manual"
	OffExpired = "expired"
)

// State is the persisted rescue record. Enabled stays true until the TTL
// passes (then the daemon watch clears it) or an explicit `rescue off`.
type State struct {
	Enabled   bool   `json:"enabled"`
	EnabledAt string `json:"enabled_at,omitempty"`
	TTL       string `json:"ttl,omitempty"`        // canonical duration, e.g. "10m0s"
	ExpiresAt string `json:"expires_at,omitempty"` // RFC3339 UTC
	Source    string `json:"source,omitempty"`     // cli | app (reserved)
	OffAt     string `json:"off_at,omitempty"`
	OffReason string `json:"off_reason,omitempty"` // manual | expired
	UpdatedAt string `json:"updated_at"`
}

// ParseTTL validates a user-supplied TTL string. Empty means DefaultTTL;
// anything else must be a Go duration within [MinTTL, MaxTTL]. Out-of-range,
// non-positive, unit-less or malformed values are errors (the CLI maps them
// to usage errors).
func ParseTTL(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return DefaultTTL, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("invalid ttl %q: expected a duration like 10m", s)
	}
	if d <= 0 {
		return 0, fmt.Errorf("invalid ttl %q: must be positive", s)
	}
	if d < MinTTL {
		return 0, fmt.Errorf("invalid ttl %q: minimum is %s", s, MinTTL)
	}
	if d > MaxTTL {
		return 0, fmt.Errorf("invalid ttl %q: maximum is %s", s, MaxTTL)
	}
	return d, nil
}

// LoadState reads the persisted rescue state. A missing file is an empty
// (closed) state with no error; a corrupt file is an error so callers can
// degrade honestly instead of fabricating state.
func LoadState(path string) (*State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &State{}, nil
		}
		return nil, errs.Wrap(errs.CodeCorrupt, err, "read rescue state")
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, errs.Wrap(errs.CodeCorrupt, err, "cache/rescue-state.json is corrupt")
	}
	return &st, nil
}

// SaveState atomically writes the rescue state, stamping UpdatedAt.
func SaveState(path string, st *State) error {
	if st == nil {
		return nil
	}
	st.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return store.WriteJSON(path, st, 0o600)
}

// Active reports whether the rescue overlay must be applied right now: the
// window is enabled and has not expired yet. An unparseable ExpiresAt never
// activates the overlay (honest degradation).
func (s *State) Active(now time.Time) bool {
	if s == nil || !s.Enabled || s.ExpiresAt == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, s.ExpiresAt)
	if err != nil {
		return false
	}
	return now.Before(t)
}

// Remaining is the time left in the window, clamped to 0 when disabled,
// expired or the expiry is unparseable.
func (s *State) Remaining(now time.Time) time.Duration {
	if s == nil || !s.Enabled || s.ExpiresAt == "" {
		return 0
	}
	t, err := time.Parse(time.RFC3339, s.ExpiresAt)
	if err != nil {
		return 0
	}
	d := t.Sub(now)
	if d < 0 {
		return 0
	}
	return d
}

// RemainingSec is Remaining in whole seconds (status/diagnose visibility).
func (s *State) RemainingSec(now time.Time) int {
	return int(s.Remaining(now).Seconds())
}

// Summary builds the status/diagnose rescue section (enabled/expires_at/
// remaining_sec/source plus the off bookkeeping). It lives in the package so
// both the CLI layer and diagnostx can share it without an import cycle.
func (s *State) Summary(now time.Time) map[string]any {
	if s == nil {
		s = &State{}
	}
	return map[string]any{
		"enabled":       s.Enabled,
		"enabled_at":    s.EnabledAt,
		"ttl":           s.TTL,
		"expires_at":    s.ExpiresAt,
		"remaining_sec": s.RemainingSec(now),
		"source":        s.Source,
		"off_at":        s.OffAt,
		"off_reason":    s.OffReason,
		"expired":       s.Enabled && !s.Active(now),
	}
}
