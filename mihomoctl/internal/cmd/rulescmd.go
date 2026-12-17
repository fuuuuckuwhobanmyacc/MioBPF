package cmd

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/rulesx"
)

func cmdRules(args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rules update <name|all> [--url URL] [--sha256 HEX] | rules list"))
	}
	p := paths.Load()
	switch args[0] {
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
		if matches, gerr := filepath.Glob(filepath.Join(p.RulesDir(), "*.mrs")); gerr == nil {
			sort.Strings(matches)
			for _, f := range matches {
				st, serr := os.Stat(f)
				if serr != nil {
					continue
				}
				item := map[string]any{"name": strings.TrimSuffix(filepath.Base(f), ".mrs"), "path": f, "size": st.Size()}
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
		return obj(map[string]any{"sources": srcOut, "files": fileOut}), nil
	case "update":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "rules update"))
		}
		if len(a.Pos) != 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl rules update <name|all> [--url URL] [--sha256 HEX]"))
		}
		target := a.Pos[0]
		urlOverride := a.Get("url", "")
		shaOverride := a.Get("sha256", "")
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
				msg = "rule hot reload failed; old rule file restored: " + msg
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
