// Package cgroupx orchestrates the module's cgroup v2 isolation topology
// (task #020, v3 stage 2).
//
// The mihomo core runs in an exclusive sub-cgroup so the core's self-bypass
// socket-cookie mechanism activates (cgroup_socket_cookie mode instead of the
// userspace fallback). That keeps the core's own upstream connections out of
// the interception hook and prevents a redirect loop. mihomoctl processes are
// placed in a separate bypass cgroup so the module's control-plane traffic is
// topologically separable from apps and system processes.
//
// Everything here is best-effort: when the cgroup v2 hierarchy is unavailable
// (host tests, cgroup v1-only kernels, permission denials) callers simply skip
// isolation and the system keeps working exactly as before. The core's loop
// safety never depends on this package alone: the core falls back to userspace
// socket registration when its cgroup is not exclusive.
package cgroupx

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// EnvRoot overrides the isolation root (host unit tests, diagnostics).
const EnvRoot = "MIHOMO_CGROUP_ROOT"

// DefaultRoot is the production isolation subtree under the cgroup v2 mount.
// core/ holds only the mihomo core (exclusive); bypass/ holds mihomoctl
// processes (daemon, CLI, rules-watch helpers).
const DefaultRoot = "/sys/fs/cgroup/miobpf"

func Root() string {
	if v := strings.TrimSpace(os.Getenv(EnvRoot)); v != "" {
		return v
	}
	return DefaultRoot
}

func CoreDir() string   { return filepath.Join(Root(), "core") }
func BypassDir() string { return filepath.Join(Root(), "bypass") }

// EnsureStructure creates the isolation cgroups. Best-effort: a failure only
// means isolation is unavailable; the caller continues without it.
func EnsureStructure() error {
	for _, dir := range []string{Root(), CoreDir(), BypassDir()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// dirReady reports whether dir exists as a cgroup with a usable members file.
func dirReady(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "cgroup.procs"))
	return err == nil
}

// CoreReady reports whether the core isolation cgroup exists.
func CoreReady() bool { return dirReady(CoreDir()) }

// BypassReady reports whether the bypass isolation cgroup exists.
func BypassReady() bool { return dirReady(BypassDir()) }

// StructureReady reports whether both isolation cgroups exist.
func StructureReady() bool { return CoreReady() && BypassReady() }

// PlacePID moves pid into dir's cgroup. The write is synchronous; a rejected
// write (permission, SELinux) surfaces as an error so callers can decide
// whether it is fatal (it never is for the core: userspace self-bypass covers
// loop safety, and placement failures are logged for diagnosis).
func PlacePID(dir string, pid int) error {
	return os.WriteFile(filepath.Join(dir, "cgroup.procs"), []byte(strconv.Itoa(pid)+"\n"), 0o644)
}

// PlaceSelfBypass moves the current process into the bypass cgroup when the
// isolation structure exists. Best-effort: a missing structure or a rejected
// write is not an error (the process works fine without isolation).
func PlaceSelfBypass() {
	if !BypassReady() {
		return
	}
	_ = PlacePID(BypassDir(), os.Getpid())
}

// MemberPIDs returns every member pid of dir (empty when unreadable). Used for
// the core-membership diagnostic check (cgroup.procs must contain the core pid).
func MemberPIDs(dir string) []int {
	data, err := os.ReadFile(filepath.Join(dir, "cgroup.procs"))
	if err != nil {
		return nil
	}
	var out []int
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if pid, cerr := strconv.Atoi(line); cerr == nil {
			out = append(out, pid)
		}
	}
	return out
}
