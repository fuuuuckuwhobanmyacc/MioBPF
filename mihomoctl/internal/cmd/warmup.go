package cmd

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/nodesx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
)

// Cold-start warm-up: after a fresh core start, the selected concrete node
// has had no dial/DNS activity, and occasionally the first real connection
// stalls until a manual delay test wakes it up. spawnWarmup (platform file)
// detaches a `__warmup` copy of this binary that delay-tests the currently
// selected node a few times. It never switches nodes and never affects the
// start result; outcomes land in service.log only.

const (
	warmupAttempts   = 3
	warmupTimeoutMs  = 5000
	warmupMaxResolve = 5
)

var warmupBackoff = []time.Duration{2 * time.Second, 5 * time.Second}

// Built-in policies are never warm-up targets. Right after a fresh start,
// PROXY.now can transiently read DIRECT: the group's default-selected is a
// subscription-provider node that is not a member until providers finish
// loading (seconds), so mihomo falls back to the first explicit member.
// Wait for the selection to settle instead of delay-testing DIRECT.
var warmupBuiltin = map[string]bool{
	"DIRECT": true, "REJECT": true, "REJECT-DROP": true,
	"PASS": true, "COMPATIBLE": true, "GLOBAL": true,
}

const (
	warmupSettlePolls = 8
	warmupSettleWait  = 2 * time.Second
)

// isSmartSelection reports whether a PROXY selection is a Smart group, which
// probes on its own and needs no warm-up.
func isSmartSelection(name string) bool {
	return name == "SMART" || strings.HasPrefix(name, configx.SmartGroupPrefix)
}

// resolveWarmupTarget walks nested select groups via their "now" field until
// it reaches a concrete node. fetch returns (now, isGroup, err) for a name.
// It returns "" when the selection is Smart, unresolvable, or cyclic.
func resolveWarmupTarget(selected string, fetch func(name string) (string, bool, error)) (string, error) {
	name := selected
	for depth := 0; depth < warmupMaxResolve; depth++ {
		if name == "" || isSmartSelection(name) {
			return "", nil
		}
		now, isGroup, err := fetch(name)
		if err != nil {
			return "", err
		}
		if !isGroup {
			return name, nil
		}
		if now == "" || now == name {
			return "", nil
		}
		name = now
	}
	return "", nil
}

func warmupLog(p paths.Paths, format string, args ...any) {
	path := p.ServiceLog()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s [warmup] %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}

// runWarmup is the detached `__warmup` entry point. Always exits 0: warm-up
// failure must never surface as a start failure.
func runWarmup() int {
	p := paths.Load()
	client := proc.Client(p)
	fetch := func(name string) (string, bool, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var info map[string]any
		if err := client.GetJSON(ctx, "/proxies/"+url.PathEscape(name), nil, &info); err != nil {
			// Provider-derived nodes are not in /proxies on this core
			// (404); a name that cannot be fetched is a concrete node.
			if strings.Contains(err.Error(), "404") {
				return "", false, nil
			}
			return "", false, err
		}
		now, _ := info["now"].(string)
		_, hasAll := info["all"]
		return now, hasAll, nil
	}
	// First read can 404 on a true cold start: controller API is up but
	// the PROXY group is not loaded yet. Poll like the settle loop.
	var selected string
	for poll := 0; ; poll++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		var proxy map[string]any
		err := client.GetJSON(ctx, "/proxies/PROXY", nil, &proxy)
		cancel()
		if err == nil {
			selected, _ = proxy["now"].(string)
			break
		}
		if poll >= warmupSettlePolls {
			warmupLog(p, "skip: read PROXY selection failed: %v", err)
			return 0
		}
		time.Sleep(warmupSettleWait)
		if running, _ := proc.IsRunning(p); !running {
			warmupLog(p, "abort: core stopped while waiting for PROXY group")
			return 0
		}
	}
	target, err := resolveWarmupTarget(selected, fetch)
	if err != nil {
		warmupLog(p, "skip: resolve selection %q failed: %v", selected, err)
		return 0
	}
	for poll := 0; warmupBuiltin[target] && poll < warmupSettlePolls; poll++ {
		time.Sleep(warmupSettleWait)
		if running, _ := proc.IsRunning(p); !running {
			warmupLog(p, "abort: core stopped while waiting for selection to settle")
			return 0
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		var again map[string]any
		err := client.GetJSON(ctx, "/proxies/PROXY", nil, &again)
		cancel()
		if err != nil {
			warmupLog(p, "skip: re-read PROXY selection failed: %v", err)
			return 0
		}
		selected, _ = again["now"].(string)
		target, err = resolveWarmupTarget(selected, fetch)
		if err != nil {
			warmupLog(p, "skip: resolve selection %q failed: %v", selected, err)
			return 0
		}
	}
	if target == "" || warmupBuiltin[target] {
		warmupLog(p, "skip: selection %q needs no warm-up", selected)
		return 0
	}
	for attempt := 1; attempt <= warmupAttempts; attempt++ {
		if running, _ := proc.IsRunning(p); !running {
			warmupLog(p, "abort: core stopped before attempt %d for %q", attempt, target)
			return 0
		}
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		res, derr := client.DelayProxy(ctx, target, defaultTestURL, warmupTimeoutMs)
		if derr != nil {
			// Same provider fallback as cmdDelay: provider-only nodes
			// healthcheck via /providers/proxies/:provider/:name.
			if idx, ierr := nodesx.Load(p); ierr == nil {
				if nd, ok := idx.Nodes[target]; ok && nd.Provider != "" {
					res, derr = client.DelayProviderProxy(ctx, nd.Provider, target, defaultTestURL, warmupTimeoutMs)
				}
			}
		}
		cancel()
		if derr == nil {
			warmupLog(p, "ok: %q delay=%vms attempt=%d", target, res["delay"], attempt)
			return 0
		}
		warmupLog(p, "attempt %d for %q failed: %v", attempt, target, derr)
		if attempt < warmupAttempts {
			time.Sleep(warmupBackoff[attempt-1])
		}
	}
	warmupLog(p, "gave up after %d attempts for %q (node unchanged)", warmupAttempts, target)
	return 0
}
