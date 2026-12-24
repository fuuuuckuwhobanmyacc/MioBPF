//go:build !linux

package proc

// pidIdentityOK reports whether the process with pid currently runs the core
// binary at coreBin. Only Linux exposes a trustworthy per-PID binary identity
// (/proc/<pid>/exe, /proc/<pid>/cmdline); on other platforms there is nothing
// to compare, so the legacy liveness-only behavior applies.
func pidIdentityOK(pid int, coreBin string) bool { return true }
