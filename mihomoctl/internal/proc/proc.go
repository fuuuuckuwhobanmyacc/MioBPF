// Package proc manages the mihomo core process lifecycle and health checks.
package proc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"mihomoctl/internal/apix"
	"mihomoctl/internal/cgroupx"
	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/store"
)

type EffectiveState struct {
	Running       bool   `json:"running"`
	PID           int    `json:"pid,omitempty"`
	StartedAt     string `json:"started_at,omitempty"`
	CoreVersion   string `json:"core_version,omitempty"`
	SharedState   string `json:"shared_state,omitempty"`
	StoppedByUser bool   `json:"stopped_by_user,omitempty"`
	UpdatedAt     string `json:"updated_at"`
	LastError     string `json:"last_error,omitempty"`
}

type StartOptions struct {
	Timeout       time.Duration
	AllowRollback bool
	SkipMerge     bool
}

type StartResult struct {
	Running        bool   `json:"running"`
	PID            int    `json:"pid"`
	Started        bool   `json:"started"`
	AlreadyRunning bool   `json:"already_running"`
	RolledBack     bool   `json:"rolled_back,omitempty"`
	CoreVersion    string `json:"core_version,omitempty"`
	LogFile        string `json:"log_file"`
}

type StopResult struct {
	Stopped        bool `json:"stopped"`
	AlreadyStopped bool `json:"already_stopped"`
	PID            int  `json:"pid,omitempty"`
}

// ErrStoppedByUser is returned by RestartIfNotStopped when the core was
// stopped by the user (stop marker present or process not running).
var ErrStoppedByUser = errors.New("core stopped by user")

func ReadPID(p paths.Paths) int {
	data, err := os.ReadFile(p.PidFile())
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return n
}

func WritePID(p paths.Paths, pid int) error {
	return fsx.AtomicWriteFile(p.PidFile(), []byte(strconv.Itoa(pid)+"\n"), 0o600)
}

func Client(p paths.Paths) *apix.Client {
	addr, secret := configx.ControllerFromDisk(p)
	return apix.New(addr, secret)
}

func ReadEffective(p paths.Paths) EffectiveState {
	var st EffectiveState
	_ = store.ReadJSON(p.EffectiveState(), &st)
	return st
}

func WriteEffective(p paths.Paths, st EffectiveState) {
	st.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_ = store.WriteJSON(p.EffectiveState(), &st, 0o600)
}

func logTail(p paths.Paths) string {
	return redact.String(fsx.TailFile(p.CoreLog(), 25, 4096))
}

// pidIdentity reports whether the process with pid currently runs the core
// binary at coreBin (procidentity_linux.go reads /proc/<pid>/exe and cmdline;
// procidentity_other.go has no probe and always reports true, keeping the
// legacy behavior off Linux). It is a var so host tests can simulate PID reuse
// on any platform.
var pidIdentity = pidIdentityOK

// IsRunning reconciles the PID file with the OS process table and clears stale PIDs.
// A PID that is alive but no longer runs the core binary (PID reuse after the
// core exited) is treated as stale: the PID file is cleared and the PID is
// never signaled.
func IsRunning(p paths.Paths) (bool, int) {
	pid := ReadPID(p)
	if pid <= 0 {
		return false, 0
	}
	if !Alive(pid) || !pidIdentity(pid, p.CoreBin) {
		_ = os.Remove(p.PidFile())
		return false, 0
	}
	return true, pid
}

func waitHealthy(ctx context.Context, p paths.Paths, pid int, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	client := Client(p)
	backoff := 25 * time.Millisecond
	for {
		if !Alive(pid) || !pidIdentity(pid, p.CoreBin) {
			return "", fmt.Errorf("core exited during startup")
		}
		cctx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
		ver, err := client.Version(cctx)
		cancel()
		if err == nil {
			v := fmt.Sprint(ver["version"])
			if v == "" || v == "<nil>" {
				v = "unknown"
			}
			return v, nil
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("health check timed out after %s", timeout)
		}
		time.Sleep(backoff)
		if backoff < 200*time.Millisecond {
			backoff *= 2
			if backoff > 200*time.Millisecond {
				backoff = 200 * time.Millisecond
			}
		}
	}
}

