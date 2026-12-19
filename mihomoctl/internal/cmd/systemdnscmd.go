package cmd

import (
	"context"
	"time"

	"mihomoctl/internal/androidnet"
	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/txn"
)

func cmdSystemDNS(args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl system-dns sync | status"))
	}
	p := paths.Load()
	switch args[0] {
	case "status":
		if _, err := nest.Parse(args[1:], "quiet"); err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "system-dns status"))
		}
		state, exists, err := androidnet.LoadPolicyState(p.SystemDNSPolicyState())
		if err != nil {
			return obj(map[string]any{"state_path": p.SystemDNSPolicyState(), "present": exists, "usable": false, "error": redact.String(err.Error())}), nil
		}
		running, _ := proc.IsRunning(p)
		return obj(map[string]any{"state_path": p.SystemDNSPolicyState(), "present": exists, "usable": state.Usable(), "state": state, "running": running}), nil
	case "sync":
		if _, err := nest.Parse(args[1:], "quiet"); err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "system-dns sync"))
		}
		res, err := withLock(p, func() (any, error) { return syncSystemDNS(p) })
		return res, err
	default:
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl system-dns sync | status"))
	}
}

func syncSystemDNS(p paths.Paths) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	snap, err := androidnet.ReadConnectivity(ctx)
	if err != nil {
		return obj(map[string]any{"changed": false, "skipped": "dumpsys_failed", "error": redact.String(err.Error())}), nil
	}
	next, ok := androidnet.SelectPolicy(snap)
	if !ok {
		return obj(map[string]any{"changed": false, "skipped": "no_mobile_dns"}), nil
	}
	statePath := p.SystemDNSPolicyState()
	old, exists, loadErr := androidnet.LoadPolicyState(statePath)
	if loadErr != nil {
		exists = false
	}
	if exists && old.SameSelection(next) {
		running, _ := proc.IsRunning(p)
		return systemDNSResult(next, false, running, false), nil
	}

	snapTx := txn.Capture(statePath, p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
	if err := androidnet.SavePolicyState(statePath, next); err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "write system DNS policy state")
	}
	b, err := configx.Build(p)
	if err != nil {
		_ = snapTx.Restore()
		return nil, err
	}
	if _, err := configx.PersistProxyDefaultSelected(p, b.DefaultSelected); err != nil {
		_ = snapTx.Restore()
		return nil, errs.Wrap(errs.CodeInternal, err, "persist PROXY default-selected")
	}
	if err := configx.Commit(p, b); err != nil {
		_ = snapTx.Restore()
		return nil, err
	}
	hotReloaded := false
	running, _ := proc.IsRunning(p)
	if running {
		reloadCtx, reloadCancel := context.WithTimeout(context.Background(), 15*time.Second)
		reloadErr := proc.Client(p).ReloadConfig(reloadCtx, p.RuntimeConfig(), false)
		reloadCancel()
		if reloadErr != nil {
			_ = snapTx.Restore()
			return nil, errs.New("reload_failed", "system DNS hot reload failed (rolled back): %s", redact.String(reloadErr.Error()))
		}
		hotReloaded = true
	}
	out := systemDNSResult(next, true, running, hotReloaded)
	out["runtime_sha256"] = b.SHA256
	return out, nil
}

func systemDNSResult(s androidnet.PolicyState, changed, running, hotReloaded bool) map[string]any {
	return obj(map[string]any{
		"changed":      changed,
		"running":      running,
		"hot_reloaded": hotReloaded,
		"source":       s.Source,
		"network_id":   s.NetworkID,
		"interface":    s.Interface,
		"nameservers":  s.Nameservers,
		"policy":       androidnet.ThreeGPPDomainPolicy,
	})
}
