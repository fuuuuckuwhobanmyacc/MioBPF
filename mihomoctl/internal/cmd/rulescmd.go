package cmd

import (
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/regionx"
	"mihomoctl/internal/rulesx"
)

func cmdRules(args []string) (any, error) {
	return cmdRulesWithStdin(args, nil)
}

func cmdRulesWithStdin(args []string, stdin io.Reader) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rules update <name|all> [--if-due] [--url URL] [--sha256 HEX] | rules list | rules auto-update [on|off] | rules region list|set <cc> | rules custom list | rules custom apply --stdin"))
	}
	p := paths.Load()
	switch args[0] {
	case "custom":
		return cmdRulesCustom(p, args[1:], stdin)
	case "region":
		return cmdRulesRegion(p, args[1:])
	case "list":
		if _, err := nest.Parse(args[1:], "quiet"); err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "rules list"))
		}
		sources, err := rulesx.LoadSources(p)
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(sources))
		for n := range sources {
			names = append(names, n)
		}
		sort.Strings(names)
		srcOut := []map[string]any{}
		for _, n := range names {
			s := sources[n]
			srcOut = append(srcOut, map[string]any{
				"name":   n,
				"url":    redact.String(s.URL),
				"sha256": s.SHA256,
			})
		}
		fileOut := []map[string]any{}
		present := map[string]bool{}
		if matches, gerr := filepath.Glob(filepath.Join(p.RulesDir(), "*.mrs")); gerr == nil {
			sort.Strings(matches)
			for _, f := range matches {
				st, serr := os.Stat(f)
				if serr != nil {
					continue
				}
				ruleName := strings.TrimSuffix(filepath.Base(f), ".mrs")
				present[ruleName] = true
				item := map[string]any{"name": ruleName, "path": f, "size": st.Size()}
				if sha, herr := fsx.SHA256File(f); herr == nil {
					item["sha256"] = sha
				}
				data, rerr := os.ReadFile(f)
				if rerr == nil {
					if verr := rulesx.ValidateMRS(data); verr != nil {
						item["valid"] = false
						item["error"] = verr.Error()
					} else {
						item["valid"] = true
					}
				}
				fileOut = append(fileOut, item)
			}
		}
		// Configured sources without an on-disk .mrs are surfaced as missing cards.
		for _, n := range names {
			if present[n] {
				continue
			}
			fileOut = append(fileOut, map[string]any{
				"name":    n,
				"path":    p.RuleFile(n),
				"size":    int64(0),
				"valid":   false,
				"missing": true,
			})
		}
		// Task #047: surface the active direct-connect region so the controller can
		// dynamically show the selected region's rule-sets (no region selector in
		// the UI; the region is chosen at install time or via `rules region set`).
		region, rerr := regionx.LoadRegion(p)
		if rerr != nil {
			return nil, rerr
		}
		// The controller shows only the ACTIVE region's rule-sets (task #047 fix
		// round): when no region is selected the effective region is the cn
		// default, so report the effective region's providers and let the UI
		// filter the on-disk file list by these names. `code`/`selected` keep the
		// raw persisted state (empty code = never selected).
		effective := region
		if effective == "" {
			effective = "cn"
		}
		provs := []any{}
		for _, s := range regionx.Providers(effective) {
			provs = append(provs, map[string]any{
				"name":     s.Name,
				"url":      redact.String(s.URL),
				"behavior": s.Behavior,
				"present":  fsx.Exists(p.RuleFile(s.Name)),
			})
		}
		regionInfo := map[string]any{
			"code":        region,
			"selected":    region != "",
			"providers":   provs,
			"ip_provider": regionx.IPProvider(effective),
		}
		return obj(map[string]any{"sources": srcOut, "files": fileOut, "auto_update": rulesx.AutoUpdateStatus(p), "region": regionInfo}), nil
	case "auto-update":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "rules auto-update"))
		}
		if len(a.Pos) == 0 {
			return obj(rulesx.AutoUpdateStatus(p)), nil
		}
		if len(a.Pos) != 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rules auto-update [on|off]"))
		}
		want := strings.ToLower(strings.TrimSpace(a.Pos[0]))
		if want != "on" && want != "off" {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rules auto-update [on|off]"))
		}
		res, rerr := withLock(p, func() (any, error) {
			changed, serr := rulesx.SetAutoUpdateEnabled(p, want == "on")
			if serr != nil {
				return nil, errs.Wrap(errs.CodeInternal, serr, "write rules-auto-update.conf")
			}
			st := rulesx.AutoUpdateStatus(p)
			st["changed"] = changed
			return obj(st), nil
		})
		return res, rerr
	case "update":
		a, err := nest.Parse(args[1:], "quiet", "if-due")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "rules update"))
		}
		urlOverride := a.Get("url", "")
		shaOverride := a.Get("sha256", "")
		if a.Has("if-due") {
			if len(a.Pos) > 1 || (len(a.Pos) == 1 && a.Pos[0] != "all") || urlOverride != "" || shaOverride != "" {
				return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rules update --if-due (cannot be combined with a rule name, --url or --sha256)"))
			}
			out, derr := rulesx.UpdateDue(p)
			if derr != nil {
				return nil, derr
			}
			return out, nil
		}
		if len(a.Pos) != 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rules update <name|all> [--url URL] [--sha256 HEX]"))
		}
		target := a.Pos[0]
		if target == "all" {
			if urlOverride != "" || shaOverride != "" {
				return fail(errs.New(errs.CodeUsage, "--url/--sha256 cannot be combined with `all`"))
			}
			results, uerr := rulesx.UpdateAll(p)
			if uerr != nil {
				return nil, uerr
			}
			failed := 0
			for _, r := range results {
				if !r.OK {
					failed++
				}
			}
			val := map[string]any{"ok": failed == 0, "updated": results, "failed": failed, "total": len(results)}
			if failed > 0 {
				return &partialFailure{Value: val}, nil
			}
			return val, nil
		}
		res, uerr := rulesx.UpdateOne(p, target, urlOverride, shaOverride)
		if uerr != nil {
			msg := redact.String(uerr.Error())
			if res != nil && res.RolledBack {
				msg = "rule update failed; old rule file restored: " + msg
			}
			code := errs.CodeFetch
			if e, ok := uerr.(*errs.Error); ok {
				code = e.Code
			}
			return fail(errs.New(code, "%s", msg))
		}
		return obj(map[string]any{"result": res}), nil
	default:
		return fail(errs.New(errs.CodeUsage, "unknown rules subcommand %q", args[0]))
	}
}
