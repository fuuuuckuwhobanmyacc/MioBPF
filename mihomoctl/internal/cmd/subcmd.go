package cmd

import (
	"errors"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/subx"
)

func parseBoolFlag(v string) (bool, error) {
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return false, errs.New(errs.CodeUsage, "invalid boolean flag value %q", v)
	}
	return b, nil
}

// parseHeadersFlags reads optional custom headers from the caller-provided
// stdin reader or a 0600 file. Header values never appear as command-line
// arguments. stdin is explicit (not os.Stdin) so concurrent daemon requests
// cannot read each other's payload. --headers-file stays CLI-only and is
// rejected by the daemon exec allowlist.
func parseHeadersFlags(a *nest.Args, stdin io.Reader) (map[string]string, bool, error) {
	clear := a.Has("clear-headers")
	stdinUsed := a.Has("headers-stdin")
	filePath, fileUsed := a.Lookup("headers-file")
	if stdinUsed && fileUsed {
		return nil, false, errs.New(errs.CodeUsage, "use only one of --headers-stdin and --headers-file")
	}
	if clear && (stdinUsed || fileUsed) {
		return nil, false, errs.New(errs.CodeUsage, "--clear-headers cannot be combined with a headers source")
	}
	if clear {
		return nil, true, nil
	}
	var content []byte
	var err error
	if stdinUsed {
		if stdin == nil {
			return nil, false, errs.New(errs.CodeUsage, "--headers-stdin requires stdin input")
		}
		content, err = io.ReadAll(io.LimitReader(stdin, 256<<10))
		if err != nil {
			return nil, false, errs.Wrap(errs.CodeUsage, err, "read headers from stdin")
		}
	} else if fileUsed {
		if strings.TrimSpace(filePath) == "" {
			return nil, false, errs.New(errs.CodeUsage, "--headers-file requires a path")
		}
		st, serr := os.Stat(filePath)
		if serr != nil || st.IsDir() {
			return nil, false, errs.New(errs.CodeUsage, "headers file not readable: %s", filePath)
		}
		if runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
			return nil, false, errs.New(errs.CodeUsage, "headers file must have 0600 permissions (got %o)", st.Mode().Perm())
		}
		if st.Size() > 256<<10 {
			return nil, false, errs.New(errs.CodeUsage, "headers file is too large")
		}
		content, err = os.ReadFile(filePath)
		if err != nil {
			return nil, false, errs.Wrap(errs.CodeUsage, err, "read headers file")
		}
	} else {
		return nil, false, nil
	}
	headers, err := subx.ParseHeadersInput(content)
	if err != nil {
		return nil, false, err
	}
	return headers, true, nil
}

func cliErrorCode(err error) string {
	var ee *errs.Error
	if errors.As(err, &ee) {
		return ee.Code
	}
	return errs.CodeFetch
}

// subEditorView is the private local-editor view returned only by `sub get`.
// sub list and add/edit responses stay redacted and never include header values.
type subEditorView struct {
	*subx.Sub
	Headers map[string]string `json:"headers,omitempty"`
}

