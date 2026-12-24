package proc

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCorePathMatches(t *testing.T) {
	const core = "/data/adb/modules/mihomo-ebpf/bin/mihomo"
	tests := []struct {
		name    string
		coreBin string
		exe     string
		cmdline []byte
		want    bool
	}{
		{"exe matches", core, core, nil, true},
		{"exe matches with deleted suffix", core, core + " (deleted)", nil, true},
		{"exe is a different binary", core, "/system/bin/sh", nil, false},
		{"cmdline argv0 matches", core, "", []byte(core + "\x00-d\x00/data\x00-f\x00/config.yaml\x00"), true},
		{"cmdline argv0 differs", core, "", []byte("/system/bin/sh\x00--rules-watch\x00"), false},
		{"exe match wins over mismatching cmdline", core, core, []byte("/system/bin/sh\x00"), true},
		{"cmdline match rescues mismatching exe", core, "/system/bin/sh", []byte(core + "\x00-d\x00"), true},
		{"empty coreBin is unverifiable and legacy-safe", "", "/system/bin/sh", []byte("/system/bin/sh\x00"), true},
		{"no probes at all", core, "", nil, false},
		{"reused pid: neither probe matches", core, "/data/adb/modules/other/bin/x", []byte("/system/bin/sh\x00--rules-watch\x00"), false},
		{"deleted exe of an unrelated binary", core, "/system/bin/app_process64 (deleted)", []byte("/system/bin/sh\x00"), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := corePathMatches(tc.coreBin, tc.exe, tc.cmdline); got != tc.want {
				t.Fatalf("corePathMatches(%q, %q, %q) = %v, want %v", tc.coreBin, tc.exe, tc.cmdline, got, tc.want)
			}
		})
	}
}

func TestCorePathMatchesSymlinkedCore(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "mihomo.real")
	link := filepath.Join(dir, "mihomo")
	if err := os.WriteFile(real, []byte("core"), 0o600); err != nil {
		t.Fatalf("write real binary: %v", err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unavailable on this platform: %v", err)
	}
	if !corePathMatches(link, real, nil) {
		t.Fatal("symlinked core must match via resolved target")
	}
	if corePathMatches(link, filepath.Join(dir, "other"), nil) {
		t.Fatal("unrelated path must not match")
	}
}

// stubPIDIdentity swaps the platform identity probe so PID-reuse reconciliation
// can be exercised on any host (the real probe only exists on Linux).
func stubPIDIdentity(t *testing.T, ok bool) {
	t.Helper()
	orig := pidIdentity
	pidIdentity = func(int, string) bool { return ok }
	t.Cleanup(func() { pidIdentity = orig })
}

func TestIsRunningTreatsReusedPIDAsStale(t *testing.T) {
	p := restartTestPaths(t)
	stubPIDIdentity(t, false)
	// The PID belongs to a live process (this test binary); with the identity
	// probe reporting a mismatch, IsRunning must treat it as stale.
	if err := WritePID(p, os.Getpid()); err != nil {
		t.Fatalf("write pid: %v", err)
	}
	running, pid := IsRunning(p)
	if running || pid != 0 {
		t.Fatalf("IsRunning() = (%v, %d), want (false, 0) for a reused PID", running, pid)
	}
	if _, err := os.Stat(p.PidFile()); !os.IsNotExist(err) {
		t.Fatalf("pid file must be cleared for a reused PID: %v", err)
	}
}

func TestIsRunningKeepsVerifiedPID(t *testing.T) {
	p := restartTestPaths(t)
	stubPIDIdentity(t, true)
	if err := WritePID(p, os.Getpid()); err != nil {
		t.Fatalf("write pid: %v", err)
	}
	running, pid := IsRunning(p)
	if !running || pid != os.Getpid() {
		t.Fatalf("IsRunning() = (%v, %d), want (true, %d)", running, pid, os.Getpid())
	}
}

func TestStopLockedNeverSignalsReusedPID(t *testing.T) {
	p := restartTestPaths(t)
	stubPIDIdentity(t, false)
	// The PID belongs to this very test process: if stopLocked sent TERM/KILL
	// to it, the test binary would die instead of returning a result.
	if err := WritePID(p, os.Getpid()); err != nil {
		t.Fatalf("write pid: %v", err)
	}
	res, err := stopLocked(p)
	if err != nil {
		t.Fatalf("stopLocked: %v", err)
	}
	if res.Stopped || !res.AlreadyStopped {
		t.Fatalf("stopLocked() = %+v, want already-stopped", res)
	}
	if _, serr := os.Stat(p.PidFile()); !os.IsNotExist(serr) {
		t.Fatalf("pid file must be cleared for a reused PID: %v", serr)
	}
	if _, serr := os.Stat(p.StoppedMarker()); serr != nil {
		t.Fatalf("stopped marker must be written: %v", serr)
	}
	// Surviving to this point proves no signal was sent to os.Getpid().
}
