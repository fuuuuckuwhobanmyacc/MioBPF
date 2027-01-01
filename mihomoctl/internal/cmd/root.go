// Package cmd wires the mihomoctl subcommands together.
package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mihomoctl/internal/apppolicy"
	"mihomoctl/internal/breakerx"
	"mihomoctl/internal/buildinfo"
	"mihomoctl/internal/cgroupx"
	"mihomoctl/internal/configx"
	"mihomoctl/internal/diagnosex"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/iface"
	"mihomoctl/internal/nest"
	"mihomoctl/internal/nodesx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/rescuex"
	"mihomoctl/internal/rulesx"
	"mihomoctl/internal/store"
	"mihomoctl/internal/subx"
)

// Version aliases buildinfo.Version so `mihomoctl version` and the diagnose
// bundle report the same value (injected at link time by build.sh).
var Version = buildinfo.Version

// partialFailure lets a command print a machine-readable partial result while
// still exiting non-zero.
type partialFailure struct {
	Value any
}

func (p *partialFailure) Error() string { return "one or more items failed" }

func obj(kv map[string]any) map[string]any {
	kv["ok"] = true
	return kv
}

func fail(err error) (any, error) { return nil, err }

func writeJSON(w io.Writer, v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal output: %v\n", err)
		return
	}
	fmt.Fprintln(w, string(b))
}

var usageText = `mihomoctl — mihomo eBPF Magisk/KernelSU module control CLI (v` + Version + `)

Usage: mihomoctl <command> [args] [flags]

Lifecycle & config:
  init                          initialize persistent dirs/config from defaults (first install)
  merge                         merge config/*.yaml, run mihomo -t, atomically write runtime/config.yaml
  reload                        merge + hot reload the running core via PUT /configs
  start [--timeout sec]         start core (rolls back to runtime/config.yaml.bak on failure)
  stop                          stop core gracefully
  restart                       stop then start
  status                        configured + effective status (shared without hotspot = pending)
  mode [rule|global|direct]     show or change top-level mode in config/base.yaml (validates; hot reloads when running)
  dns ipv6 [on|off]             show or change the global dual-stack switch (default on); off filters AAAA on proxy DoH
  autostart [on|off]            show or change whether service.sh starts the core at boot

Probe & diagnostics:
  probe                         read-only device capability probe (kernel/cgroup2/bpf/tc/SELinux/Private DNS/route)
  diagnose [--out path]         export a redacted diagnostic bundle
  cleanup                       best-effort cleanup of TC clsact / stray BPF pins (used after stop)

Stopped-core node browsing:
  nodes list [--group name]     read cache/nodes-index.json (works while core is stopped)
  nodes preselect <group> <node>  set default-selected on a type:select group, validate, do not start core

Subscriptions (local type:file providers; every imported subscription is mounted):
  sub list
  sub get <name>                  editable subscription record
  sub add [--url <url>] [--name <name>] [--update-mode auto|direct|proxy]
          [--auto-update[=false]] [--update-interval-hours 1..720] [--filter RE]
          [--exclude-filter RE] [--headers-file PATH|--headers-stdin]
                                  add; omit/blank name (or use '-') for airport title
  sub add <name> <url|local-path> [same options]
  sub edit <name> [--name NEW] [--url URL] [same options] [--clear-headers]
                                  url change keeps cached nodes; rename/filter rebuilds layout
  sub update <name|all> [--mode auto|direct|proxy]
  sub update --if-due          auto-update only due subscriptions (watch scheduler)
                                  fetch, validate, atomic replace; --mode is one-shot
  sub current [--node <name>]   subscription backing the live/default PROXY selection
  sub remove <name>
                                  daily switching uses PUT /proxies/PROXY in the App only

Rules:
  rules update <name|all> [--url URL] [--sha256 HEX]
                          compare SHA-256 first (unchanged skips write/reload),
                          backup .bak, atomic replace; hot reload ordinary rule sets,
                          restart core only when referenced by bypass-rule-set changed
  rules update --if-due  automatic refresh when enabled, 24h due and core running
                          (direct -> local mixed-port fallback; skipped otherwise)
  rules auto-update [on|off]
                          show or change the every-24h automatic rule update
  rules list             files + auto-update status

Core:
  core status
                          show the pinned core version, commit, SHA-256 and match state

Circuit breaker (task #021, v3 stage 3):
  breaker status          tripped/reason/cooldown/locked + recent signal feed summary
  breaker reset           manual recovery: clear the breaker, restore the critical exclude set
  breaker inject <signal> [--count N] [--detail TEXT]
                          append synthetic signal events (verification/diagnostics)
                          signals: dns-timeout|dns-ok|portal-detected|portal-ok|core-restart|core-disconnect

TTL rescue (task #022a, v3 stage 3-2a):
  rescue on [--ttl 10m]   temporary full-exclusion rescue (uid 0 + 0:9999 overlay on the
                          critical set); auto-revokes when the TTL passes (1m..60m, default 10m)
  rescue off              end the rescue window now (the circuit breaker stays untouched)
  rescue status           enabled/expires_at/remaining_sec/source of the rescue window

Runtime API (core must be running):
  delay proxy <name> [--url URL] [--timeout ms]
  delay group <group> [--url URL] [--timeout ms]
  smart weights <group>
  smart flush

App policy:
  apps list
  apps set <user-id>:<package> <proxy|bypass>
  apps remove <user-id>:<package>
  apps apply --format json|text [--stdin] [--expected-revision SHA256]
  apps sync                     re-resolve app-policy.conf and hot reload
  system-dns sync               refresh +.3gppnetwork.org DNS from the active mobile/IMS PDN state

Hotspot / USB tethering (shared mode):
  shared status
  shared mode [local|shared|both] show or change proxy scope (local | hotspot/shared only | both)
  shared sync                   discover new downstream interfaces, append to shared.interface, hot reload

Oplus / ColorOS compatibility:
  oplus-gms status              detect Oplus netd UID limit maps and list their keys
  oplus-gms clear               delete Google app UID keys from pinned maps (no-op elsewhere)

All commands print JSON to stdout; logs/diagnostics go to stderr.
Environment overrides: MIHOMO_DEV_ROOT, MIHOMO_MODULE_DIR, MIHOMO_DATA_DIR,
  MIHOMO_RUNTIME_DIR, MIHOMO_CORE_BIN.
`

