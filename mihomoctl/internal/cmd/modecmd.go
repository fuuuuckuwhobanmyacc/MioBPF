package cmd

import (
	"context"
	"os"
	"strings"
	"time"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/txn"
	"mihomoctl/internal/yamlutil"
)

// cmdMode reads or updates top-level `mode` in config/base.yaml. Updating
// validates via merge and hot-reloads a running core; a failed reload rolls
// the fragment and runtime back so on-disk state stays consistent.
func cmdMode(args []string) (any, error) {
	a, err := nest.Parse(args, "quiet")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "mode"))
	}
	if len(a.Pos) > 1 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl mode [rule|global|direct]"))
	}
	p := paths.Load()
	basePath := p.ConfigFragment("base.yaml")
	readMode := func() (string, error) {
		data, rerr := os.ReadFile(basePath)
		if rerr != nil {
			return "", errs.Wrap(errs.CodeCorrupt, rerr, "read config/base.yaml")
		}
		doc, perr := yamlutil.Parse(data)
		if perr != nil {
			return "", errs.Wrap(errs.CodeCorrupt, perr, "config/base.yaml is corrupt")
		}
		root, rterr := yamlutil.Root(doc)
		if rterr != nil {
			return "", errs.Wrap(errs.CodeCorrupt, rterr, "config/base.yaml is corrupt")
		}
		mode := strings.ToLower(strings.TrimSpace(yamlutil.ScalarValue(yamlutil.MapGet(root, "mode"))))
		if mode == "" {
			mode = "rule"
		}
		return mode, nil
	}
	if len(a.Pos) == 0 {
		mode, merr := readMode()
		if merr != nil {
			return nil, merr
		}
		running, _ := proc.IsRunning(p)
		return obj(map[string]any{"mode": mode, "source": basePath, "running": running}), nil
	}
	want := strings.ToLower(strings.TrimSpace(a.Pos[0]))
	switch want {
	case "rule", "global", "direct":
	default:
		return fail(errs.New(errs.CodeUsage, "unsupported mode %q (allowed: rule, global, direct)", a.Pos[0]))
	}
	res, err := withLock(p, func() (any, error) {
		prev, rerr := readMode()
		if rerr != nil {
			return nil, rerr
		}
		running, _ := proc.IsRunning(p)
		if prev == want {
			return obj(map[string]any{
				"mode":           want,
				"previous":       prev,
				"changed":        false,
				"validated":      true,
				"hot_reloaded":   false,
				"running":        running,
				"runtime_sha256": bSha(p),
			}), nil
		}
		data, rerr := os.ReadFile(basePath)
		if rerr != nil {
			return nil, errs.Wrap(errs.CodeCorrupt, rerr, "read config/base.yaml")
		}
		doc, perr := yamlutil.Parse(data)
		if perr != nil {
			return nil, errs.Wrap(errs.CodeCorrupt, perr, "config/base.yaml is corrupt")
		}
		root, rterr := yamlutil.Root(doc)
		if rterr != nil {
			return nil, errs.Wrap(errs.CodeCorrupt, rterr, "config/base.yaml is corrupt")
		}
		yamlutil.MapSet(root, "mode", yamlutil.StrNode(want))
		out, merr := yamlutil.Marshal(doc)
		if merr != nil {
			return nil, errs.Wrap(errs.CodeInternal, merr, "marshal config/base.yaml")
		}
		snap := txn.Capture(basePath, p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
		if werr := fsx.AtomicWriteFile(basePath, out, 0o600); werr != nil {
			return nil, errs.Wrap(errs.CodeInternal, werr, "write config/base.yaml")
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
		hotReloaded := false
		if running {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			herr := proc.Client(p).ReloadConfig(ctx, p.RuntimeConfig(), false)
			cancel()
			if herr != nil {
				restoreErr := snap.Restore()
				msg := "hot reload failed, mode change rolled back: " + redact.String(herr.Error())
				if restoreErr != nil {
					msg += " (rollback restore issue: " + restoreErr.Error() + ")"
				}
				return nil, errs.New("reload_failed", "%s", msg)
			}
			hotReloaded = true
		}
		return obj(map[string]any{
			"mode":           want,
			"previous":       prev,
			"changed":        true,
			"validated":      true,
			"hot_reloaded":   hotReloaded,
			"running":        running,
			"runtime_sha256": b.SHA256,
		}), nil
	})
	return res, err
}

func bSha(p paths.Paths) string {
	data, err := os.ReadFile(p.RuntimeConfig())
	if err != nil {
		return ""
	}
	return fsx.SHA256Bytes(data)
}