func startOnce(p paths.Paths, timeout time.Duration) (int, string, error) {
	if err := os.MkdirAll(p.LogsDir(), 0o755); err != nil {
		return 0, "", err
	}
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		return 0, "", errs.Wrap(errs.CodeInternal, err, "create core log pipe")
	}
	self, err := os.Executable()
	if err != nil {
		_ = readEnd.Close()
		_ = writeEnd.Close()
		return 0, "", errs.Wrap(errs.CodeInternal, err, "resolve mihomoctl executable for logpipe")
	}
	logger := exec.Command(self, "__logpipe", p.CoreLog())
	logger.Stdin = readEnd
	logger.SysProcAttr = DetachAttr()
	if err := logger.Start(); err != nil {
		_ = readEnd.Close()
		_ = writeEnd.Close()
		return 0, "", errs.Wrap(errs.CodeInternal, err, "start core logpipe")
	}
	// The daemon is long-lived: Release() without Wait() would leave the
	// logpipe as a zombie child after the core exits. Reap it in the background
	// instead; for a short-lived CLI this goroutine dies with the process and
	// init still takes care of the orphan.
	go func() { _ = logger.Wait() }()
	_ = readEnd.Close()
	defer writeEnd.Close()
	// Task #020 (v3 stage 2): when the core isolation cgroup exists, launch the
	// core through the __core-launch helper so the helper places its PID into
	// the exclusive cgroup before exec'ing the core (exec preserves the PID).
	// The core then observes its own exclusive cgroup at startup, which
	// activates the self-bypass socket-cookie mode (no interception loop on the
	// core's own upstream connections). Without the cgroup the core is exec'd
	// directly, exactly as before.
	bin := p.CoreBin
	args := []string{"-d", p.DataDir, "-f", p.RuntimeConfig()}
	if cgroupx.CoreReady() {
		if self, serr := os.Executable(); serr == nil {
			bin = self
			args = append([]string{"__core-launch", cgroupx.CoreDir(), "--", p.CoreBin}, args...)
		}
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = p.DataDir
	cmd.Stdout = writeEnd
	cmd.Stderr = writeEnd
	cmd.SysProcAttr = DetachAttr()
	cmd.Env = append(os.Environ(), "MIHOMO_EBPF_MODULE=1")
	if err := cmd.Start(); err != nil {
		return 0, "", errs.Wrap(errs.CodeInternal, err, "spawn mihomo core")
	}
	pid := cmd.Process.Pid
	_ = WritePID(p, pid)
	version, herr := waitHealthy(context.Background(), p, pid, timeout)
	if herr != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		_ = os.Remove(p.PidFile())
		return pid, "", errs.New("start_failed", "%v; recent log:\n%s", herr, logTail(p))
	}
	// Same as above for the core: keep it a reaped child so kill(pid, 0) stops
	// succeeding as soon as it dies (zombies still answer signal 0).
	go func() { _ = cmd.Wait() }()
	_ = writeEnd.Close()
	return pid, version, nil
}

func markStopped(p paths.Paths, reason string) {
	_ = fsx.AtomicWriteFile(p.StoppedMarker(), []byte(reason+"\n"), 0o600)
}

func Start(p paths.Paths, opts StartOptions) (*StartResult, error) {
	if opts.Timeout <= 0 {
		opts.Timeout = 15 * time.Second
	}
	if err := p.EnsureDataDirs(); err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "create data dirs")
	}
	lock, err := fsx.AcquireLock(p.ServiceLock())
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "acquire service lock")
	}
	defer lock.Release()
	return startLocked(p, opts)
}