// HelpResult is the plain-text help returned by Dispatch for help requests.
// It is not a JSON command result.
type HelpResult struct {
	Text string
}

// Dispatch routes a command and returns its structured value without writing
// to stdout/stderr. It is the shared entry point for both the CLI and the
// daemon RPC layer. stdin is passed explicitly so concurrent callers (daemon
// connections) never read each other's bytes from global os.Stdin; only
// `sub add/edit --headers-stdin` consumes it. The CLI-only streaming helper
// __logpipe is handled by Run, not here.
//
// Task #020 (v3 stage 2): every dispatched mihomoctl command best-effort
// places its process into the module's bypass cgroup. This covers the CLI, the
// daemon's in-process exec requests, and the rules-watch-spawned helpers; a
// daemon that missed placement at an early boot (cgroup v2 not ready yet)
// retries on its first dispatched request. Placement is a no-op when the
// isolation structure does not exist.
func Dispatch(args []string, stdin io.Reader) (any, error) {
	if len(args) == 0 {
		return nil, errs.New(errs.CodeUsage, "missing command; run `mihomoctl help`")
	}
	cgroupx.PlaceSelfBypass()
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "help", "--help", "-h":
		return HelpResult{Text: usageText}, nil
	case "version", "--version":
		return obj(map[string]any{"name": "mihomoctl", "version": Version}), nil
	case "init":
		return cmdInit(rest)
	case "merge":
		return cmdMerge(rest, false)
	case "reload":
		return cmdMerge(rest, true)
	case "start":
		return cmdStart(rest)
	case "stop":
		return cmdStop(rest)
	case "restart":
		return cmdRestart(rest)
	case "status":
		return cmdStatus(rest)
	case "mode":
		return cmdMode(rest)
	case "dns":
		return cmdDNS(rest)
	case "autostart":
		return cmdAutostart(rest)
	case "probe":
		return cmdProbe(rest)
	case "diagnose":
		return cmdDiagnose(rest)
	case "cleanup":
		return cmdCleanup(rest)
	case "nodes":
		return cmdNodes(rest)
	case "sub":
		return cmdSub(rest, stdin)
	case "rules":
		return cmdRulesWithStdin(rest, stdin)
	case "core":
		return cmdCore(rest)
	case "breaker":
		return cmdBreaker(rest)
	case "rescue":
		return cmdRescue(rest)
	case "delay":
		return cmdDelay(rest)
	case "smart":
		return cmdSmart(rest)
	case "apps":
		return cmdApps(rest, stdin)
	case "groups":
		return cmdGroups(paths.Load(), rest, stdin)
	case "system-dns":
		return cmdSystemDNS(rest)
	case "shared":
		return cmdShared(rest)
	case "oplus-gms":
		return cmdOplusGms(rest)
	default:
		return nil, errs.New(errs.CodeUsage, "unknown command %q; run `mihomoctl help`", cmd)
	}
}

