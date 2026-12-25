package daemon

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"mihomoctl/internal/breakerx"
	"mihomoctl/internal/cmd"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/logx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/rescuex"
)

// Task #021 (v3 stage 3): the protection circuit breaker monitor runs inside
// the long-lived daemon (started unconditionally by service.sh's supervisor,
// independent of autostart, as root). It evaluates three sliding windows over
// the signal feed and trips exactly once per storm:
//
//   - core: PID changes without a user stop (restarts) and API-unreachable
//     while running (disconnects), from the pid file and the controller API;
//   - dns: the core's own resolver (/dns/query) probed against a domestic
//     domain, gated on the core running and its API reachable, so an API
//     outage produces disconnect events instead of fake DNS timeouts;
//   - portal: a direct probe of the captive-portal endpoint the system itself
//     uses (ROM-configured probe URL, AOSP default fallback). The daemon lives
//     in the bypass cgroup, so the probe is direct — mirroring how Android's
//     own portal probe (uid 1000, critical set, direct) experiences DNS/proxy
//     breakage.
//
// Every observation is best-effort and degrades independently; a failing probe
// never trips anything by itself. The trip executor is cmd.BreakerTrip
// (idempotent under the CLI lock: it re-checks the persisted state, applies
// the full-exclusion fallback, commits, hot-reloads/restarts, and persists the
// reason + window evidence + 10-minute cooldown).
//
// Degraded sources (documented in the task report): the DNS probe tests the
// core's upstream resolver, not the hijack plumbing (a hijack-path break with
// a healthy upstream is covered only partially, by the core windows); the
// portal probe reflects what a direct probe sees, not per-app interception
// outcomes; restart detection under-counts across daemon restarts (in-memory
// PID state), never over-counts.

const breakerDNSProbeDomain = "www.baidu.com"
const breakerPortalProbeDefault = "https://connectivitycheck.gstatic.com/generate_204"

func startBreakerMonitor(ctx context.Context) {
	p := paths.Load()
	mon := breakerx.NewMonitor(breakerx.MonitorOptions{
		Paths:         p,
		ObserveCore:   observeCore(p),
		ObserveDNS:    observeDNS(p),
		ObservePortal: observePortal(),
		Trip: func(reason string, evidence breakerx.Evidence) error {
			_, err := cmd.BreakerTrip(p, reason, evidence)
			return err
		},
		Logf: func(format string, args ...any) {
			_ = logx.AppendLine(p.ServiceLog(), redact.String(logx.Event("breaker", format, args...)), 4<<20, 3)
		},
	})
	go mon.Run(ctx)
}

// rescueWatchTick is the independent lightweight expiry-check interval (task
// #022a): the watch reads one small JSON file per tick — no probes, no core
// API calls.
const rescueWatchTick = 10 * time.Second

// startRescueWatch runs the TTL-rescue expiry check inside the daemon (task
// #022a, v3 stage 3-2a). It is deliberately independent of the breaker monitor
// tick: the breaker's cooldown lock must never block the rescue revocation,
// and vice versa. Every rescueWatchTick it reads cache/rescue-state.json; once
// an enabled window has passed its expiry it triggers exactly one rebuild +
// hot reload through cmd.RescueExpire (idempotent under the CLI lock), so the
// critical exclude set comes back without any user action.
func startRescueWatch(ctx context.Context) {
	p := paths.Load()
	logf := func(format string, args ...any) {
		_ = logx.AppendLine(p.ServiceLog(), redact.String(logx.Event("rescue", format, args...)), 4<<20, 3)
	}
	go func() {
		t := time.NewTicker(rescueWatchTick)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				st, err := rescuex.LoadState(p.RescueState())
				if err != nil {
					logf("rescue watch: state file unreadable (%v)", err)
					continue
				}
				if st == nil || !st.Enabled || st.Active(time.Now()) {
					continue
				}
				if _, err := cmd.RescueExpire(p); err != nil {
					logf("rescue watch: expiry recovery failed: %v", err)
				}
			}
		}
	}()
}

func observeCore(p paths.Paths) func() (int, bool, bool, bool) {
	return func() (int, bool, bool, bool) {
		running, pid := proc.IsRunning(p)
		reachable := false
		if running {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_, err := proc.Client(p).Version(ctx)
			cancel()
			reachable = err == nil
		}
		return pid, running, reachable, fsx.Exists(p.StoppedMarker())
	}
}

func observeDNS(p paths.Paths) func() (string, string) {
	return func() (string, string) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		resp, err := proc.Client(p).QueryDNS(ctx, breakerDNSProbeDomain, "A")
		if err != nil {
			return breakerx.SignalDNSTimeout, redact.String(err.Error())
		}
		if resp.Status != 0 {
			return breakerx.SignalDNSTimeout, fmt.Sprintf("dns rcode %d probing %s", resp.Status, breakerDNSProbeDomain)
		}
		return breakerx.SignalDNSSuccess, ""
	}
}

// portalProbeURL resolves the captive-portal probe endpoint the system itself
// uses: the ROM-configured probe URL from the settings provider, falling back
// to the AOSP default. Resolved once — the daemon is long-lived and the ROM
// rarely changes it.
func portalProbeURL() string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, key := range []string{"captive_portal_https_url", "captive_portal_http_url"} {
		out, err := exec.CommandContext(ctx, "settings", "get", "global", key).Output()
		if err != nil {
			continue
		}
		if u := strings.TrimSpace(string(out)); u != "" && u != "null" {
			return u
		}
	}
	return breakerPortalProbeDefault
}

func observePortal() func() (string, string) {
	url := portalProbeURL()
	client := &http.Client{Timeout: 3 * time.Second}
	return func() (string, string) {
		resp, err := client.Get(url)
		if err != nil {
			return breakerx.SignalPortalDetected, redact.String(err.Error())
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusNoContent {
			return breakerx.SignalPortalOK, ""
		}
		return breakerx.SignalPortalDetected, fmt.Sprintf("portal probe returned http %d", resp.StatusCode)
	}
}
