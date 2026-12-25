package cmd

import (
	"context"
	"errors"
	"strconv"
	"time"

	"mihomoctl/internal/apppolicy"
	"mihomoctl/internal/breakerx"
	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/logx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
)

// Task #021 (v3 stage 3): the protection circuit breaker.
//
// The daemon-side monitor (breakerx.Monitor) evaluates three sliding windows
// over the signal feed and calls BreakerTrip when a window crosses its
// threshold. The trip action:
//
//  1. persists the tripped state (reason, window evidence, 10-minute cooldown);
//  2. commits the pre-stage-2 full-exclusion fallback (uid 0 + 0:9999 on top
//     of the critical set, package-name boundary kept, circuit_breaker
//     attribution, breaker_reason in the snapshot);
//  3. hot-reloads (or restarts) the running core so the fallback takes effect.
//
// There is no automatic recovery: `mihomoctl breaker reset` is the only way
// back to the critical exclude set. The CLI surface is `breaker status`,
// `breaker reset` and `breaker inject` (synthetic events for verification);
// the hidden `__breaker-check` runs one deterministic evaluation+trip pass
// without observations (integration tests and manual diagnostics).

const breakerSignalsHelp = "dns-timeout|dns-ok|portal-detected|portal-ok|core-restart|core-disconnect"

func cmdBreaker(args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage,
			"usage: mihomoctl breaker status | breaker reset | breaker inject <signal> [--count N] [--detail TEXT]"))
	}
	p := paths.Load()
	switch args[0] {
	case "status":
		return cmdBreakerStatus(p, args[1:])
	case "reset":
		return cmdBreakerReset(p, args[1:])
	case "inject":
		return cmdBreakerInject(p, args[1:])
	default:
		return fail(errs.New(errs.CodeUsage,
			"unknown breaker subcommand %q; usage: mihomoctl breaker status | reset | inject <signal>", args[0]))
	}
}

func cmdBreakerStatus(p paths.Paths, args []string) (any, error) {
	a, err := nest.Parse(args, "quiet")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "breaker status"))
	}
	if len(a.Pos) != 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl breaker status"))
	}
	st, lerr := breakerx.LoadState(p.BreakerState())
	if lerr != nil {
		return obj(map[string]any{
			"state": "unreadable",
			"note":  redact.String(lerr.Error()),
		}), nil
	}
	out := breakerStateMap(p, st)
	return obj(out), nil
}

// breakerStateMap is the shared breaker summary (status CLI, status command,
// diagnose bundle): persisted state plus the feed summary over the longest
// window so recent activity is visible without reading the raw feed.
func breakerStateMap(p paths.Paths, st *breakerx.State) map[string]any {
	now := time.Now()
	out := map[string]any{
		"tripped":        st.Tripped,
		"reason":         st.Reason,
		"tripped_at":     st.TrippedAt,
		"cooldown_until": st.CooldownUntil,
		"locked":         st.Locked(now),
		"reset_at":       st.ResetAt,
		"trips":          len(st.Trips),
		"evidence":       st.Evidence,
	}
	if st.Tripped && st.CooldownUntil != "" {
		if t, perr := time.Parse(time.RFC3339, st.CooldownUntil); perr == nil && now.Before(t) {
			out["cooldown_remaining_sec"] = int(time.Until(t).Seconds())
		}
	}
	events, lerr := breakerx.LoadEvents(p.BreakerEvents())
	if lerr != nil {
		out["feed"] = map[string]any{"state": "unreadable", "note": redact.String(lerr.Error())}
		return out
	}
	counts := map[string]int{}
	cutoff := now.Add(-breakerx.PortalWindow).Unix() // longest window (5 min)
	for _, e := range events {
		if e.TS >= cutoff {
			counts[e.Signal]++
		}
	}
	recent := make(map[string]any, len(counts))
	for k, v := range counts {
		recent[k] = v
	}
	out["feed"] = map[string]any{"events": len(events), "recent_by_signal": recent}
	return out
}