// Run is the CLI entry point. It handles the CLI-only streaming helper and
// prints Dispatch's outcome in the historical JSON/text format.
func Run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usageText)
		return 2
	}
	if args[0] == "__logpipe" {
		return runLogPipe(args[1:])
	}
	if args[0] == "__warmup" {
		return runWarmup()
	}
	if args[0] == "__core-launch" {
		return runCoreLaunch(args[1:])
	}
	if args[0] == "__breaker-check" {
		// Hidden one-shot breaker evaluation+trip (no observations); kept out
		// of Dispatch so the daemon RPC exec allowlist never exposes it.
		val, err := cmdBreakerCheckCLI(args[1:])
		return printResult(os.Stdout, val, err)
	}
	val, err := Dispatch(args, os.Stdin)
	return printResult(os.Stdout, val, err)
}

// PartialValue reports whether err carries a partial result and returns the
// machine-readable payload the CLI prints for it (with exit code 1).
func PartialValue(err error) (any, bool) {
	if pf, ok := err.(*partialFailure); ok {
		return pf.Value, true
	}
	return nil, false
}

// ErrorInfo classifies an error returned by Dispatch into the code, message
// and exit code used by the CLI JSON error object. The daemon RPC layer uses
// the same classification; partial results should be checked with PartialValue
// first. The typed lookup unwraps (errors.As) so a *errs.Error inside a
// FetchError or %w chain keeps its designed code instead of being downgraded
// to internal_error at the boundary.
func ErrorInfo(err error) (code, message string, exit int) {
	if _, ok := PartialValue(err); ok {
		return "partial_failure", "one or more items failed", 1
	}
	code = errs.CodeInternal
	exit = 1
	message = redact.String(err.Error())
	var e *errs.Error
	if errors.As(err, &e) {
		code = e.Code
		if e.Exit != 0 {
			exit = e.Exit
		}
		message = redact.String(e.Message)
	}
	return code, message, exit
}

// printResult is the only CLI formatting layer for Dispatch outcomes.
func printResult(out io.Writer, val any, err error) int {
	if err != nil {
		if payload, ok := PartialValue(err); ok {
			writeJSON(out, payload)
			return 1
		}
		code, msg, exit := ErrorInfo(err)
		writeJSON(out, map[string]any{
			"ok": false,
			"error": map[string]any{
				"code":    code,
				"message": msg,
			},
		})
		return exit
	}
	if help, ok := val.(HelpResult); ok {
		fmt.Fprint(out, help.Text)
		return 0
	}
	writeJSON(out, val)
	return 0
}

func withLock(p paths.Paths, fn func() (any, error)) (any, error) {
	if err := p.EnsureDataDirs(); err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "create data dirs")
	}
	lock, err := fsx.AcquireLock(p.LockFile())
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "acquire CLI lock")
	}
	defer lock.Release()
	return fn()
}

// ---- init ----

func cmdInit(args []string) (any, error) {
	_, err := nest.Parse(args, "force")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "init"))
	}
	p := paths.Load()
	return withLock(p, func() (any, error) {
		return cmdInitLocked(p)
	})
}

