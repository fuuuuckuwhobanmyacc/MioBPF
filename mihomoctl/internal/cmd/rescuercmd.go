package cmd

import (
	"time"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/logx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/rescuex"
)

// Task #022a (v3 stage 3-2a): the TTL temporary direct-connect rescue.
//
// When the core is alive but the proxy path is unusable, `mihomoctl rescue on`
// opens a rescue window (default 10m, bounds 1m..60m): every Build re-applies
// the pre-stage-2 full-exclusion overlay (uid 0 + 0:9999, the same mechanism
// as the circuit breaker fallback) on top of the critical set. The window
// auto-revokes: once the TTL passes the next Build/merge stops applying the
// overlay, and the daemon's rescue watch actively triggers one rebuild + hot
// reload (RescueExpire) so the critical exclude set comes back without any
// user action. `rescue off` ends the window immediately.
//
// The rescue state (cache/rescue-state.json) is separate from the breaker
// state: a manual rescue off never clears the breaker, and a breaker reset
// never clears the rescue window (task #022a priority rule). Both overlays can
// be active at once; the snapshot then records both reasons.

func cmdRescue(args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage,
			"usage: mihomoctl rescue on [--ttl 10m] | rescue off | rescue status"))
	}
	p := paths.Load()
	switch args[0] {
	case "on":
		return cmdRescueOn(p, args[1:])
	case "off":
		return cmdRescueOff(p, args[1:])
	case "status":
		return cmdRescueStatus(p, args[1:])
	default:
		return fail(errs.New(errs.CodeUsage,
			"unknown rescue subcommand %q; usage: mihomoctl rescue on [--ttl 10m] | off | status", args[0]))
	}
}

// cmdRescueOn opens (or renews) the rescue window, then commits the overlay and
// applies it to a running core. A corrupt state file is replaced (degraded to
// a fresh window with a note) instead of fabricating the old state.
func cmdRescueOn(p paths.Paths, args []string) (any, error) {
	a, err := nest.Parse(args) // --ttl takes a value; no bool flags here
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "rescue on"))
	}
	if len(a.Pos) != 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rescue on [--ttl 10m]"))
	}
	ttl, terr := rescuex.ParseTTL(a.Get("ttl", ""))
	if terr != nil {
		return fail(errs.Wrap(errs.CodeUsage, terr, "rescue on --ttl"))
	}
	return withLock(p, func() (any, error) {
		st, lerr := rescuex.LoadState(p.RescueState())
		if lerr != nil {
			// Corrupt state: degrade to a fresh window (the save below
			// rewrites the file); never inherit fabricated state.
			st = &rescuex.State{}
		}
		renewed := st.Enabled
		now := time.Now()
		prev := *st
		st.Enabled = true
		st.EnabledAt = now.UTC().Format(time.RFC3339)
		st.TTL = ttl.String()
		st.ExpiresAt = now.Add(ttl).UTC().Format(time.RFC3339)
		st.Source = rescuex.SourceCLI
		st.OffAt = ""
		st.OffReason = ""
		if serr := rescuex.SaveState(p.RescueState(), st); serr != nil {
			return nil, errs.Wrap(errs.CodeInternal, serr, "persist rescue window")
		}
		// Build re-applies the overlay because the persisted state is now
		// active; the snapshot carries rescue_reason.
		b, berr := configx.Build(p)
		if berr != nil {
			_ = rescuex.SaveState(p.RescueState(), &prev)
			return nil, errs.Wrap(errs.CodeValidate, berr, "rescue overlay build")
		}
		if cerr := configx.Commit(p, b); cerr != nil {
			_ = rescuex.SaveState(p.RescueState(), &prev)
			return nil, cerr
		}
		out := obj(map[string]any{
			"enabled":        true,
			"renewed":        renewed,
			"ttl":            st.TTL,
			"enabled_at":     st.EnabledAt,
			"expires_at":     st.ExpiresAt,
			"remaining_sec":  st.RemainingSec(time.Now()),
			"source":         st.Source,
			"runtime_sha256": b.SHA256,
			"generation":     snapshotGeneration(p),
			"warnings":       b.Warnings,
			"hot_reloaded":   false,
		})
		if lerr != nil {
			out["note"] = "previous rescue state was unreadable; replaced with a fresh window"
		}
		applyConfigToRunningCore(p, out)
		logRescueEvent(p, "TTL rescue ON: ttl=%s expires_at=%s source=%s (generation %v)",
			st.TTL, st.ExpiresAt, st.Source, out["generation"])
		return out, nil
	})
}

