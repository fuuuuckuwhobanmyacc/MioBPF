//go:build linux

package proc

import (
	"os"
	"strconv"
)

// pidIdentityOK reports whether the process with pid currently runs the core
// binary at coreBin, using /proc/<pid>/exe and /proc/<pid>/cmdline. If neither
// probe is readable (procfs unavailable or EPERM) the identity check is
// inconclusive and the legacy liveness-only behavior applies.
func pidIdentityOK(pid int, coreBin string) bool {
	pidDir := "/proc/" + strconv.Itoa(pid) + "/"
	exe, exeErr := os.Readlink(pidDir + "exe")
	cmdline, cmdErr := os.ReadFile(pidDir + "cmdline")
	if exeErr != nil && cmdErr != nil {
		return true
	}
	return corePathMatches(coreBin, exe, cmdline)
}