// cmdInitLocked performs the init work. The caller must hold p.LockFile().
func cmdInitLocked(p paths.Paths) (any, error) {
	if err := p.EnsureDataDirs(); err != nil {
		return fail(errs.Wrap(errs.CodeInternal, err, "create data dirs"))
	}
	initialized := []string{}
	preserved := []string{}
	defaults := p.DefaultsDir()
	if !fsx.IsDir(defaults) {
		return fail(errs.New(errs.CodeNotFound, "defaults directory not found at %s", defaults))
	}
	// Generate a persistent random secret only when base.yaml is first created.
	secret := ""
	baseDst := p.ConfigFragment("base.yaml")
	if !fsx.Exists(baseDst) {
		sec, serr := fsx.RandomHex(24)
		if serr != nil {
			return fail(errs.Wrap(errs.CodeInternal, serr, "generate secret"))
		}
		secret = sec
	}
	substitute := func(data []byte) []byte {
		s := string(data)
		s = strings.ReplaceAll(s, "__DATA_DIR__", filepath.ToSlash(p.DataDir))
		if secret != "" {
			s = strings.ReplaceAll(s, "__SECRET__", secret)
		}
		return []byte(s)
	}
	yamlFiles := []string{"base.yaml", "inbound.yaml", "dns.yaml", "proxy-groups.yaml", "rules.yaml"}
	for _, name := range yamlFiles {
		dst := p.ConfigFragment(name)
		if fsx.Exists(dst) {
			preserved = append(preserved, "config/"+name)
			continue
		}
		src := filepath.Join(defaults, name)
		data, rerr := os.ReadFile(src)
		if rerr != nil {
			return fail(errs.New(errs.CodeNotFound, "default template missing: %s", src))
		}
		mode := os.FileMode(0o600)
		if err := fsx.AtomicWriteFile(dst, substitute(data), mode); err != nil {
			return fail(errs.Wrap(errs.CodeInternal, err, "write config/%s", name))
		}
		initialized = append(initialized, "config/"+name)
	}
	playMigration, merr := configx.MigratePlayExceptions(p)
	if merr != nil {
		return fail(errs.Wrap(errs.CodeInternal, merr, "migrate Play exceptions"))
	}
	appNetMigration, anmErr := configx.MigrateAppPolicyNetworking(p)
	if anmErr != nil {
		return fail(errs.Wrap(errs.CodeInternal, anmErr, "migrate app-policy networking (hijack/redir-host/sniffer)"))
	}
	// app-policy.conf
	policyDst := p.ConfigFragment("app-policy.conf")
	if fsx.Exists(policyDst) {
		preserved = append(preserved, "config/app-policy.conf")
	} else {
		src := filepath.Join(defaults, "app-policy.conf")
		if data, rerr := os.ReadFile(src); rerr == nil {
			if err := fsx.AtomicWriteFile(policyDst, data, 0o600); err != nil {
				return fail(err)
			}
			initialized = append(initialized, "config/app-policy.conf")
		}
	}
	// Task #022b: migrate a legacy (schema 1) app-policy.conf to schema 2 with
	// explicit evidence (record file + one service.log line); per-app choices
	// are kept verbatim and superseded legacy exclusion rows are dropped with
	// their names recorded. A schema-2 file is an idempotent no-op; a future
	// schema is rejected without touching the file.
	migRec, merr := apppolicy.MigrateFile(policyDst, p.AppPolicyMigration(), p.ServiceLog())
	if merr != nil {
		return fail(errs.Wrap(errs.CodeValidate, merr, "migrate config/app-policy.conf"))
	}
	// autostart.conf: fresh installs default to off (core stays stopped after
	// boot until the user enables it). An existing on/off choice is preserved.
	autoDst := p.AutostartFile()
	if fsx.Exists(autoDst) {
		preserved = append(preserved, "config/autostart.conf")
	} else {
		content := []byte("off\n")
		if data, rerr := os.ReadFile(filepath.Join(defaults, "autostart.conf")); rerr == nil {
			content = data
		}
		if err := fsx.AtomicWriteFile(autoDst, content, 0o600); err != nil {
			return fail(errs.Wrap(errs.CodeInternal, err, "write config/autostart.conf"))
		}
		initialized = append(initialized, "config/autostart.conf")
	}
	// rules-auto-update.conf: missing means enabled; first init copies the
	// template (on) without overwriting an explicit on/off choice.
	rulesAutoDst := p.RulesAutoUpdateConf()
	if fsx.Exists(rulesAutoDst) {
		preserved = append(preserved, "config/rules-auto-update.conf")
	} else {
		content := []byte("on\n")
		if data, rerr := os.ReadFile(filepath.Join(defaults, "rules-auto-update.conf")); rerr == nil {
			content = data
		}
		if err := fsx.AtomicWriteFile(rulesAutoDst, content, 0o600); err != nil {
			return fail(errs.Wrap(errs.CodeInternal, err, "write config/rules-auto-update.conf"))
		}
		initialized = append(initialized, "config/rules-auto-update.conf")
	}
	// Auto rule-update baseline: first automatic refresh is 24h after install.
	rulesAutoBaseline, rbErr := rulesx.EnsureAutoBaseline(p)
	if rbErr != nil {
		return fail(errs.Wrap(errs.CodeInternal, rbErr, "init rules-auto-update baseline"))
	}
	// Offline rule baselines.
	for _, name := range []string{"cn_ip.mrs", "cn_domain.mrs", "openai.mrs", "anthropic.mrs", "google-gemini.mrs", "youtube.mrs", "github.mrs", "google.mrs", "netflix.mrs", "disney.mrs", "hulu.mrs", "hbo.mrs", "primevideo.mrs", "telegram.mrs", "telegram-ip.mrs"} {
		dst := filepath.Join(p.RulesDir(), name)
		if fsx.Exists(dst) {
			preserved = append(preserved, "rules/"+name)
			continue
		}
		src := filepath.Join(defaults, name)
		data, rerr := os.ReadFile(src)
		if rerr != nil {
			return fail(errs.New(errs.CodeNotFound, "default rule baseline missing: %s (module package is incomplete)", src))
		}
		if err := fsx.AtomicWriteFile(dst, data, 0o600); err != nil {
			return fail(errs.Wrap(errs.CodeInternal, err, "write rules/%s", name))
		}
		initialized = append(initialized, "rules/"+name)
	}
	sort.Strings(initialized)
	sort.Strings(preserved)
	migratedSubs, subErr := subx.Migrate(p)
	if subErr != nil {
		return fail(errs.Wrap(errs.CodeInternal, subErr, "migrate subscriptions/meta.json"))
	}
	portAdded, portErr := configx.EnsureMixedPortFragment(p)
	if portErr != nil {
		return fail(errs.Wrap(errs.CodeInternal, portErr, "ensure mixed-port in config/base.yaml"))
	}
	unifiedDelayAdded, udErr := configx.EnsureUnifiedDelayFragment(p)
	if udErr != nil {
		return fail(errs.Wrap(errs.CodeInternal, udErr, "ensure unified-delay in config/base.yaml"))
	}
	// Rebuild on every install/init when a runtime already exists. This is how
	// config-generation changes without a meta schema bump (for example the
	// platform critical-AID exclude set and the captive-portal/NTP DIRECT
	// rules introduced by task #020) reach upgraded installations.
	if fsx.Exists(p.RuntimeConfig()) || fsx.Exists(p.NodesIndex()) {
		b, berr := configx.Build(p)
		if berr != nil {
			return fail(errs.Wrap(errs.CodeValidate, berr, "rebuild runtime after migration"))
		}
		if _, perr := configx.PersistProxyDefaultSelected(p, b.DefaultSelected); perr != nil {
			return fail(errs.Wrap(errs.CodeInternal, perr, "persist PROXY default-selected after migration"))
		}
		if cerr := configx.Commit(p, b); cerr != nil {
			return fail(errs.Wrap(errs.CodeInternal, cerr, "commit migrated runtime"))
		}
		if running, _ := proc.IsRunning(p); running {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			rerr := proc.Client(p).ReloadConfig(ctx, p.RuntimeConfig(), true)
			cancel()
			if rerr != nil {
				if _, serr := proc.Stop(p); serr != nil {
					return fail(errs.Wrap("migration_reload_failed", serr, "hot reload failed (%v) and stop for fallback restart failed", rerr))
				}
				if _, serr := proc.Start(p, proc.StartOptions{Timeout: 20 * time.Second, SkipMerge: true}); serr != nil {
					return fail(errs.Wrap("migration_reload_failed", serr, "hot reload failed (%v) and fallback restart failed", rerr))
				}
			}
		}
	}
	// Remove leftover diagnostic bundles from older versions (the rotating
	// logs stay; only temporary diagnostic JSON is cleared during upgrade).
	if migratedSubs || portAdded || unifiedDelayAdded {
		diagnosex.CleanupOldDiagnostics(p, "")
	}
	return obj(map[string]any{
		"data_dir":                   p.DataDir,
		"module_dir":                 p.ModuleDir,
		"runtime_dir":                p.RuntimeDir,
		"initialized":                initialized,
		"preserved":                  preserved,
		"secret_generated":           secret != "",
		"play_migration":             playMigration,
		"app_network_migration":      appNetMigration,
		"app_policy_migration":       migRec.Summary(),
		"sub_meta_migrated":          migratedSubs,
		"mixed_port_added":           portAdded,
		"unified_delay_added":        unifiedDelayAdded,
		"rules_auto_update_baseline": rulesAutoBaseline,
	}), nil
}