func cmdSub(args []string, stdin io.Reader) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl sub list|get|add|edit|update|remove|current ..."))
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
	case "get":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "sub get"))
		}
		if len(a.Pos) != 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl sub get <name>"))
		}
		sub, gerr := subx.Get(p, a.Pos[0])
		if gerr != nil {
			return nil, gerr
		}
		headers, herr := subx.HeadersForEdit(p, a.Pos[0])
		if herr != nil {
			return nil, herr
		}
		return obj(map[string]any{"subscription": subEditorView{Sub: sub, Headers: headers}}), nil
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
		return obj(map[string]any{"current": res.Current, "count": res.Count, "names": res.Names}), nil
	case "add":
		boolFlags := []string{"auto-update", "headers-stdin", "clear-headers", "quiet"}
		a, err := nest.Parse(args[1:], boolFlags...)
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "sub add"))
		}
		usage := "usage: mihomoctl sub add [--url <url>] [--name <name>] [--update-mode auto|direct|proxy] [--auto-update[=false]] [--update-interval-hours 1..720] [--filter RE] [--exclude-filter RE] [--headers-file PATH|--headers-stdin] | sub add <name> <url|local-path>"
		if _, hdr := a.Lookup("header"); hdr {
			return fail(errs.New(errs.CodeUsage, "--header is removed because header values must not appear in command-line arguments; use --headers-file (0600) or --headers-stdin"))
		}
		var name, src string
		if u, ok := a.Lookup("url"); ok {
			src = u
			name = a.Get("name", "")
			if len(a.Pos) == 1 && name == "" {
				name = a.Pos[0]
			} else if len(a.Pos) != 0 {
				return fail(errs.New(errs.CodeUsage, "%s", usage))
			}
		} else {
			if len(a.Pos) != 2 {
				return fail(errs.New(errs.CodeUsage, "%s", usage))
			}
			name, src = a.Pos[0], a.Pos[1]
			if name == "-" {
				name = ""
			}
		}
		mode := a.Get("update-mode", subx.UpdateModeAuto)
		if _, merr := subx.NormalizeUpdateMode(mode); merr != nil {
			return nil, merr
		}
		autoUpdate := false
		autoSet := false
		if v, ok := a.Lookup("auto-update"); ok {
			autoUpdate, err = parseBoolFlag(v)
			if err != nil {
				return nil, err
			}
			autoSet = true
		}
		interval := subx.DefaultUpdateIntervalHours
		if v, ok := a.Lookup("update-interval-hours"); ok {
			n, perr := strconv.Atoi(v)
			if perr != nil {
				return fail(errs.New(errs.CodeUsage, "--update-interval-hours must be an integer in 1..720"))
			}
			interval = n
		} else if v, ok := a.Lookup("interval"); ok {
			n, perr := strconv.Atoi(v)
			if perr != nil || n < 0 || n > subx.MaxUpdateIntervalHours {
				return fail(errs.New(errs.CodeUsage, "--interval is a legacy alias for 1..720 hours"))
			}
			if n == 0 {
				autoUpdate = false
			} else {
				interval = n
				if !autoSet {
					autoUpdate = true
				}
			}
		}
		if ierr := subx.ValidateUpdateIntervalHours(interval); ierr != nil {
			return nil, ierr
		}
		headers, headersSet, herr := parseHeadersFlags(a, stdin)
		if herr != nil {
			return nil, herr
		}
		opts := subx.AddOptions{
			UpdateMode: mode, AutoUpdate: autoUpdate, UpdateIntervalHours: interval,
			Filter: a.Get("filter", ""), ExcludeFilter: a.Get("exclude-filter", ""),
			SourceType: a.Get("source-type", ""), HeadersSet: headersSet, Headers: headers,
		}
		sub, build, op, aerr := subx.Add(p, name, src, opts)
		if aerr != nil {
			return nil, aerr
		}
		autoNamed := strings.TrimSpace(name) == ""
		return obj(map[string]any{
			"subscription":   sub,
			"auto_named":     autoNamed,
			"hot_reloaded":   op.HotReloaded,
			"restarted":      op.Restarted,
			"warnings":       op.Warnings,
			"runtime_sha256": build.SHA256,
			"nodes_index":    p.NodesIndex(),
		}), nil
	case "edit":
		boolFlags := []string{"auto-update", "headers-stdin", "clear-headers", "quiet"}
		a, err := nest.Parse(args[1:], boolFlags...)
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "sub edit"))
		}
		if len(a.Pos) != 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl sub edit <name> [--name NEW] [--url URL] [--update-mode auto|direct|proxy] ..."))
		}
		if _, hdr := a.Lookup("header"); hdr {
			return fail(errs.New(errs.CodeUsage, "--header is removed; use --headers-file (0600) or --headers-stdin"))
		}
		opts := subx.EditOptions{}
		if v, ok := a.Lookup("name"); ok {
			opts.NewName = strings.TrimSpace(v)
		}
		if v, ok := a.Lookup("url"); ok {
			s := strings.TrimSpace(v)
			opts.URL = &s
		}
		if v, ok := a.Lookup("source-type"); ok {
			opts.SourceType = &v
		}
		if v, ok := a.Lookup("update-mode"); ok {
			mode, merr := subx.NormalizeUpdateMode(v)
			if merr != nil {
				return nil, merr
			}
			opts.UpdateMode = &mode
		}
		if v, ok := a.Lookup("auto-update"); ok {
			b, berr := parseBoolFlag(v)
			if berr != nil {
				return nil, berr
			}
			opts.AutoUpdate = &b
		}
		if v, ok := a.Lookup("update-interval-hours"); ok {
			n, perr := strconv.Atoi(v)
			if perr != nil {
				return nil, errs.New(errs.CodeUsage, "--update-interval-hours must be an integer in 1..720")
			}
			opts.UpdateIntervalHours = &n
		} else if v, ok := a.Lookup("interval"); ok {
			n, perr := strconv.Atoi(v)
			if perr != nil || n < 1 || n > subx.MaxUpdateIntervalHours {
				return nil, errs.New(errs.CodeUsage, "--interval is a legacy alias for 1..720 hours")
			}
			opts.UpdateIntervalHours = &n
		}
		if v, ok := a.Lookup("filter"); ok {
			opts.Filter = &v
		}
		if v, ok := a.Lookup("exclude-filter"); ok {
			opts.ExcludeFilter = &v
		}
		headers, headersSet, herr := parseHeadersFlags(a, stdin)
		if herr != nil {
			return nil, herr
		}
		opts.HeadersSet, opts.Headers = headersSet, headers
		sub, op, eerr := subx.Edit(p, a.Pos[0], opts)
		if eerr != nil {
			return nil, eerr
		}
		return obj(map[string]any{
			"subscription": sub,
			"name":         op.Name,
			"hot_reloaded": op.HotReloaded,
			"restarted":    op.Restarted,
			"warnings":     op.Warnings,
		}), nil
	case "update":
		a, err := nest.Parse(args[1:], "quiet", "if-due")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "sub update"))
		}
		if a.Has("if-due") {
			if len(a.Pos) != 0 || a.Get("mode", "") != "" {
				return fail(errs.New(errs.CodeUsage, "usage: mihomoctl sub update --if-due (cannot be combined with a target or --mode)"))
			}
			out, derr := subx.UpdateDue(p)
			if derr != nil {
				return nil, derr
			}
			return out, nil
		}
		if len(a.Pos) != 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl sub update <name|all> [--mode auto|direct|proxy] | sub update --if-due"))
		}
		mode := strings.TrimSpace(a.Get("mode", ""))
		if mode != "" {
			if _, merr := subx.NormalizeUpdateMode(mode); merr != nil {
				return nil, merr
			}
		}
		target := a.Pos[0]
		if target == "all" {
			results, uerr := subx.UpdateAll(p, mode)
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
		res, uerr := subx.UpdateOne(p, target, mode)
		if uerr != nil {
			msg := redact.String(uerr.Error())
			if res != nil && res.RolledBack {
				msg = "update failed and rolled back to previous files: " + msg
			}
			return fail(errs.New(cliErrorCode(uerr), "%s", msg))
		}
		return obj(map[string]any{"result": res}), nil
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
		return obj(map[string]any{"removed": op.Name, "hot_reloaded": op.HotReloaded, "restarted": op.Restarted, "warnings": op.Warnings}), nil
	default:
		return fail(errs.New(errs.CodeUsage, "unknown sub subcommand %q", args[0]))
	}
}

var _ = time.Second
