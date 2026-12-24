package proc

import (
	"bytes"
	"path/filepath"
	"strings"
)

// corePathMatches reports whether a probed process identity points at the
// expected core binary. It guards against PID reuse: after the core exits its
// PID can be reassigned to an unrelated process, and signaling that PID would
// kill the wrong process.
//
// exePath is the readlink of /proc/<pid>/exe (Linux appends " (deleted)" when
// the binary was replaced or removed); cmdline is the raw /proc/<pid>/cmdline
// bytes (NUL-separated argv). Either probe matching the core path confirms the
// identity. An empty coreBin means there is nothing to compare against: that
// is reported as "no mismatch" (legacy behavior) so a missing core path can
// never turn every live PID into a stale one.
func corePathMatches(coreBin, exePath string, cmdline []byte) bool {
	coreBin = strings.TrimSpace(coreBin)
	if coreBin == "" {
		return true
	}
	coreBin = filepath.Clean(coreBin)
	if exePath != "" && pathPointsAt(coreBin, exePath) {
		return true
	}
	if len(cmdline) > 0 {
		argv0 := string(bytes.SplitN(cmdline, []byte{0}, 2)[0])
		if pathPointsAt(coreBin, argv0) {
			return true
		}
	}
	return false
}

// pathPointsAt reports whether a probed path (/proc exe link or argv[0])
// points at coreBin. A replaced binary keeps its resolved path but carries a
// " (deleted)" suffix; symlinked layouts compare resolved targets.
func pathPointsAt(coreBin, probe string) bool {
	probe = strings.TrimSuffix(filepath.Clean(strings.TrimSpace(probe)), " (deleted)")
	if probe == "" {
		return false
	}
	if probe == coreBin {
		return true
	}
	resolvedProbe, errProbe := filepath.EvalSymlinks(probe)
	resolvedCore, errCore := filepath.EvalSymlinks(coreBin)
	return errProbe == nil && errCore == nil && resolvedProbe == resolvedCore
}