// ---- merge / reload ----

func cmdMerge(args []string, hotReload bool) (any, error) {
	if _, err := nest.Parse(args, "quiet"); err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "merge"))
	}
	p := paths.Load()
	res, err := withLock(p, func() (any, error) {
		b, berr := configx.Build(p)
		if berr != nil {
			return nil, berr
		}
		if _, perr := configx.PersistProxyDefaultSelected(p, b.DefaultSelected); perr != nil {
			return nil, errs.Wrap(errs.CodeInternal, perr, "persist PROXY default-selected")
		}
		if cerr := configx.Commit(p, b); cerr != nil {
			return nil, cerr
		}
		idx, ierr := nodesx.Load(p)
		groups, ncount := 0, 0
		warnings := append([]string{}, b.Warnings...)
		if ierr == nil {
			groups = len(idx.Groups)
			ncount = len(idx.Nodes)
			warnings = append(warnings, idx.Warnings...)
		}
		out := obj(map[string]any{
			"runtime_config": p.RuntimeConfig(),
			"runtime_sha256": b.SHA256,
			"core_version":   b.CoreVersion,
			"validated":      b.Validated,
			"fragments":      b.Fragments,
			"app_policy":     b.AppPolicy,
			"shared":         b.Shared,
			"nodes_index": map[string]any{
				"path":   p.NodesIndex(),
				"groups": groups,
				"nodes":  ncount,
			},
			"warnings": warnings,
		})
		if hotReload {
			running, _ := proc.IsRunning(p)
			out["hot_reloaded"] = false
			if running {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				rerr := proc.Client(p).ReloadConfig(ctx, p.RuntimeConfig(), false)
				cancel()
				if rerr != nil {
					out["hot_reload_error"] = redact.String(rerr.Error())
				} else {
					out["hot_reloaded"] = true
				}
			}
		}
		return out, nil
	})
	return res, err
}

