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

func dnsMapFromFragment(p paths.Paths) (*yaml.Node, error) {
	data, err := os.ReadFile(p.ConfigFragment("dns.yaml"))
	if err != nil {
		return nil, err
	}
	doc, err := yamlutil.Parse(data)
	if err != nil {
		return nil, err
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		return nil, err
	}
	dns := yamlutil.MapGet(root, "dns")
	if dns == nil || dns.Kind != yaml.MappingNode {
		return nil, errs.New(errs.CodeCorrupt, "config/dns.yaml has no dns mapping")
	}
	return dns, nil
}

// proxyNameserverNodes returns the scalar nameserver entries routed through
// #PROXY. These are the only entries that should suppress AAAA in the optional
// OFF mode (domestic dual-stack, overseas IPv4).
func proxyNameserverNodes(dns *yaml.Node) []*yaml.Node {
	var out []*yaml.Node
	appendSeq := func(seq *yaml.Node) {
		if seq == nil || seq.Kind != yaml.SequenceNode {
			return
		}
		for _, item := range seq.Content {
			if item.Kind != yaml.ScalarNode {
				continue
			}
			at := strings.Index(item.Value, "#")
			if at < 0 || !strings.Contains(item.Value, "://") {
				continue
			}
			for _, token := range strings.Split(item.Value[at+1:], "&") {
				if token == "PROXY" {
					out = append(out, item)
					break
				}
			}
		}
	}
	appendSeq(yamlutil.MapGet(dns, "nameserver"))
	if policy := yamlutil.MapGet(dns, "nameserver-policy"); policy != nil && policy.Kind == yaml.MappingNode {
		for i := 1; i < len(policy.Content); i += 2 {
			appendSeq(policy.Content[i])
		}
	}
	return out
}

func hasProxyAAAAFilter(value string) bool {
	for _, token := range strings.Split(value, "&") {
		if token == "disable-qtype-28=true" || token == "disable-ipv6=true" {
			return true
		}
	}
	return false
}

// readDNSState reads both the underlying dns.ipv6 bool and the dual-stack
// switch. The switch is ON (the v1.1.1 default) when proxy-routed DoH entries
// retain AAAA; otherwise the optional OFF state keeps domestic/cn direct
// dual-stack and makes overseas proxy-routed resolvers IPv4-only.
func readDNSState(p paths.Paths) (dualStack bool, ipv6 bool, err error) {
	dns, err := dnsMapFromFragment(p)
	if err != nil {
		return false, false, err
	}
	v := strings.TrimSpace(yamlutil.ScalarValue(yamlutil.MapGet(dns, "ipv6")))
	if v != "" {
		ipv6, err = strconv.ParseBool(strings.ToLower(v))
		if err != nil {
			return false, false, errs.New(errs.CodeCorrupt, "config/dns.yaml dns.ipv6 is not a boolean: %q", v)
		}
	}
	hasFilter := false
	for _, n := range proxyNameserverNodes(dns) {
		if hasProxyAAAAFilter(n.Value) {
			hasFilter = true
			break
		}
	}
	return ipv6 && !hasFilter, ipv6, nil
}

func dnsIPv6Info(p paths.Paths) map[string]any {
	dualStack, ipv6, err := readDNSState(p)
	info := map[string]any{"enabled": dualStack, "ipv6": ipv6, "path": p.ConfigFragment("dns.yaml")}
	if err != nil {
		info["warning"] = err.Error()
	}
	return info
}

// setDualStack changes only the proxy-DoH AAAA filters and keeps dns.ipv6=true.
// OFF: cn_domain/direct get AAAA, #PROXY overseas DoH gets empty AAAA replies.
// ON: remove those filters so every resolver path can return AAAA.
func setDualStack(dns *yaml.Node, wantOn bool) bool {
	changed := false
	if strings.TrimSpace(yamlutil.ScalarValue(yamlutil.MapGet(dns, "ipv6"))) != "true" {
		yamlutil.MapSet(dns, "ipv6", yamlutil.BoolNode(true))
		changed = true
	}
	for _, n := range proxyNameserverNodes(dns) {
		at := strings.Index(n.Value, "#")
		if at < 0 {
			continue
		}
		prefix, tokens := n.Value[:at+1], strings.Split(n.Value[at+1:], "&")
		if wantOn {
			filtered := tokens[:0]
			removed := false
			for _, token := range tokens {
				if token == "disable-qtype-28=true" || token == "disable-ipv6=true" {
					removed = true
					continue
				}
				filtered = append(filtered, token)
			}
			if removed {
				n.Value = prefix + strings.Join(filtered, "&")
				changed = true
			}
		} else if !hasProxyAAAAFilter(n.Value) {
			n.Value += "&disable-qtype-28=true"
			changed = true
		}
	}
	return changed
}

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
		prev, ipv6On, rerr := readDNSState(p)
		if rerr != nil {
			return nil, errs.Wrap(errs.CodeCorrupt, rerr, "read config/dns.yaml")
		}
		running, _ := proc.IsRunning(p)
		if prev == wantOn && ipv6On {
			return obj(map[string]any{
				"ipv6":           ipv6On,
				"dual_stack":     prev,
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
		setDualStack(dns, wantOn)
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
				return nil, errs.New("reload_failed", "hot reload failed, DNS dual-stack change rolled back: %s", redact.String(herr.Error()))
			}
			hotReloaded = true
		}
		return obj(map[string]any{
			"ipv6":           true,
			"dual_stack":     wantOn,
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
