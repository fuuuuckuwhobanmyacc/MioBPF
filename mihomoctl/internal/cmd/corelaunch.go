package cmd

import (
	"fmt"
	"os"

	"mihomoctl/internal/cgroupx"
)

// runCoreLaunch is an internal helper process (task #020, v3 stage 2). It
// moves the helper into the core isolation cgroup and then replaces its image
// with the mihomo core; exec preserves the PID, so the placed process becomes
// the core and the core observes its own exclusive cgroup at startup (which is
// what activates the self-bypass socket-cookie mode). Usage:
//
//	mihomoctl __core-launch <cgroup-dir> -- <bin> [args...]
//
// The helper is only spawned by proc.startOnce when the isolation cgroup
// exists; without it the core is exec'd directly exactly as before.
func runCoreLaunch(args []string) int {
	if len(args) < 3 || args[0] == "" || args[1] != "--" {
		fmt.Fprintln(os.Stderr, "usage: mihomoctl __core-launch <cgroup-dir> -- <bin> [args...]")
		return 2
	}
	dir, bin, cmdArgs := args[0], args[2], args[2:]
	if err := cgroupx.ExecAfterPlace(dir, bin, cmdArgs, os.Environ()); err != nil {
		fmt.Fprintln(os.Stderr, "core-launch:", err)
		return 1
	}
	return 0 // unreachable: ExecAfterPlace only returns on failure
}