// startLocked implements Start without acquiring ServiceLock; callers must
// hold it. opts.Timeout must be positive.
func startLocked(p paths.Paths, opts StartOptions) (*StartResult, error) {
	if running, pid := IsRunning(p); running {
		return &StartResult{Running: true, PID: pid, AlreadyRunning: true, Started: false, LogFile: p.CoreLog()}, nil
	}
	if !fsx.Exists(p.CoreBin) {
		return nil, errs.New(errs.CodeNotFound, "core binary not found at %s", p.CoreBin)
	}
	var built *configx.BuildResult
	if !opts.SkipMerge {
		// Every stopped-core start performs exactly one full merge + validation.
		// This is where the delayed lightweight preselect change becomes active.
		b, berr := configx.Build(p)
		if berr != nil {
			return nil, berr
		}
		if cerr := configx.Commit(p, b); cerr != nil {
			return nil, cerr
		}
		built = b
	} else if !fsx.Exists(p.RuntimeConfig()) {
		return nil, errs.New(errs.CodeNotFound, "runtime/config.yaml missing; run `mihomoctl merge` first")
	}
	_ = os.Remove(p.StoppedMarker())
	_ = os.Remove(p.CircuitMarker())

	// Task #020 (v3 stage 2): best-effort isolation structure. service.sh
	// creates it at boot; creating it here too keeps manual starts (no reboot)
	// isolated as well. A failure only means isolation is unavailable.
	_ = cgroupx.EnsureStructure()

	pid, version, serr := startOnce(p, opts.Timeout)
	if serr == nil {
		st := ReadEffective(p)
		st.Running = true
		st.PID = pid
		st.StartedAt = time.Now().UTC().Format(time.RFC3339)
		st.CoreVersion = version
		st.StoppedByUser = false
		st.LastError = ""
		if built != nil && built.Shared != nil {
			// Build() and BuildFast() run the same merge/overlay pipeline; the
			// just-built result has the same Shared.State without parsing the
			// fragments and running mihomo -v a second time.
			st.SharedState = built.Shared.State
		} else if b, berr := configx.BuildFast(p); berr == nil && b.Shared != nil {
			st.SharedState = b.Shared.State
		}
		WriteEffective(p, st)
		return &StartResult{Running: true, PID: pid, Started: true, CoreVersion: version, LogFile: p.CoreLog()}, nil
	}

	// Automatic rollback to the previous known-good runtime config.
	firstErr := serr
	if opts.AllowRollback && fsx.Exists(p.RuntimeConfigBak()) {
		if cerr := fsx.CopyFile(p.RuntimeConfigBak(), p.RuntimeConfig(), 0o600); cerr == nil {
			pid2, version2, serr2 := startOnce(p, opts.Timeout)
			if serr2 == nil {
				st := ReadEffective(p)
				st.Running = true
				st.PID = pid2
				st.StartedAt = time.Now().UTC().Format(time.RFC3339)
				st.CoreVersion = version2
				st.StoppedByUser = false
				st.LastError = ""
				WriteEffective(p, st)
				return &StartResult{Running: true, PID: pid2, Started: true, RolledBack: true, CoreVersion: version2, LogFile: p.CoreLog()}, nil
			}
			firstErr = serr2
		}
	}
	st := ReadEffective(p)
	st.Running = false
	st.PID = 0
	st.LastError = redact.String(firstErr.Error())
	WriteEffective(p, st)
	return nil, firstErr
}

func Stop(p paths.Paths) (*StopResult, error) {
	lock, err := fsx.AcquireLock(p.ServiceLock())
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "acquire service lock")
	}
	defer lock.Release()
	return stopLocked(p)
}

