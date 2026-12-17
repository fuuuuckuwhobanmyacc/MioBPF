package cmd

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"mihomoctl/internal/apppolicy"
	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/store"
	"mihomoctl/internal/txn"
)

func parsePolicyKey(key string) (int, string, error) {
	i := strings.Index(key, ":")
	if i <= 0 || i == len(key)-1 {
		return 0, "", errs.New(errs.CodeUsage, "key must be <user-id>:<package>, got %q", key)
	}
	uid, err := strconv.Atoi(key[:i])
	if err != nil {
		return 0, "", errs.New(errs.CodeUsage, "user id must be an integer in %q", key)
	}
	pkg := key[i+1:]
	if err := apppolicy.ValidateKey(uid, pkg); err != nil {
		return 0, "", errs.New(errs.CodeUsage, "%s", err.Error())
	}
	return uid, pkg, nil
}

func policyFileText(p paths.Paths) (string, error) {
	data, err := os.ReadFile(p.ConfigFragment("app-policy.conf"))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", errs.Wrap(errs.CodeInternal, err, "read app-policy.conf")
	}
	return string(data), nil
}

func applyPolicyText(p paths.Paths, newText string, force bool) (map[string]any, error) {
	path := p.ConfigFragment("app-policy.conf")
	oldData, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, errs.Wrap(errs.CodeInternal, err, "read app-policy.conf")
	}
	if _, perr := apppolicy.Parse(newText); perr != nil {
		return nil, errs.Wrap(errs.CodeValidate, perr, "invalid app-policy.conf")
	}
	res, err := withLock(p, func() (any, error) {
		if !force {
			revs, rerr := store.LoadRevisions(p.RevisionsFile())
			if rerr != nil {
				return nil, rerr
			}
			if oldData != nil {
				if cerr := revs.Check("app-policy.conf", fsx.SHA256Bytes(oldData)); cerr != nil {
					return nil, cerr
				}
			}
		}
		snap := txn.Capture(path, p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
		if werr := fsx.AtomicWriteFile(path, []byte(newText), 0o600); werr != nil {
			return nil, errs.Wrap(errs.CodeInternal, werr, "write app-policy.conf")
		}
		b, berr := configx.Build(p)
		if berr != nil {
			snap.Restore()
			return nil, berr
		}
		if cerr := configx.Commit(p, b); cerr != nil {
			snap.Restore()
			return nil, cerr
		}
		out := obj(map[string]any{
			"app_policy":     b.AppPolicy,
			"runtime_sha256": b.SHA256,
			"warnings":       b.Warnings,
			"hot_reloaded":   false,
		})
		if running, _ := proc.IsRunning(p); running {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			rerr := proc.Client(p).ReloadConfig(ctx, p.RuntimeConfig(), false)
			cancel()
			if rerr != nil {
				out["hot_reload_error"] = redact.String(rerr.Error())
			} else {
				out["hot_reloaded"] = true
			}
		}
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	m, _ := res.(map[string]any)
	return m, nil
}

func cmdApps(args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl apps list | apps set <user-id>:<package> <proxy|bypass> | apps remove <user-id>:<package> | apps sync"))
	}
	p := paths.Load()
	path := p.ConfigFragment("app-policy.conf")
	switch args[0] {
	case "list":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "apps list"))
		}
		if len(a.Pos) != 0 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl apps list"))
		}
		pol, perr := apppolicy.ParseFile(path)
		if perr != nil {
			return nil, errs.Wrap(errs.CodeValidate, perr, "invalid app-policy.conf")
		}
		res := apppolicy.Resolve(pol)
		return obj(map[string]any{
			"policy_file": path,
			"mode":        res.Mode,
			"entries":     res.Entries,
			"include_uid": res.IncludeUID,
			"exclude_uid": res.ExcludeUID,
			"unresolved":  res.Unresolved,
			"warnings":    res.Warnings,
			"note":        "Any `proxy` entry switches local interception to whitelist mode; `bypass` entries are always excluded. UIDs are resolved per Android user (userId*100000 + appId).",
		}), nil
	case "set":
		a, err := nest.Parse(args[1:], "force")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "apps set"))
		}
		if len(a.Pos) != 2 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl apps set <user-id>:<package> <proxy|bypass> [--force]"))
		}
		uid, pkg, kerr := parsePolicyKey(a.Pos[0])
		if kerr != nil {
			return nil, kerr
		}
		mode, merr := apppolicy.NormalizeMode(a.Pos[1])
		if merr != nil {
			return fail(errs.New(errs.CodeUsage, "%v", merr))
		}
		text, terr := policyFileText(p)
		if terr != nil {
			return nil, terr
		}
		pol, perr := apppolicy.Parse(text)
		if perr != nil {
			return nil, errs.Wrap(errs.CodeValidate, perr, "existing app-policy.conf is invalid; fix it first")
		}
		lines := strings.Split(strings.TrimRight(text, "\r\n"), "\n")
		if strings.TrimSpace(text) == "" {
			lines = nil
		}
		replaced := false
		key := a.Pos[0]
		for _, e := range pol.Entries {
			if e.UserID == uid && e.Package == pkg {
				idx := e.Line - 1
				if idx >= 0 && idx < len(lines) {
					comment := ""
					if ci := strings.Index(lines[idx], "#"); ci >= 0 {
						comment = " " + strings.TrimSpace(lines[idx][ci:])
					}
					lines[idx] = key + " " + mode + comment
					replaced = true
				}
			}
		}
		if !replaced {
			lines = append(lines, key+" "+mode)
		}
		newText := strings.Join(lines, "\n") + "\n"
		out, aerr := applyPolicyText(p, newText, a.Has("force"))
		if aerr != nil {
			return nil, aerr
		}
		out["changed"] = map[string]any{"user_id": uid, "package": pkg, "mode": mode, "replaced": replaced}
		return out, nil
	case "remove":
		a, err := nest.Parse(args[1:], "force")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "apps remove"))
		}
		if len(a.Pos) != 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl apps remove <user-id>:<package> [--force]"))
		}
		uid, pkg, kerr := parsePolicyKey(a.Pos[0])
		if kerr != nil {
			return nil, kerr
		}
		text, terr := policyFileText(p)
		if terr != nil {
			return nil, terr
		}
		pol, perr := apppolicy.Parse(text)
		if perr != nil {
			return nil, errs.Wrap(errs.CodeValidate, perr, "existing app-policy.conf is invalid")
		}
		lines := strings.Split(strings.TrimRight(text, "\r\n"), "\n")
		lineIdx := -1
		for _, e := range pol.Entries {
			if e.UserID == uid && e.Package == pkg {
				lineIdx = e.Line - 1
			}
		}
		if lineIdx < 0 || lineIdx >= len(lines) {
			return fail(errs.New(errs.CodeNotFound, "entry %d:%s not found in app-policy.conf", uid, pkg))
		}
		lines = append(lines[:lineIdx], lines[lineIdx+1:]...)
		newText := strings.Join(lines, "\n")
		if strings.TrimSpace(newText) != "" {
			newText += "\n"
		}
		out, aerr := applyPolicyText(p, newText, a.Has("force"))
		if aerr != nil {
			return nil, aerr
		}
		out["removed"] = map[string]any{"user_id": uid, "package": pkg}
		return out, nil
	case "sync":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "apps sync"))
		}
		if len(a.Pos) != 0 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl apps sync"))
		}
		text, terr := policyFileText(p)
		if terr != nil {
			return nil, terr
		}
		res, aerr := applyPolicyText(p, text, true)
		if aerr != nil {
			return nil, aerr
		}
		res["synced"] = true
		return res, nil
	default:
		return fail(errs.New(errs.CodeUsage, "unknown apps subcommand %q", args[0]))
	}
}