// ---- start / stop / restart / status ----

func cmdStart(args []string) (any, error) {
	a, err := nest.Parse(args, "quiet")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "start"))
	}
	p := paths.Load()
	timeoutSec := 15
	if v := a.Get("timeout", ""); v != "" {
		var n int
		if _, serr := fmt.Sscan(v, &n); serr != nil || n <= 0 || n > 120 {
			return fail(errs.New(errs.CodeUsage, "--timeout must be 1..120 seconds"))
		}
		timeoutSec = n
	}
	res, err := proc.Start(p, proc.StartOptions{Timeout: time.Duration(timeoutSec) * time.Second, AllowRollback: true})
	if err != nil {
		return nil, err
	}
	out := obj(map[string]any{
		"running":         res.Running,
		"pid":             res.PID,
		"started":         res.Started,
		"already_running": res.AlreadyRunning,
		"rolled_back":     res.RolledBack,
		"core_version":    res.CoreVersion,
		"log_file":        res.LogFile,
	})
	if g := oplusGmsClearOnStart(p); g != nil {
		out["oplus_gms"] = g
	}
	_ = spawnRulesWatch(p)
	if res.Running && !res.AlreadyRunning {
		spawnWarmup(p)
	}
	return out, nil
}

func cmdStop(args []string) (any, error) {
	if _, err := nest.Parse(args, "quiet"); err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "stop"))
	}
	p := paths.Load()
	res, err := proc.Stop(p)
	if err != nil {
		return nil, err
	}
	return obj(map[string]any{
		"stopped":         res.Stopped,
		"already_stopped": res.AlreadyStopped,
		"pid":             res.PID,
	}), nil
}

