package cmd

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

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

func readDNSIPv6(p paths.Paths) (bool, error) {
	data, err := os.ReadFile(p.ConfigFragment("dns.yaml"))
	if err != nil {
		return false, err
	}
	doc, err := yamlutil.Parse(data)
	if err != nil {
		return false, err
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		return false, err
	}
	dns := yamlutil.MapGet(root, "dns")
	if dns == nil || dns.Kind != yaml.MappingNode {
		return false, errs.New(errs.CodeCorrupt, "config/dns.yaml has no dns mapping")
	}
	v := yamlutil.ScalarValue(yamlutil.MapGet(dns, "ipv6"))
	if strings.TrimSpace(v) == "" {
		return false, nil
	}
	enabled, err := strconv.ParseBool(strings.ToLower(strings.TrimSpace(v)))
	if err != nil {
		return false, errs.New(errs.CodeCorrupt, "config/dns.yaml dns.ipv6 is not a boolean: %q", v)
	}
	return enabled, nil
}

func dnsIPv6Info(p paths.Paths) map[string]any {
	enabled, err := readDNSIPv6(p)
	info := map[string]any{"enabled": enabled, "path": p.ConfigFragment("dns.yaml")}
	if err != nil {
		info["warning"] = err.Error()
	}
	return info
}

// cmdDNS implements the explicit dual-stack switch. dns.ipv6=false keeps local
// clients on A records (safe for IPv4-only proxy exits). Turning it on returns
// AAAA as well; users should enable it only for a dual-stack node/group.
func cmdDNS(args []string) (any, error) {
	if len(args) == 0 || args[0] != "ipv6" {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl dns ipv6 [on|off]"))
	}
	a, err := nest.Parse(args[1:], "quiet")
	if err != nil {
		return fail(errs.Wrap(errs.CodeUsage, err, "dns ipv6"))
	}
	if len(a.Pos) > 1 {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl dns ipv6 [on|off]"))
	}
	p := paths.Load()
	if len(a.Pos) == 0 {
		info := dnsIPv6Info(p)
		running, _ := proc.IsRunning(p)
		info["running"] = running
		return obj(info), nil
	}
	want := strings.ToLower(strings.TrimSpace(a.Pos[0]))
	if want != "on" && want != "off" {
		return fail(errs.New(errs.CodeUsage, "usage: mihomoctl dns ipv6 [on|off]"))
	}
	wantOn := want == "on"
	res, err := withLock(p, func() (any, error) {
		prev, rerr := readDNSIPv6(p)
		if rerr != nil {
			return nil, errs.Wrap(errs.CodeCorrupt, rerr, "read config/dns.yaml")
		}
		running, _ := proc.IsRunning(p)
		if prev == wantOn {
			return obj(map[string]any{
				"ipv6":           wantOn,
				"previous":       prev,
				"changed":        false,
				"validated":      true,
				"hot_reloaded":   false,
				"running":        running,
				"runtime_sha256": bSha(p),
			}), nil
		}
		path := p.ConfigFragment("dns.yaml")
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil, errs.Wrap(errs.CodeCorrupt, rerr, "read config/dns.yaml")
		}
		doc, perr := yamlutil.Parse(data)
		if perr != nil {
			return nil, errs.Wrap(errs.CodeCorrupt, perr, "config/dns.yaml is corrupt")
		}
		root, rterr := yamlutil.Root(doc)
		if rterr != nil {
			return nil, errs.Wrap(errs.CodeCorrupt, rterr, "config/dns.yaml is corrupt")
		}
		dns := yamlutil.MapEnsure(root, "dns")
		yamlutil.MapSet(dns, "ipv6", yamlutil.BoolNode(wantOn))
		out, merr := yamlutil.Marshal(doc)
		if merr != nil {
			return nil, errs.Wrap(errs.CodeInternal, merr, "marshal config/dns.yaml")
		}
		snap := txn.Capture(path, p.RuntimeConfig(), p.RuntimeConfigBak(), p.NodesIndex(), p.RevisionsFile())
		if werr := fsx.AtomicWriteFile(path, out, 0o600); werr != nil {
			return nil, errs.Wrap(errs.CodeInternal, werr, "write config/dns.yaml")
		}
		b, berr := configx.Build(p)
		if berr != nil {
			_ = snap.Restore()
			return nil, berr
		}
		if cerr := configx.Commit(p, b); cerr != nil {
			_ = snap.Restore()
			return nil, cerr
		}
		hotReloaded := false
		if running {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			herr := proc.Client(p).ReloadConfig(ctx, p.RuntimeConfig(), false)
			cancel()
			if herr != nil {
				_ = snap.Restore()
				return nil, errs.New("reload_failed", "hot reload failed, DNS IPv6 change rolled back: %s", redact.String(herr.Error()))
			}
			hotReloaded = true
		}
		return obj(map[string]any{
			"ipv6":           wantOn,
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
