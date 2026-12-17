package cmd

import (
	"context"
	"os"
	"time"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/iface"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/store"
	"mihomoctl/internal/txn"
	"mihomoctl/internal/yamlutil"
)

func cmdShared(args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl shared status | shared sync"))
	}
	p := paths.Load()
	switch args[0] {
	case "status":
		if _, err := nest.Parse(args[1:], "quiet"); err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "shared status"))
		}
		cfg, lerr := configx.LoadRuntimeMap(p)
		if lerr != nil {
			return nil, errs.New(errs.CodeNotFound, "runtime/config.yaml missing; run `mihomoctl merge` first")
		}
		out := sharedStatusFromMap(cfg)
		return obj(map[string]any{"shared": out}), nil
	case "sync":
		if _, err := nest.Parse(args[1:], "quiet"); err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "shared sync"))
		}
		res, err := withLock(p, func() (any, error) {
			cfg, lerr := configx.LoadRuntimeMap(p)
			if lerr != nil {
				return nil, errs.New(errs.CodeNotFound, "runtime/config.yaml missing; run `mihomoctl merge` first")
			}
			mode, runtimeShared, _ := iface.ModeOf(cfg)
			if mode != "shared" && mode != "hybrid" {
				return obj(map[string]any{"changed": false, "state": "disabled", "mode": mode}), nil
			}
			det := iface.Detect()
			if !det.Supported {
				return nil, errs.New(errs.CodeUnsupported, "interface detection is only available on Linux/Android")
			}
			state := "pending"
			if len(det.Downstream) > 0 {
				state = "active"
			}
			// Read the fragment and ensure every detected downstream interface is declared.
			path := p.ConfigFragment("inbound.yaml")
			data, rerr := os.ReadFile(path)
			if rerr != nil {
				return nil, errs.Wrap(errs.CodeCorrupt, rerr, "read config/inbound.yaml")
			}
			doc, perr := yamlutil.Parse(data)
			if perr != nil {
				return nil, errs.Wrap(errs.CodeCorrupt, perr, "config/inbound.yaml is corrupt")
			}
			root, rterr := yamlutil.Root(doc)
			if rterr != nil {
				return nil, errs.Wrap(errs.CodeCorrupt, rterr, "config/inbound.yaml is corrupt")
			}
			listener := yamlutil.FindListener(root, "ebpf")
			if listener == nil {
				return nil, errs.New(errs.CodeNotFound, "no listeners[type=ebpf] entry in config/inbound.yaml")
			}
			sharedNode := yamlutil.MapEnsure(listener, "shared")
			ifaceSeq := yamlutil.SeqEnsure(sharedNode, "interface")
			declared := yamlutil.SeqToStr(ifaceSeq)
			added := []string{}
			for _, n := range det.Downstream {
				if yamlutil.SeqAppendUnique(ifaceSeq, n) {
					added = append(added, n)
				}
			}
			runtimeIfaces := iface.StringList(runtimeShared["interface"])
			out := obj(map[string]any{
				"changed":            false,
				"added":              []string{},
				"state":              state,
				"declared":           declared,
				"declared_after":     yamlutil.SeqToStr(ifaceSeq),
				"detected":           det.Downstream,
				"runtime_interfaces": runtimeIfaces,
				"upstream":           det.Upstream,
				"note":               "When no downstream interface is detected the runtime config is left unchanged; attached interfaces detach via mihomo's own interface monitor.",
			})
			if len(added) == 0 {
				return out, nil
			}
			revs, verr := store.LoadRevisions(p.RevisionsFile())
			if verr != nil {
				return nil, verr
			}
			if cerr := revs.Check("inbound.yaml", fsx.SHA256Bytes(data)); cerr != nil {
				return nil, cerr
			}
			snap := txn.Capture(path, p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
			outBytes, merr := yamlutil.Marshal(doc)
			if merr != nil {
				return nil, errs.Wrap(errs.CodeInternal, merr, "marshal inbound.yaml")
			}
			if werr := fsx.AtomicWriteFile(path, outBytes, 0o600); werr != nil {
				return nil, errs.Wrap(errs.CodeInternal, werr, "write inbound.yaml")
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
			out["changed"] = true
			out["added"] = added
			out["runtime_sha256"] = b.SHA256
			out["hot_reloaded"] = false
			if running, _ := proc.IsRunning(p); running {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				herr := proc.Client(p).ReloadConfig(ctx, p.RuntimeConfig(), false)
				cancel()
				if herr != nil {
					out["hot_reload_error"] = redact.String(herr.Error())
				} else {
					out["hot_reloaded"] = true
				}
			}
			return out, nil
		})
		return res, err
	default:
		return fail(errs.New(errs.CodeUsage, "unknown shared subcommand %q", args[0]))
	}
}
