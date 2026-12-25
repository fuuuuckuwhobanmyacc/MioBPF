package apppolicy

import (
	"encoding/json"
	"os"
	"time"

	"mihomoctl/internal/fsx"
)

// Snapshot is the persisted app-policy resolution summary. Commit writes it
// next to the runtime config so `status` can report effective_excludes without
// re-running package-manager queries on every poll (the App polls status every
// 2s). It carries the same attribution and dynamic-query telemetry that the
// diagnostic bundle reports, so support can tell what was actually applied.
//
// Generation is a monotonically increasing counter incremented on every
// successful commit (task #020): it lets support and the rollback verification
// tell exactly which resolution a snapshot describes — a rolled-back commit
// restores the previous generation together with the previous excludes.
type Snapshot struct {
	GeneratedAt     string `json:"generated_at"`
	Generation      int    `json:"generation"`
	RuntimeSHA256   string `json:"runtime_sha256"`
	Mode            string `json:"mode"`
	DynamicFallback bool   `json:"dynamic_fallback"`
	// ExcludePackages is the telephony/controller safety boundary as package
	// names (task #020 addendum); the core resolves them to UIDs at startup.
	// status/diagnose report them alongside the UID excludes.
	ExcludePackages []string                `json:"exclude_packages,omitempty"`
	DynamicQueries  []DynamicQueryTelemetry `json:"dynamic_queries,omitempty"`
	Effective       []EffectiveExclude      `json:"effective_excludes"`
	// BreakerReason is "circuit_breaker" when the snapshot was committed while
	// the protection circuit breaker fallback was active (task #021): uid 0 and
	// the 0:9999 range are excluded again on top of the critical set. status
	// and diagnose report it so support can tell why the full exclusion is back.
	BreakerReason string `json:"breaker_reason,omitempty"`
	// RescueReason is "ttl_rescue" when the snapshot was committed while the TTL
	// rescue overlay was active (task #022a). It coexists with BreakerReason
	// when both are active; status/diagnose report both so each overlay is
	// individually explainable.
	RescueReason string `json:"rescue_reason,omitempty"`
}

// SnapshotFrom builds the snapshot for a resolved (post-Apply) policy.
func SnapshotFrom(res *Resolution, runtimeSHA string) *Snapshot {
	if res == nil {
		return nil
	}
	return &Snapshot{
		GeneratedAt:     time.Now().UTC().Format(time.RFC3339),
		RuntimeSHA256:   runtimeSHA,
		Mode:            res.Mode,
		DynamicFallback: res.DynamicFallback,
		ExcludePackages: append([]string{}, res.ExcludePackage...),
		DynamicQueries:  res.DynamicQueries,
		Effective:       res.Effective,
		BreakerReason:   res.BreakerReason,
		RescueReason:    res.RescueReason,
	}
}

// SaveSnapshot atomically writes the snapshot to path.
func SaveSnapshot(path string, s *Snapshot) error {
	if s == nil {
		return nil
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return fsx.AtomicWriteFile(path, data, 0o600)
}

// LoadSnapshot reads a persisted snapshot; a missing or corrupt file is an
// error so callers can degrade to a "snapshot missing" note.
func LoadSnapshot(path string) (*Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return &s, nil
}