// cmdRescueOff ends the rescue window immediately and rebuilds the critical
// exclude set. It never touches the breaker state: when the breaker is tripped
// the full-exclusion fallback stays (Build keeps applying it).
func cmdRescueOff(p paths.Paths, args []string) (any, error) {
	a, err := nest.Parse(args, "quiet")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "rescue off"))
	}
	if len(a.Pos) != 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rescue off"))
	}
	return withLock(p, func() (any, error) {
		st, lerr := rescuex.LoadState(p.RescueState())
		if lerr != nil {
			// Corrupt state: clear it honestly (degraded to off), no rebuild
			// is needed because the overlay was never applied from it.
			st = &rescuex.State{}
			_ = rescuex.SaveState(p.RescueState(), st)
			return obj(map[string]any{
				"rescued": false,
				"note":    "rescue state was unreadable; cleared (degraded to off)",
			}), nil
		}
		if !st.Enabled {
			return obj(map[string]any{
				"rescued": false,
				"note":    "rescue not enabled; nothing to do",
			}), nil
		}
		now := time.Now()
		prev := *st
		st.Enabled = false
		st.OffAt = now.UTC().Format(time.RFC3339)
		st.OffReason = rescuex.OffManual
		if serr := rescuex.SaveState(p.RescueState(), st); serr != nil {
			return nil, errs.Wrap(errs.CodeInternal, serr, "clear rescue window")
		}
		b, berr := configx.Build(p)
		if berr != nil {
			_ = rescuex.SaveState(p.RescueState(), &prev)
			return nil, berr
		}
		if cerr := configx.Commit(p, b); cerr != nil {
			_ = rescuex.SaveState(p.RescueState(), &prev)
			return nil, cerr
		}
		out := obj(map[string]any{
			"rescued":        true,
			"off_at":         st.OffAt,
			"runtime_sha256": b.SHA256,
			"generation":     snapshotGeneration(p),
			"warnings":       b.Warnings,
			"hot_reloaded":   false,
		})
		applyConfigToRunningCore(p, out)
		logRescueEvent(p, "TTL rescue OFF (manual): critical exclude set restored (generation %v)", out["generation"])
		return out, nil
	})
}

func cmdRescueStatus(p paths.Paths, args []string) (any, error) {
	a, err := nest.Parse(args, "quiet")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "rescue status"))
	}
	if len(a.Pos) != 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rescue status"))
	}
	st, lerr := rescuex.LoadState(p.RescueState())
	if lerr != nil {
		// Corrupt state degrades visibly instead of fabricating a window.
		return obj(map[string]any{
			"state": "unreadable",
			"note":  redact.String(lerr.Error()),
		}), nil
	}
	return obj(st.Summary(time.Now())), nil
}

// RescueExpire executes the TTL-expiry recovery: once the window has passed it
// clears the enabled flag (off_reason=expired), rebuilds + commits the critical
// exclude set and applies it to a running core. Exported for the daemon rescue
// watch and idempotent under the CLI lock: a disabled or still-active window
// is a no-op, and a commit failure rolls the state marking back.
func RescueExpire(p paths.Paths) (map[string]any, error) {
	res, err := withLock(p, func() (any, error) {
		st, lerr := rescuex.LoadState(p.RescueState())
		if lerr != nil {
			// Corrupt state degrades to "no window": nothing to expire.
			return obj(map[string]any{
				"expired": false,
				"note":    "rescue state unreadable; nothing to expire",
			}), nil
		}
		now := time.Now()
		if !st.Enabled {
			return obj(map[string]any{"expired": false, "note": "rescue not enabled"}), nil
		}
		if st.Active(now) {
			return obj(map[string]any{
				"expired":       false,
				"remaining_sec": st.RemainingSec(now),
			}), nil
		}
		prev := *st
		st.Enabled = false
		st.OffAt = now.UTC().Format(time.RFC3339)
		st.OffReason = rescuex.OffExpired
		if serr := rescuex.SaveState(p.RescueState(), st); serr != nil {
			return nil, errs.Wrap(errs.CodeInternal, serr, "clear expired rescue window")
		}
		b, berr := configx.Build(p)
		if berr != nil {
			_ = rescuex.SaveState(p.RescueState(), &prev)
			return nil, errs.Wrap(errs.CodeValidate, berr, "rescue expiry build")
		}
		if cerr := configx.Commit(p, b); cerr != nil {
			_ = rescuex.SaveState(p.RescueState(), &prev)
			return nil, cerr
		}
		out := obj(map[string]any{
			"expired":        true,
			"off_at":         st.OffAt,
			"runtime_sha256": b.SHA256,
			"generation":     snapshotGeneration(p),
			"warnings":       b.Warnings,
			"hot_reloaded":   false,
		})
		applyConfigToRunningCore(p, out)
		logRescueEvent(p, "TTL rescue expired: critical exclude set restored (generation %v)", out["generation"])
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	m, _ := res.(map[string]any)
	return m, nil
}

// applyConfigToRunningCore is shared with breakercmd.go: hot-reload the running
// core with the freshly committed config, restart when the reload fails, and
// never revive a user-stopped core.

func logRescueEvent(p paths.Paths, format string, args ...any) {
	line := logx.Event("rescue", format, args...)
	_ = logx.AppendLine(p.ServiceLog(), redact.String(line), 4<<20, 3)
}