func cmdRestart(args []string) (any, error) {
	a, err := nest.Parse(args, "quiet")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "restart"))
	}
	p := paths.Load()
	stopRes, serr := proc.Stop(p)
	if serr != nil {
		return nil, serr
	}
	timeoutSec := 15
	if v := a.Get("timeout", ""); v != "" {
		if _, e := fmt.Sscan(v, &timeoutSec); e != nil || timeoutSec <= 0 {
			return fail(errs.New(errs.CodeUsage, "invalid --timeout"))
		}
	}
	res, err := proc.Start(p, proc.StartOptions{Timeout: time.Duration(timeoutSec) * time.Second, AllowRollback: true})
	if err != nil {
		return nil, err
	}
	out := obj(map[string]any{
		"stopped":      stopRes.Stopped,
		"running":      res.Running,
		"pid":          res.PID,
		"rolled_back":  res.RolledBack,
		"core_version": res.CoreVersion,
		"log_file":     res.LogFile,
	})
	if g := oplusGmsClearOnStart(p); g != nil {
		out["oplus_gms"] = g
	}
	_ = spawnRulesWatch(p)
	if res.Running {
		spawnWarmup(p)
	}
	return out, nil
}

func sharedStatusFromMap(merged map[string]any) map[string]any {
	mode, shared, ok := iface.ModeOf(merged)
	out := map[string]any{
		"mode":       iface.DataPathsOf(mode),
		"data_paths": iface.DataPathsOf(mode),
		"raw_mode":   mode,
		"enabled":    false,
		"state":      "disabled",
	}
	if !ok {
		out["state"] = "unknown"
		out["note"] = "no listeners[type=ebpf] configured"
		return out
	}
	if mode != "shared" && mode != "hybrid" {
		return out
	}
	out["enabled"] = true
	declared := iface.StringList(shared["interface"])
	det := iface.Detect()
	out["declared"] = declared
	out["detected"] = det.Downstream
	out["upstream"] = det.Upstream
	if !det.Supported {
		out["state"] = "unknown"
		out["note"] = det.Warning
		return out
	}
	if len(det.Downstream) > 0 {
		out["state"] = "active"
	} else {
		out["state"] = "pending"
		out["note"] = "no downstream hotspot/USB interface detected; shared mode is configured but not attached"
	}
	return out
}

