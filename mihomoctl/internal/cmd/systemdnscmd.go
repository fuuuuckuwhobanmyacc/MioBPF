package cmd

import (
	"context"
	"os"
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
	statePath := p.SystemDNSPolicyState()
	old, exists, loadErr := androidnet.LoadPolicyState(statePath)
	if loadErr != nil {
		exists = false
	}
	if !ok {
		if !exists {
			return obj(map[string]any{"changed": false, "skipped": "no_mobile_dns"}), nil
		}
		// The only remaining mobile PDN is extra: ims, whose DNS was proven
		// unreachable on iQOO. Remove the injected policy so queries fall back
		// to the normal nameserver instead of stalling on a dead DNS server.
		return applySystemDNSState(p, androidnet.PolicyState{}, true)
	}
	if exists && old.SameSelection(next) {
		running, _ := proc.IsRunning(p)
		return systemDNSResult(next, false, running, false), nil
	}
	return applySystemDNSState(p, next, false)
}

func applySystemDNSState(p paths.Paths, next androidnet.PolicyState, clear bool) (any, error) {
	statePath := p.SystemDNSPolicyState()
	snapTx := txn.Capture(statePath, p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
	if clear {
		if err := os.Remove(statePath); err != nil && !os.IsNotExist(err) {
			return nil, errs.Wrap(errs.CodeInternal, err, "clear system DNS policy state")
		}
	} else {
		if err := androidnet.SavePolicyState(statePath, next); err != nil {
			return nil, errs.Wrap(errs.CodeInternal, err, "write system DNS policy state")
		}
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
	if clear {
		return obj(map[string]any{
			"changed":        true,
			"cleared":        true,
			"skipped":        "no_mobile_dns",
			"policy":         androidnet.ThreeGPPDomainPolicy,
			"running":        running,
			"hot_reloaded":   hotReloaded,
			"runtime_sha256": b.SHA256,
		}), nil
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
