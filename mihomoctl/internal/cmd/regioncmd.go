package cmd

import (
	"errors"
	"os"
	"time"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/regionx"
	"mihomoctl/internal/rulesx"
	"mihomoctl/internal/txn"
)

// cmdRulesRegion implements `mihomoctl rules region list|set <cc>` (task #047).
// The region selects which direct-connect bypass rule-set the eBPF inbound uses;
// switching is a structural config change (providers added/removed), so a running
// core is restarted with a health check and rolled back on failure.
func cmdRulesRegion(p paths.Paths, args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rules region list | rules region set <cc>"))
	}
	switch args[0] {
	case "list":
		return cmdRulesRegionList(p, args[1:])
	case "set":
		return cmdRulesRegionSet(p, args[1:])
	default:
		return fail(errs.New(errs.CodeUsage, "unknown rules region subcommand %q (want list or set)", args[0]))
	}
}

func cmdRulesRegionList(p paths.Paths, args []string) (any, error) {
	if _, err := nest.Parse(args, "quiet"); err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "rules region list"))
	}
	region, err := regionx.LoadRegion(p)
	if err != nil {
		return nil, err
	}
	presets := make([]map[string]any, 0, len(regionx.PresetRegions))
	for _, r := range regionx.PresetRegions {
		provs := regionx.Providers(r)
		names := make([]string, 0, len(provs))
		for _, s := range provs {
			names = append(names, s.Name)
		}
		presets = append(presets, map[string]any{
			"code":        r,
			"providers":   names,
			"ip_provider": regionx.IPProvider(r),
		})
	}
	active := map[string]any{"code": region, "selected": region != "", "preset": regionx.IsPreset(region)}
	if region != "" {
		provs := regionx.Providers(region)
		names := make([]string, 0, len(provs))
		files := make([]map[string]any, 0, len(provs))
		for _, s := range provs {
			names = append(names, s.Name)
			item := map[string]any{"name": s.Name, "path": p.RuleFile(s.Name), "behavior": s.Behavior}
			if fsx.Exists(p.RuleFile(s.Name)) {
				if st, serr := os.Stat(p.RuleFile(s.Name)); serr == nil {
					item["size"] = st.Size()
				}
				item["present"] = true
			} else {
				item["present"] = false
			}
			files = append(files, item)
		}
		active["providers"] = names
		active["ip_provider"] = regionx.IPProvider(region)
		active["files"] = files
	}
	return obj(map[string]any{
		"region":                  region,
		"selected":                region != "",
		"source":                  p.RulesRegionState(),
		"presets":                 presets,
		"active":                  active,
		"max_bypass_cidr_entries": regionx.MaxBypassCIDRPolicyEntries,
	}), nil
}

func cmdRulesRegionSet(p paths.Paths, args []string) (any, error) {
	a, err := nest.Parse(args, "quiet")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "rules region set"))
	}
	if len(a.Pos) != 1 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rules region set <cc>"))
	}
	code, verr := regionx.Validate(a.Pos[0])
	if verr != nil {
		return fail(verr)
	}
	// Lock-free stage: download + validate every region rule-set first, so a
	// partial region never lands on disk and the global lock is not held during
	// the slow downloads.
	prev, perr := regionx.LoadRegion(p)
	if perr != nil {
		return nil, perr
	}
	if prev == code {
		return obj(map[string]any{"region": code, "previous": prev, "changed": false}), nil
	}
	data, derr := rulesx.DownloadRegion(p, code)
	if derr != nil {
		return nil, derr
	}
	// Lock section: re-check state, snapshot, apply, restart with rollback.
	return withLock(p, func() (any, error) {
		return applyRegion(p, code, data)
	})
}

// applyRegion writes the downloaded region rule-sets, the region state, rebuilds
// and commits the merged config, and restarts a running core. Any failure rolls
// the state file, runtime config and metadata back so on-disk state stays
// consistent with what the core can actually run. The caller holds p.LockFile().
func applyRegion(p paths.Paths, code string, data map[string][]byte) (any, error) {
	prev, perr := regionx.LoadRegion(p)
	if perr != nil {
		return nil, perr
	}
	if prev == code {
		return obj(map[string]any{"region": code, "previous": prev, "changed": false}), nil
	}
	specs := regionx.Providers(code)
	providerNames := make([]string, 0, len(specs))
	for _, s := range specs {
		providerNames = append(providerNames, s.Name)
	}

	// Snapshot everything this switch touches, for full rollback. Includes the
	// auto-update schedule (RescheduleAutoUpdate rewrites it) and the app-policy
	// snapshot (Commit rewrites it) so a rejected region leaves no half-switched
	// state behind.
	files := []string{
		p.RulesRegionState(),
		p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile(),
		p.AppPolicySnapshot(),
		p.RulesAutoUpdateState(), p.RulesAutoUpdateNext(),
	}
	for _, s := range specs {
		files = append(files, p.RuleFile(s.Name))
	}
	snap := txn.Capture(files...)
	rollback := func() error { return snap.Restore() }

	if werr := rulesx.WriteRegionRules(p, data); werr != nil {
		rollback()
		return nil, werr
	}
	if serr := regionx.SaveRegion(p, code); serr != nil {
		rollback()
		return nil, serr
	}
	if rerr := rulesx.RescheduleAutoUpdate(p); rerr != nil {
		rollback()
		return nil, rerr
	}
	b, berr := configx.Build(p)
	if berr != nil {
		rollback()
		return nil, errs.Wrap(errs.CodeValidate, berr, "build config for region %s", code)
	}
	if cerr := configx.Commit(p, b); cerr != nil {
		rollback()
		return nil, cerr
	}

	running, _ := proc.IsRunning(p)
	restarted := false
	if running && !fsx.Exists(p.StoppedMarker()) {
		sr, rerr := proc.RestartIfNotStopped(p, proc.StartOptions{Timeout: 30 * time.Second, AllowRollback: true, SkipMerge: true})
		rejected := rerr != nil && !errors.Is(rerr, proc.ErrStoppedByUser)
		recovered := rerr == nil && sr != nil && sr.RolledBack
		if rejected || recovered {
			// The core rejected the new region (most likely the bypass CIDR count
			// exceeded the kernel BPF map cap). Roll region.json and the config back
			// to the previous region so on-disk state matches a runnable config.
			if rberr := rollback(); rberr != nil {
				return nil, errs.Wrap(errs.CodeInternal, rberr, "region %s rejected and rollback failed: %v", code, redact.String(errorText(rerr)))
			}
			if b2, be2 := configx.Build(p); be2 == nil {
				_ = configx.Commit(p, b2)
			}
			msg := "region " + code + " was rejected by the core (bypass CIDR limit?); rolled back to " + quoteOr(prev, "(default cn)")
			if rerr != nil {
				msg += ": " + redact.String(rerr.Error())
			}
			return nil, errs.New(errs.CodeValidate, "%s", msg)
		}
		if rerr == nil {
			restarted = sr.Started
		}
		// rerr == ErrStoppedByUser: the user stopped the core mid-restart. The
		// region change stays committed and takes effect on the next start.
	}
	return obj(map[string]any{
		"region":       code,
		"previous":     prev,
		"changed":      true,
		"providers":    providerNames,
		"downloaded":   len(data),
		"restarted":    restarted,
		"core_running": running,
	}), nil
}

func quoteOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}