// cmdBreakerReset is the manual recovery: clear the tripped state and the
// event feed, then rebuild and commit the critical exclude set (Build no
// longer applies the fallback overlay once the state is cleared) and apply it
// to a running core. Trip history is kept for diagnostics.
func cmdBreakerReset(p paths.Paths, args []string) (any, error) {
	a, err := nest.Parse(args, "quiet")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "breaker reset"))
	}
	if len(a.Pos) != 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl breaker reset"))
	}
	return withLock(p, func() (any, error) {
		st, lerr := breakerx.LoadState(p.BreakerState())
		if lerr != nil {
			// Corrupt state: treat as closed, but still clear the corrupt file
			// and any stale feed so the next build is clean.
			st = &breakerx.State{}
		}
		if !st.Tripped {
			_ = breakerx.ClearFeed(p.BreakerEvents())
			if lerr != nil {
				_ = breakerx.SaveState(p.BreakerState(), st)
			}
			return obj(map[string]any{
				"reset":          false,
				"tripped_before": false,
				"note":           "circuit breaker not tripped; nothing to reset",
			}), nil
		}
		now := time.Now()
		cleared := &breakerx.State{
			Tripped: false,
			ResetAt: now.UTC().Format(time.RFC3339),
			Trips:   st.Trips, // keep trip history for diagnostics
		}
		if serr := breakerx.SaveState(p.BreakerState(), cleared); serr != nil {
			return nil, errs.Wrap(errs.CodeInternal, serr, "clear circuit breaker state")
		}
		if cerr := breakerx.ClearFeed(p.BreakerEvents()); cerr != nil {
			return nil, cerr
		}
		b, berr := configx.Build(p)
		if berr != nil {
			// Roll the tripped marking back so state and runtime stay
			// consistent (the fallback config is still committed; the monitor
			// may retry the trip after the feed rebuilds).
			_ = breakerx.SaveState(p.BreakerState(), st)
			return nil, berr
		}
		if cerr := configx.Commit(p, b); cerr != nil {
			_ = breakerx.SaveState(p.BreakerState(), st)
			return nil, cerr
		}
		out := obj(map[string]any{
			"reset":          true,
			"tripped_before": true,
			"runtime_sha256": b.SHA256,
			"generation":     snapshotGeneration(p),
			"warnings":       b.Warnings,
			"hot_reloaded":   false,
		})
		applyConfigToRunningCore(p, out)
		logBreakerEvent(p, "breaker reset; critical exclude set restored (generation %v)", out["generation"])
		return out, nil
	})
}

func cmdBreakerInject(p paths.Paths, args []string) (any, error) {
	a, err := nest.Parse(args) // --count/--detail take values; not bool flags
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "breaker inject"))
	}
	if len(a.Pos) != 1 {
		return fail(errs.New(errs.CodeUsage,
			"usage: mihomoctl breaker inject <%s> [--count N] [--detail TEXT]", breakerSignalsHelp))
	}
	signal := breakerx.NormalizeSignal(a.Pos[0])
	if !breakerx.ValidSignal(signal) {
		return fail(errs.New(errs.CodeUsage,
			"unknown breaker signal %q; expected one of: %s", a.Pos[0], breakerSignalsHelp))
	}
	count := 1
	if a.Has("count") {
		n, cerr := strconv.Atoi(a.Get("count", "1"))
		if cerr != nil || n < 1 {
			return fail(errs.New(errs.CodeUsage, "--count must be a positive integer"))
		}
		if n > 200 {
			return fail(errs.New(errs.CodeUsage, "--count must be at most 200"))
		}
		count = n
	}
	detail := redact.String(a.Get("detail", ""))
	now := time.Now()
	events := make([]breakerx.Event, 0, count)
	for i := 0; i < count; i++ {
		events = append(events, breakerx.Event{TS: now.Unix(), Signal: signal, Source: "sim", Detail: detail})
	}
	if aerr := breakerx.AppendEvents(p.BreakerEvents(), p.BreakerEventsLock(), events...); aerr != nil {
		return nil, aerr
	}
	return obj(map[string]any{
		"injected": count,
		"signal":   signal,
		"source":   "sim",
		"feed":     p.BreakerEvents(),
	}), nil
}