func cmdStatus(args []string) (any, error) {
	if _, err := nest.Parse(args, "quiet"); err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "status"))
	}
	p := paths.Load()
	running, pid := proc.IsRunning(p)
	configured := map[string]any{"runtime_present": fsx.Exists(p.RuntimeConfig())}
	runtimeSHA := ""
	if sha, err := fsx.SHA256File(p.RuntimeConfig()); err == nil {
		runtimeSHA = sha
		configured["runtime_sha256"] = sha
		if st, serr := os.Stat(p.RuntimeConfig()); serr == nil {
			configured["runtime_modified_at"] = st.ModTime().UTC().Format(time.RFC3339)
		}
	}
	if cfg, err := configx.LoadRuntimeMap(p); err == nil {
		addr, _ := configx.ControllerInfo(cfg)
		configured["controller"] = addr
		configured["ebpf_mode"] = func() string { m, _, _ := iface.ModeOf(cfg); return m }()
	} else if err != nil {
		configured["runtime_error"] = redact.String(err.Error())
	}
	// Detect unmerged fragment changes using recorded revisions.
	stale := []string{}
	if revs, rerr := store.LoadRevisions(p.RevisionsFile()); rerr == nil {
		for _, name := range append(append([]string{}, configx.FragmentOrder...), "app-policy.conf") {
			data, e := os.ReadFile(p.ConfigFragment(name))
			if e != nil {
				continue
			}
			cur := fsx.SHA256Bytes(data)
			if prev, ok := revs.Files[name]; !ok || prev != cur {
				stale = append(stale, name)
			}
		}
	}
	configured["fragments_changed_since_merge"] = len(stale) > 0
	configured["unmerged_fragments"] = stale
	configured["autostart"] = autostartInfo(p)
	configured["dns_ipv6"] = dnsIPv6Info(p)
	// Circuit breaker visibility (task #021): a cheap state-file read, no
	// probes. locked means the 10-minute cooldown is active; tripped stays
	// true until `mihomoctl breaker reset` (no automatic recovery).
	if bst, berr := breakerx.LoadState(p.BreakerState()); berr == nil {
		configured["circuit_breaker"] = map[string]any{
			"tripped":        bst.Tripped,
			"reason":         bst.Reason,
			"tripped_at":     bst.TrippedAt,
			"cooldown_until": bst.CooldownUntil,
			"locked":         bst.Locked(time.Now()),
			"reset_at":       bst.ResetAt,
			"trips":          len(bst.Trips),
		}
	} else {
		configured["circuit_breaker"] = map[string]any{
			"state": "unreadable",
			"note":  redact.String(berr.Error()),
		}
	}
	// TTL rescue visibility (task #022a): the persisted rescue window. A
	// corrupt state degrades visibly; remaining_sec counts down to the auto-
	// revocation, after which the next build (and the daemon watch) restores
	// the critical exclude set.
	if rst, rerr := rescuex.LoadState(p.RescueState()); rerr == nil {
		configured["ttl_rescue"] = rst.Summary(time.Now())
	} else {
		configured["ttl_rescue"] = map[string]any{
			"state": "unreadable",
			"note":  redact.String(rerr.Error()),
		}
	}
	// App-policy migration visibility (task #022b): the persisted record of the
	// schema 1->2 migration (from/to schema, dropped legacy exclusion entries,
	// mode, timestamp). "none" means this install never migrated (fresh schema-2
	// seed or already current); a corrupt record degrades visibly.
	if rec, rerr := apppolicy.LoadMigrationRecord(p.AppPolicyMigration()); rerr == nil {
		configured["app_policy_migration"] = rec.Summary()
	} else {
		configured["app_policy_migration"] = map[string]any{
			"state": "unreadable",
			"note":  redact.String(rerr.Error()),
		}
	}

	// Effective app-policy excludes come from the snapshot published at the
	// last commit. status must stay cheap (the App polls it every 2s), so no
	// package-manager queries run here; the snapshot is read-only.
	switch snap, serr := apppolicy.LoadSnapshot(p.AppPolicySnapshot()); {
	case serr == nil:
		configured["app_policy"] = map[string]any{
			"mode":               snap.Mode,
			"generation":         snap.Generation,
			"effective_excludes": snap.Effective,
			"exclude_packages":   snap.ExcludePackages,
			"dynamic_fallback":   snap.DynamicFallback,
			"breaker_reason":     snap.BreakerReason,
			"snapshot_at":        snap.GeneratedAt,
			"runtime_match":      runtimeSHA != "" && snap.RuntimeSHA256 == runtimeSHA,
		}
	case os.IsNotExist(serr):
		configured["app_policy"] = map[string]any{
			"snapshot": "missing",
			"note":     "run `mihomoctl merge` to publish effective excludes",
		}
	default:
		configured["app_policy"] = map[string]any{
			"snapshot": "unreadable",
			"note":     "app-policy snapshot could not be read; run `mihomoctl merge`",
		}
	}

	eff := map[string]any{
		"running": running,
		"pid":     pid,
	}
	if running {
		v, ebpf, reachable, aerr := proc.APIStatus(context.Background(), p)
		eff["reachable"] = reachable
		if reachable {
			eff["controller_version"] = v["version"]
			if ebpf != nil {
				eff["ebpf"] = ebpf
			}
		} else if aerr != nil {
			eff["api_error"] = redact.String(aerr.Error())
		}
	} else {
		eff["reachable"] = false
		eff["state"] = "stopped"
	}
	eff["effective_state"] = redact.Any(map[string]any{
		"running":         proc.ReadEffective(p).Running,
		"pid":             proc.ReadEffective(p).PID,
		"started_at":      proc.ReadEffective(p).StartedAt,
		"stopped_by_user": proc.ReadEffective(p).StoppedByUser,
		"last_error":      proc.ReadEffective(p).LastError,
	})

	shared := map[string]any{"enabled": false, "state": "unknown", "mode": ""}
	if cfg, err := configx.LoadRuntimeMap(p); err == nil {
		shared = sharedStatusFromMap(cfg)
	} else {
		shared["note"] = "runtime/config.yaml missing; run `mihomoctl merge`"
	}
	out := map[string]any{
		"configured": configured,
		"effective":  eff,
		"shared":     shared,
	}
	// Only surface Oplus GMS pins on devices that actually have them, so the
	// 2s status poll on every other device stays byte-identical.
	if pins := oplusGmsPins(); len(pins) > 0 {
		out["oplus_gms"] = map[string]any{"pins_present": pins}
	}
	return obj(out), nil
}
