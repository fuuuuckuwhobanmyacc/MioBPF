package cmd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/diagnosex"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/iface"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/nodesx"
	"mihomoctl/internal/oplusgms"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/probex"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
)

const defaultTestURL = "https://www.gstatic.com/generate_204"

func cmdProbe(args []string) (any, error) {
	if _, err := nest.Parse(args, "quiet"); err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "probe"))
	}
	r := probex.Probe()
	return obj(map[string]any{"result": r, "oplus_gms": oplusgms.DefaultConfig().Status()}), nil
}

func cmdDiagnose(args []string) (any, error) {
	a, err := nest.Parse(args, "quiet")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "diagnose"))
	}
	p := paths.Load()
	b := diagnosex.Build(p)
	// Task #023: the low-AID snapshot (platform AIDs <10000 that exist on the
	// device) is written next to the bundle. A snapshot failure never blocks
	// the diagnose main flow: it degrades to a visible error reference in both
	// the bundle and the command output.
	snap := diagnosex.BuildLowAID()
	ref := &diagnosex.LowAIDSnapshotRef{Status: "ok"}
	if snapPath, serr := diagnosex.WriteLowAID(p, snap); serr != nil {
		ref.Status = "error"
		ref.Error = redact.String(serr.Error())
	} else {
		ref.Path = snapPath
	}
	b.LowAID = ref
	path, data, werr := diagnosex.Write(p, b, a.Get("out", ""))
	if werr != nil {
		return nil, werr
	}
	return obj(map[string]any{
		"bundle_path":      path,
		"low_aid_snapshot": ref,
		"bytes":            len(data),
		"files":            len(b.Files),
		"redacted":         true,
		"note":             b.RedactionNote,
	}), nil
}

func cmdCleanup(args []string) (any, error) {
	if _, err := nest.Parse(args, "quiet"); err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "cleanup"))
	}
	p := paths.Load()
	if running, pid := proc.IsRunning(p); running {
		return fail(errs.New("core_running", "core is still running (pid %d); stop it before cleanup", pid))
	}
	out := obj(map[string]any{"supported": false, "tc_cleaned": []string{}, "tc_failures": []map[string]string{}, "pins_removed": []string{}, "note": ""})
	if runtime.GOOS != "linux" && runtime.GOOS != "android" {
		out["note"] = "TC/BPF cleanup is only applicable on Linux/Android"
		return out, nil
	}
	out["supported"] = true
	ifaces := []string{}
	seen := map[string]bool{}
	if cfg, cerr := configx.LoadRuntimeMap(p); cerr == nil {
		mode, shared, _ := iface.ModeOf(cfg)
		if mode == "shared" || mode == "hybrid" {
			for _, ifc := range iface.StringList(shared["interface"]) {
				if !seen[ifc] {
					seen[ifc] = true
					ifaces = append(ifaces, ifc)
				}
			}
		}
	}
	cleaned := []string{}
	failures := []map[string]string{}
	for _, ifc := range ifaces {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		cmd := exec.CommandContext(ctx, "tc", "qdisc", "del", "dev", ifc, "clsact")
		combined, err := cmd.CombinedOutput()
		cancel()
		text := strings.TrimSpace(string(combined))
		if err == nil {
			cleaned = append(cleaned, ifc)
			continue
		}
		low := strings.ToLower(text)
		if strings.Contains(low, "no such file") || strings.Contains(low, "cannot find device") || strings.Contains(low, "not found") {
			// Interface gone or never had clsact; nothing left to clean.
			continue
		}
		failures = append(failures, map[string]string{"interface": ifc, "error": redact.String(text)})
	}
	removed := []string{}
	patterns := []string{"/sys/fs/bpf/mihomo*", "/sys/fs/bpf/tc/globals/mihomo*"}
	for _, pat := range patterns {
		matches, _ := filepath.Glob(pat)
		for _, m := range matches {
			if err := os.RemoveAll(m); err == nil {
				removed = append(removed, m)
			}
		}
	}
	out["tc_cleaned"] = cleaned
	out["tc_failures"] = failures
	out["pins_removed"] = removed
	out["note"] = "The pinned liuran001/mihomo eBPF inbound pins no BPF objects; graceful stop detaches programs/maps. clsact deletion is attempted only for configured shared interfaces."
	return out, nil
}