// BreakerTrip executes the trip action. It is exported for the daemon monitor
// (in-process) and is idempotent under the CLI lock: an already-tripped or
// cooldown-locked breaker never produces a second commit. On a commit failure
// the tripped marking is rolled back so the monitor can retry once the feed
// rebuilds.
func BreakerTrip(p paths.Paths, reason string, evidence breakerx.Evidence) (map[string]any, error) {
	res, err := withLock(p, func() (any, error) {
		st, lerr := breakerx.LoadState(p.BreakerState())
		if lerr != nil {
			// Corrupt state degrades to closed (honest warning via the caller);
			// the trip below rewrites the file.
			st = &breakerx.State{}
		}
		now := time.Now()
		if st.Tripped {
			// Tripped (inside or past the cooldown): never a second commit.
			// locked=true additionally reports the 10-minute cooldown window.
			out := map[string]any{
				"tripped":         true,
				"already_tripped": true,
				"reason":          st.Reason,
				"tripped_at":      st.TrippedAt,
				"locked":          st.Locked(now),
			}
			if st.Locked(now) {
				out["cooldown_until"] = st.CooldownUntil
			}
			return obj(out), nil
		}
		prev := *st
		st.Tripped = true
		st.Reason = reason
		st.TrippedAt = now.UTC().Format(time.RFC3339)
		st.CooldownUntil = now.Add(breakerx.Cooldown).UTC().Format(time.RFC3339)
		st.Evidence = evidence
		st.AddTrip(breakerx.TripRecord{At: st.TrippedAt, Reason: reason, Evidence: evidence})
		if serr := breakerx.SaveState(p.BreakerState(), st); serr != nil {
			return nil, errs.Wrap(errs.CodeInternal, serr, "persist circuit breaker trip")
		}
		// Build re-applies the full-exclusion fallback because the persisted
		// state is now tripped; the snapshot carries breaker_reason.
		b, berr := configx.Build(p)
		if berr != nil {
			_ = breakerx.SaveState(p.BreakerState(), &prev)
			return nil, errs.Wrap(errs.CodeValidate, berr, "circuit breaker fallback build")
		}
		if cerr := configx.Commit(p, b); cerr != nil {
			_ = breakerx.SaveState(p.BreakerState(), &prev)
			return nil, cerr
		}
		out := obj(map[string]any{
			"tripped":        true,
			"reason":         reason,
			"tripped_at":     st.TrippedAt,
			"cooldown_until": st.CooldownUntil,
			"runtime_sha256": b.SHA256,
			"generation":     snapshotGeneration(p),
			"warnings":       b.Warnings,
			"hot_reloaded":   false,
		})
		applyConfigToRunningCore(p, out)
		logBreakerEvent(p, "CIRCUIT BREAKER TRIPPED: reason=%s; full-exclusion fallback (uid 0 + 0:9999) committed (generation %v); cooldown until %s",
			redact.String(reason), out["generation"], st.CooldownUntil)
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	m, _ := res.(map[string]any)
	return m, nil
}

// BreakerCheckOnce runs one deterministic evaluation+trip pass over the current
// feed without any observation (no probes). It is the entry point for the
// hidden __breaker-check CLI used by integration tests and manual diagnostics;
// the daemon's monitor calls BreakerTrip through its own trip callback.
func BreakerCheckOnce(p paths.Paths) (map[string]any, error) {
	st, lerr := breakerx.LoadState(p.BreakerState())
	if lerr != nil {
		st = &breakerx.State{}
	}
	events, ferr := breakerx.LoadEvents(p.BreakerEvents())
	if ferr != nil {
		return nil, ferr
	}
	now := time.Now()
	reason, evidence, hit := breakerx.Evaluate(events, now)
	out := obj(map[string]any{
		"checked":        true,
		"triggered":      hit,
		"reason":         reason,
		"evidence":       evidence,
		"events":         len(events),
		"tripped_before": st.Tripped,
		"locked":         st.Locked(now),
	})
	if hit && !st.Tripped {
		tripOut, terr := BreakerTrip(p, reason, evidence)
		if terr != nil {
			return nil, terr
		}
		out["trip_result"] = tripOut
	}
	return out, nil
}

// cmdBreakerCheckCLI serves the hidden __breaker-check command (Run-level, so
// the daemon RPC exec allowlist never exposes it).
func cmdBreakerCheckCLI(args []string) (any, error) {
	if _, err := nest.Parse(args, "quiet"); err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "__breaker-check"))
	}
	p := paths.Load()
	out, err := BreakerCheckOnce(p)
	if err != nil {
		return fail(err)
	}
	return out, nil
}

// applyConfigToRunningCore hot-reloads the running core with the freshly
// committed runtime config; when the hot reload fails it restarts the core
// (skipping the merge — the config was just committed) so the fallback or the
// restored critical set actually takes effect. A user-stopped core is never
// revived (RestartIfNotStopped honors the stop marker).
func applyConfigToRunningCore(p paths.Paths, out map[string]any) {
	running, _ := proc.IsRunning(p)
	if !running {
		out["note"] = "core not running; config takes effect at next start"
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	rerr := proc.Client(p).ReloadConfig(ctx, p.RuntimeConfig(), false)
	cancel()
	if rerr == nil {
		out["hot_reloaded"] = true
		return
	}
	out["hot_reload_error"] = redact.String(rerr.Error())
	if _, serr := proc.RestartIfNotStopped(p, proc.StartOptions{Timeout: 30 * time.Second, AllowRollback: true, SkipMerge: true}); serr != nil {
		if errors.Is(serr, proc.ErrStoppedByUser) {
			out["restart_skipped"] = "core stopped by user"
		} else {
			out["restart_error"] = redact.String(serr.Error())
		}
		return
	}
	out["restarted"] = true
}

func snapshotGeneration(p paths.Paths) int {
	if snap, err := apppolicy.LoadSnapshot(p.AppPolicySnapshot()); err == nil && snap != nil {
		return snap.Generation
	}
	return 0
}

func logBreakerEvent(p paths.Paths, format string, args ...any) {
	line := logx.Event("breaker", format, args...)
	_ = logx.AppendLine(p.ServiceLog(), redact.String(line), 4<<20, 3)
}
