package cmd

import (
	"context"
	"os"
	"strings"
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

	"gopkg.in/yaml.v3"
)

func cmdShared(args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl shared status | shared mode [local|shared|both] | shared sync"))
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
	case "mode":
		return cmdSharedMode(p, args[1:])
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
			runtimeIfaces := iface.StringList(runtimeShared["interface"])
			added, missingRuntime := sharedSyncDelta(declared, runtimeIfaces, det.Downstream)
			for _, n := range added {
				yamlutil.SeqAppendUnique(ifaceSeq, n)
			}
			out := obj(map[string]any{
				"changed":            false,
				"added":              added,
				"state":              state,
				"declared":           declared,
				"declared_after":     yamlutil.SeqToStr(ifaceSeq),
				"detected":           det.Downstream,
				"runtime_interfaces": runtimeIfaces,
				"missing_runtime":    missingRuntime,
				"upstream":           det.Upstream,
				"note":               "When no detected downstream interface is missing from the declared and runtime lists the runtime config is left unchanged; attached interfaces detach via mihomo's own interface monitor.",
			})
			if len(added) == 0 && len(missingRuntime) == 0 {
				return out, nil
			}
			if len(added) > 0 {
				revs, verr := store.LoadRevisions(p.RevisionsFile())
				if verr != nil {
					return nil, verr
				}
				if cerr := revs.Check("inbound.yaml", fsx.SHA256Bytes(data)); cerr != nil {
					return nil, cerr
				}
			}
			snap := txn.Capture(path, p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
			if len(added) > 0 {
				outBytes, merr := yamlutil.Marshal(doc)
				if merr != nil {
					return nil, errs.Wrap(errs.CodeInternal, merr, "marshal inbound.yaml")
				}
				if werr := fsx.AtomicWriteFile(path, outBytes, 0o600); werr != nil {
					return nil, errs.Wrap(errs.CodeInternal, werr, "write inbound.yaml")
				}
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

// sharedSyncDelta compares detected downstream interfaces against the declared
// inbound fragment list and the runtime shared.interface list. added are names
// to persist into the fragment; missingRuntime are names absent from the runtime
// config and therefore need a rebuild + hot reload even when already declared.
func sharedSyncDelta(declared, runtimeIfaces, detected []string) (added, missingRuntime []string) {
	added = []string{}
	missingRuntime = []string{}
	inDeclared := make(map[string]bool, len(declared))
	for _, n := range declared {
		inDeclared[n] = true
	}
	inRuntime := make(map[string]bool, len(runtimeIfaces))
	for _, n := range runtimeIfaces {
		inRuntime[n] = true
	}
	for _, n := range detected {
		if !inDeclared[n] {
			inDeclared[n] = true
			added = append(added, n)
		}
		if !inRuntime[n] {
			inRuntime[n] = true
			missingRuntime = append(missingRuntime, n)
		}
	}
	return added, missingRuntime
}

// cmdSharedMode reads or changes the user-facing proxy scope. The on-disk
// listener uses local/shared/hybrid; the CLI/App use local/shared/both.
func cmdSharedMode(p paths.Paths, args []string) (any, error) {
	a, err := nest.Parse(args, "quiet")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "shared mode"))
	}
	if len(a.Pos) > 1 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl shared mode [local|shared|both]"))
	}
	path := p.ConfigFragment("inbound.yaml")
	if len(a.Pos) == 0 {
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil, errs.Wrap(errs.CodeCorrupt, rerr, "read config/inbound.yaml")
		}
		raw, merr := sharedModeFromFragment(data)
		if merr != nil {
			return nil, merr
		}
		running, _ := proc.IsRunning(p)
		return obj(map[string]any{
			"data_paths": iface.DataPathsOf(raw),
			"mode":       iface.DataPathsOf(raw),
			"raw_mode":   raw,
			"source":     path,
			"running":    running,
		}), nil
	}

	wantRaw, verr := iface.RawMode(a.Pos[0])
	if verr != nil {
		return fail(errs.New(errs.CodeUsage, "%s", verr.Error()))
	}
	res, err := withLock(p, func() (any, error) {
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil, errs.Wrap(errs.CodeCorrupt, rerr, "read config/inbound.yaml")
		}
		prevRaw, merr := sharedModeFromFragment(data)
		if merr != nil {
			return nil, merr
		}
		running, _ := proc.IsRunning(p)
		if prevRaw == wantRaw {
			return obj(map[string]any{
				"data_paths":     iface.DataPathsOf(wantRaw),
				"mode":           iface.DataPathsOf(wantRaw),
				"raw_mode":       wantRaw,
				"previous":       iface.DataPathsOf(prevRaw),
				"changed":        false,
				"validated":      true,
				"hot_reloaded":   false,
				"running":        running,
				"runtime_sha256": bSha(p),
			}), nil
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
		yamlutil.MapSet(listener, "mode", yamlutil.StrNode(wantRaw))
		if wantRaw == "shared" || wantRaw == "hybrid" {
			ensureSharedDefaults(listener)
		}
		out, merr := yamlutil.Marshal(doc)
		if merr != nil {
			return nil, errs.Wrap(errs.CodeInternal, merr, "marshal config/inbound.yaml")
		}

		snap := txn.Capture(path, p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
		if werr := fsx.AtomicWriteFile(path, out, 0o600); werr != nil {
			return nil, errs.Wrap(errs.CodeInternal, werr, "write config/inbound.yaml")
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
				msg := "hot reload failed, proxy scope change rolled back: " + redact.String(herr.Error())
				if restoreErr != nil {
					msg += " (rollback restore issue: " + restoreErr.Error() + ")"
				}
				return nil, errs.New("reload_failed", "%s", msg)
			}
			hotReloaded = true
		}
		return obj(map[string]any{
			"data_paths":     iface.DataPathsOf(wantRaw),
			"mode":           iface.DataPathsOf(wantRaw),
			"raw_mode":       wantRaw,
			"previous":       iface.DataPathsOf(prevRaw),
			"changed":        true,
			"validated":      true,
			"hot_reloaded":   hotReloaded,
			"running":        running,
			"runtime_sha256": b.SHA256,
		}), nil
	})
	return res, err
}