func requireRunning(p paths.Paths) error {
	if running, _ := proc.IsRunning(p); !running {
		return errs.New("core_not_running", "core is not running; start it with `mihomoctl start`")
	}
	return nil
}

func parseDelayOptions(a *nest.Args) (string, int, error) {
	u := a.Get("url", defaultTestURL)
	timeout := 5000
	if v := a.Get("timeout", ""); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 500 || n > 60000 {
			return "", 0, errs.New(errs.CodeUsage, "--timeout must be an integer in 500..60000 (milliseconds)")
		}
		timeout = n
	}
	return u, timeout, nil
}

func cmdDelay(args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl delay proxy|group <name> [--url URL] [--timeout ms]"))
	}
	kind := args[0]
	a, err := nest.Parse(args[1:], "quiet")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "delay"))
	}
	if len(a.Pos) != 1 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl delay proxy|group <name> [--url URL] [--timeout ms]"))
	}
	p := paths.Load()
	if err := requireRunning(p); err != nil {
		return nil, err
	}
	urlStr, timeout, oerr := parseDelayOptions(a)
	if oerr != nil {
		return nil, oerr
	}
	name := a.Pos[0]
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout+5000)*time.Millisecond)
	defer cancel()
	client := proc.Client(p)
	switch kind {
	case "proxy":
		raw, derr := client.DelayProxy(ctx, name, urlStr, timeout)
		providerName := ""
		if derr != nil {
			// Provider-only nodes are not in /proxies; fall back to the provider healthcheck endpoint.
			if idx, ierr := nodesx.Load(p); ierr == nil {
				if nd, ok := idx.Nodes[name]; ok && nd.Provider != "" {
					providerName = nd.Provider
					raw, derr = client.DelayProviderProxy(ctx, providerName, name, urlStr, timeout)
				}
			}
		}
		if derr != nil {
			return nil, derr
		}
		out := obj(map[string]any{"kind": "proxy", "name": name, "test_url": urlStr, "raw": raw})
		if providerName != "" {
			out["provider"] = providerName
		}
		if d, ok := raw["delay"].(float64); ok {
			out["delay_ms"] = int(d)
		}
		return out, nil
	case "group":
		raw, derr := client.DelayGroup(ctx, name, urlStr, timeout)
		if derr != nil {
			return nil, derr
		}
		return obj(map[string]any{"kind": "group", "name": name, "test_url": urlStr, "delays": raw}), nil
	default:
		return fail(errs.New(errs.CodeUsage, "unknown delay target %q (use proxy or group)", kind))
	}
}

func cmdSmart(args []string) (any, error) {
	if len(args) == 0 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl smart weights <group> | smart flush"))
	}
	p := paths.Load()
	switch args[0] {
	case "weights":
		a, err := nest.Parse(args[1:], "quiet")
		if err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "smart weights"))
		}
		if len(a.Pos) != 1 {
			return fail(errs.New(errs.CodeUsage, "usage: mihomoctl smart weights <group>"))
		}
		if err := requireRunning(p); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		raw, werr := proc.Client(p).SmartWeights(ctx, a.Pos[0])
		if werr != nil {
			return nil, werr
		}
		return obj(map[string]any{"group": a.Pos[0], "weights": raw}), nil
	case "flush":
		if _, err := nest.Parse(args[1:], "quiet"); err != nil {
			return fail(errs.Wrap(errs.CodeUsage, err, "smart flush"))
		}
		if err := requireRunning(p); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if ferr := proc.Client(p).SmartFlush(ctx); ferr != nil {
			return nil, ferr
		}
		return obj(map[string]any{"flushed": true}), nil
	default:
		return fail(errs.New(errs.CodeUsage, "unknown smart subcommand %q", args[0]))
	}
}