// stopLocked implements Stop without acquiring ServiceLock; callers must hold it.
// Signals are only ever sent to a PID whose binary identity was verified first
// (Linux): a reused PID is reconciled as "already stopped" instead of being
// TERM/KILLed.
func stopLocked(p paths.Paths) (*StopResult, error) {
	pid := ReadPID(p)
	if pid <= 0 || !Alive(pid) || !pidIdentity(pid, p.CoreBin) {
		// Not running — or the PID was reused by an unrelated process after the
		// core exited. Never signal it; clear the stale PID file instead.
		_ = os.Remove(p.PidFile())
		markStopped(p, "stopped")
		st := ReadEffective(p)
		st.Running = false
		st.PID = 0
		st.StoppedByUser = true
		st.LastError = ""
		WriteEffective(p, st)
		return &StopResult{Stopped: false, AlreadyStopped: true}, nil
	}
	_ = Term(pid)
	deadline := time.Now().Add(5 * time.Second)
	backoff := 20 * time.Millisecond
	for time.Now().Before(deadline) {
		if !Alive(pid) || !pidIdentity(pid, p.CoreBin) {
			break
		}
		time.Sleep(backoff)
		if backoff < 150*time.Millisecond {
			backoff *= 2
			if backoff > 150*time.Millisecond {
				backoff = 150 * time.Millisecond
			}
		}
	}
	if Alive(pid) && pidIdentity(pid, p.CoreBin) {
		_ = Kill(pid)
		deadline = time.Now().Add(2 * time.Second)
		killBackoff := 20 * time.Millisecond
		for time.Now().Before(deadline) && Alive(pid) && pidIdentity(pid, p.CoreBin) {
			time.Sleep(killBackoff)
			if killBackoff < 100*time.Millisecond {
				killBackoff *= 2
				if killBackoff > 100*time.Millisecond {
					killBackoff = 100 * time.Millisecond
				}
			}
		}
	}
	// Identity re-checked here so a PID reused mid-stop reports the core as
	// gone instead of "did not exit" (and off Linux this equals the old
	// Alive-only semantics).
	still := Alive(pid) && pidIdentity(pid, p.CoreBin)
	_ = os.Remove(p.PidFile())
	markStopped(p, "stopped")
	st := ReadEffective(p)
	st.Running = false
	st.PID = 0
	st.StoppedByUser = true
	st.LastError = ""
	WriteEffective(p, st)
	if still {
		return nil, errs.New("stop_failed", "core pid %d did not exit after SIGKILL", pid)
	}
	return &StopResult{Stopped: true, PID: pid}, nil
}

// RestartIfNotStopped atomically guards and restarts the running core under a
// single ServiceLock hold. It returns ErrStoppedByUser when a stop marker is
// present or the core is not running, so background rule updates never revive
// a user-stopped core and cannot race with `mihomoctl stop`.
func RestartIfNotStopped(p paths.Paths, opts StartOptions) (*StartResult, error) {
	if opts.Timeout <= 0 {
		opts.Timeout = 20 * time.Second
	}
	if err := p.EnsureDataDirs(); err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "create data dirs")
	}
	lock, err := fsx.AcquireLock(p.ServiceLock())
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "acquire service lock")
	}
	defer lock.Release()

	if fsx.Exists(p.StoppedMarker()) {
		return nil, ErrStoppedByUser
	}
	if running, _ := IsRunning(p); !running {
		return nil, ErrStoppedByUser
	}
	if _, err := stopLocked(p); err != nil {
		return nil, err
	}
	return startLocked(p, opts)
}

// APIStatus returns controller version and eBPF summary when the core is running.
func APIStatus(ctx context.Context, p paths.Paths) (version map[string]any, ebpf map[string]any, reachable bool, err error) {
	client := Client(p)
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	version, verr := client.Version(cctx)
	if verr != nil {
		return nil, nil, false, verr
	}
	if sum, serr := client.EbpfSummary(cctx); serr == nil {
		ebpf = sum
	}
	return version, ebpf, true, nil
}

var errNotRunning = errors.New("core not running")
