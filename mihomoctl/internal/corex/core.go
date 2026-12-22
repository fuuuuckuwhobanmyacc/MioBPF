// Package corex reports the identity and read-only status of the pinned mihomo
// arm64 eBPF core. The core is shipped only inside the module zip; runtime
// replacement, download and rollback are intentionally not exposed.
package corex

import (
	"strings"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
)

const (
	PinnedVersion = "v1.19.35-baka.1"
	PinnedCommit  = "4174f46363aa5b91d3d2162d7ab935891f76ea90"
	PinnedSHA256  = "a05434f30a0d20f0f7e4f709d5a9756b612d51dbca9b54eb5909b20af2882868"
)

type Status struct {
	Path          string `json:"path"`
	SHA256        string `json:"sha256,omitempty"`
	Version       string `json:"version,omitempty"`
	PinnedVersion string `json:"pinned_version"`
	PinnedCommit  string `json:"pinned_commit"`
	PinnedSHA256  string `json:"pinned_sha256"`
	MatchesPin    bool   `json:"matches_pin"`
	Running       bool   `json:"running"`
}

// StatusOf reports the module's pinned core identity and whether the installed
// binary matches it. It is intentionally read-only: there is no runtime core
// update/rollback path. PID and controller reachability are reported by the
// service status command, not probed again here.
func StatusOf(p paths.Paths) *Status {
	st := &Status{
		Path:          p.CoreBin,
		PinnedVersion: PinnedVersion,
		PinnedCommit:  PinnedCommit,
		PinnedSHA256:  PinnedSHA256,
	}
	if sha, err := fsx.SHA256File(p.CoreBin); err == nil {
		st.SHA256 = sha
		st.MatchesPin = strings.EqualFold(sha, PinnedSHA256)
		st.Version = configx.CoreVersion(p.CoreBin)
	}
	st.Running, _ = proc.IsRunning(p)
	return st
}
