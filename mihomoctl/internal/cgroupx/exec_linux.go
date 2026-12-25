//go:build linux

package cgroupx

import (
	"fmt"
	"os"
	"syscall"
)

// ExecAfterPlace moves the current process into dir's cgroup and then replaces
// its process image with bin (argv/env supplied by the caller). exec preserves
// the PID, so the process that was placed into dir becomes the target binary
// — there is no fork/exec window in which the binary could observe a different
// cgroup. Placement failure is reported but the exec still proceeds: the core
// then runs without isolation (userspace self-bypass still prevents loops) and
// the caller's diagnostic check (cgroup.procs membership) will show it.
func ExecAfterPlace(dir, bin string, args, env []string) error {
	var placeErr error
	if dir != "" {
		if err := PlacePID(dir, os.Getpid()); err != nil {
			placeErr = err
			// Log to stderr so the failure lands in mihomo.log via the log pipe.
			fmt.Fprintln(os.Stderr, "cgroupx: place pid into "+dir+" failed: "+err.Error())
		}
	}
	execErr := syscall.Exec(bin, args, env)
	if placeErr != nil {
		return placeErr
	}
	return execErr
}
