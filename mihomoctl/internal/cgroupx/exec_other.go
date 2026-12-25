//go:build !linux

package cgroupx

import "fmt"

// ExecAfterPlace is Linux-only in production (the isolation topology lives in
// cgroup v2). Non-Linux builds never take this path: proc.startOnce only uses
// the helper when the isolation cgroup exists, which it never does on hosts.
func ExecAfterPlace(dir, bin string, args, env []string) error {
	return fmt.Errorf("core cgroup launch requires Linux (dir=%s bin=%s)", dir, bin)
}
