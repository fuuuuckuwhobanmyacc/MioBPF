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
type Snapshot struct {
	GeneratedAt     string                  `json:"generated_at"`
	RuntimeSHA256   string                  `json:"runtime_sha256"`
	Mode            string                  `json:"mode"`
	DynamicFallback bool                    `json:"dynamic_fallback"`
	DynamicQueries  []DynamicQueryTelemetry `json:"dynamic_queries,omitempty"`
	Effective       []EffectiveExclude      `json:"effective_excludes"`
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
		DynamicQueries:  res.DynamicQueries,
		Effective:       res.Effective,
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
