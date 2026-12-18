package cmd

import (
	"fmt"
	"strconv"
	"strings"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/subx"
)

func parseHeaderFlags(headers []string) (map[string]string, error) {
	if len(headers) == 0 {
		return nil, nil
	}
	out := map[string]string{}
	for _, h := range headers {
		i := strings.Index(h, ":")
		if i <= 0 {
			return nil, errs.New(errs.CodeUsage, "invalid --header %q (expected 'Name: Value')", h)
		}
		k := strings.TrimSpace(h[:i])
		v := strings.TrimSpace(h[i+1:])
		if k == "" {
			return nil, errs.New(errs.CodeUsage, "invalid --header: empty header name")
		}
		if strings.ContainsAny(k, "\r\n") || strings.ContainsAny(v, "\r\n") {
			return nil, errs.New(errs.CodeUsage, "invalid --header: header contains newline")
		}
		out[k] = v
	}
	return out, nil
}

func cmdSub(args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl sub list|add|remove|use|enable|update ..."))
	}
	p := paths.Load()
	switch args[0] {
	case "list":
		if _, err := nest.Parse(args[1:], "quiet"); err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "sub list"))
		}
		subs, err := subx.List(p)
		if err != nil {
			return nil, err
		}
		return obj(map[string]any{"subscriptions": subs, "count": len(subs)}), nil
	case "current":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "sub current"))
		}
		if len(a.Pos) != 0 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl sub current [--node <live-selected-node>]"))
		}
		res, cerr := subx.Current(p, a.Get("node", ""))
		if cerr != nil {
			return nil, cerr
		}
		return obj(map[string]any{
			"current":       res.Current,
			"enabled_count": res.EnabledCount,
			"enabled_names": res.EnabledNames,
		}), nil
	case "add":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "sub add"))
		}
		usage := "usage: mihomoctl sub add [--url <url>] [--name <name>] [--interval hours] [--header 'Name: Value']... | sub add <name> <url|local-path>"
		var name, src string
		autoNamed := false
		if u := a.Get("url", ""); u != "" {
			src = u
			name = a.Get("name", "")
			if len(a.Pos) == 1 && name == "" {
				name = a.Pos[0]
			} else if len(a.Pos) != 0 {
				return fail(errs.New(errs.CodeUsage, usage))
			}
		} else {
			if len(a.Pos) != 2 {
				return fail(errs.New(errs.CodeUsage, usage))
			}
			name, src = a.Pos[0], a.Pos[1]
			if name == "-" {
				name = ""
			}
		}
		if strings.TrimSpace(name) == "" {
			autoNamed = true
			name = ""
		}
		interval := 0
		if v := a.Get("interval", ""); v != "" {
			n, perr := strconv.Atoi(v)
			if perr != nil || n < 0 || n > 168*30 {
				return fail(errs.New(errs.CodeUsage, "--interval must be a non-negative integer number of hours"))
			}
			interval = n
		}
		headers, herr := parseHeaderFlags(a.All("header"))
		if herr != nil {
			return nil, herr
		}
		sub, build, op, aerr := subx.Add(p, name, src, subx.AddOptions{IntervalHours: interval, Headers: headers})
		if aerr != nil {
			return nil, aerr
		}
		return obj(map[string]any{
			"subscription":   sub,
			"auto_named":     autoNamed,
			"hot_reloaded":   op.HotReloaded,
			"warnings":       op.Warnings,
			"runtime_sha256": build.SHA256,
			"nodes_index":    p.NodesIndex(),
		}), nil
	case "remove":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "sub remove"))
		}
		if len(a.Pos) != 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl sub remove <name>"))
		}
		op, rerr := subx.Remove(p, a.Pos[0])
		if rerr != nil {
			return nil, rerr
		}
		return obj(map[string]any{"removed": op.Name, "hot_reloaded": op.HotReloaded, "warnings": op.Warnings}), nil
	case "enable":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "sub enable"))
		}
		if len(a.Pos) != 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl sub enable <name>"))
		}
		op, eerr := subx.Use(p, a.Pos[0])
		if eerr != nil {
			return nil, eerr
		}
		return obj(map[string]any{
			"name":         op.Name,
			"enabled":      true,
			"hot_reloaded": op.HotReloaded,
			"restarted":    op.Restarted,
			"warnings":     op.Warnings,
		}), nil
	case "use":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "sub use"))
		}
		if len(a.Pos) != 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl sub use <name>"))
		}
		op, uerr := subx.Use(p, a.Pos[0])
		if uerr != nil {
			return nil, uerr
		}
		return obj(map[string]any{
			"name":         op.Name,
			"enabled":      true,
			"hot_reloaded": op.HotReloaded,
			"restarted":    op.Restarted,
			"warnings":     op.Warnings,
		}), nil
	case "update":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "sub update"))
		}
		if len(a.Pos) != 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl sub update <name|all>"))
		}
		target := a.Pos[0]
		if target == "all" {
			results, uerr := subx.UpdateAll(p)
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
		res, uerr := subx.UpdateOne(p, target)
		if uerr != nil {
			msg := redact.String(uerr.Error())
			if res != nil && res.RolledBack {
				msg = "update failed and rolled back to previous files: " + msg
			}
			code := errs.CodeFetch
			if e, ok := uerr.(*errs.Error); ok {
				code = e.Code
			}
			return fail(errs.New(code, "%s", msg))
		}
		return obj(map[string]any{"result": res}), nil
	default:
		return fail(errs.New(errs.CodeUsage, "unknown sub subcommand %q", args[0]))
	}
}

var _ = fmt.Sprint