func sharedModeFromFragment(data []byte) (string, error) {
	doc, perr := yamlutil.Parse(data)
	if perr != nil {
		return "", errs.Wrap(errs.CodeCorrupt, perr, "config/inbound.yaml is corrupt")
	}
	root, rerr := yamlutil.Root(doc)
	if rerr != nil {
		return "", errs.Wrap(errs.CodeCorrupt, rerr, "config/inbound.yaml is corrupt")
	}
	listener := yamlutil.FindListener(root, "ebpf")
	if listener == nil {
		return "", errs.New(errs.CodeNotFound, "no listeners[type=ebpf] entry in config/inbound.yaml")
	}
	raw := strings.ToLower(strings.TrimSpace(yamlutil.ScalarValue(yamlutil.MapGet(listener, "mode"))))
	if raw == "" {
		localOn := scopeEnabled(listener, "local")
		sharedOn := scopeEnabled(listener, "shared")
		switch {
		case localOn && sharedOn:
			raw = "hybrid"
		case sharedOn:
			raw = "shared"
		default:
			raw = "local"
		}
	}
	switch raw {
	case "local", "shared", "hybrid":
		return raw, nil
	default:
		return "", errs.New(errs.CodeCorrupt, "unsupported eBPF listener mode %q in config/inbound.yaml", raw)
	}
}

func scopeEnabled(listener *yaml.Node, key string) bool {
	scope := yamlutil.MapGet(listener, key)
	if scope == nil || scope.Kind != yaml.MappingNode {
		return false
	}
	for _, field := range []string{"enable", "enabled"} {
		v := strings.TrimSpace(yamlutil.ScalarValue(yamlutil.MapGet(scope, field)))
		if strings.EqualFold(v, "true") || v == "1" {
			return true
		}
	}
	return false
}

func ensureSharedDefaults(listener *yaml.Node) {
	shared := yamlutil.MapEnsure(listener, "shared")
	if yamlutil.ScalarValue(yamlutil.MapGet(shared, "data-plane")) == "" {
		yamlutil.MapSet(shared, "data-plane", yamlutil.StrNode("packet_rewrite"))
	}
	if yamlutil.ScalarValue(yamlutil.MapGet(shared, "dns-mode")) == "" {
		yamlutil.MapSet(shared, "dns-mode", yamlutil.StrNode("hijack"))
	}
	if yamlutil.ScalarValue(yamlutil.MapGet(shared, "ipv6")) == "" {
		yamlutil.MapSet(shared, "ipv6", yamlutil.BoolNode(true))
	}
	if yamlutil.ScalarValue(yamlutil.MapGet(shared, "bypass-private-address")) == "" {
		yamlutil.MapSet(shared, "bypass-private-address", yamlutil.BoolNode(true))
	}
	seq := yamlutil.SeqEnsure(shared, "interface")
	if len(seq.Content) == 0 {
		for _, n := range []string{"swlan0", "ap0", "rndis0", "ncm0", "usb0"} {
			yamlutil.SeqAppendUnique(seq, n)
		}
	}
}
