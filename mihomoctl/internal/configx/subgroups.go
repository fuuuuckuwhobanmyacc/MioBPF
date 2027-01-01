package configx

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
	"mihomoctl/internal/customgroups"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/submeta"
	"mihomoctl/internal/yamlutil"
)

const (
	SmartGroupPrefix = "Smart · "
	SmartTestURL     = "https://www.gstatic.com/generate_204"
	// DefaultExcludeFilter is the built-in false-information filter for every
	// per-subscription Smart group. The regexp is compatible with Go RE2 and
	// mihomo's regexp engine.
	DefaultExcludeFilter = `(?i)(剩余|流量|到期|过期|套餐|官网|网址|公告|通知|客服|重置|订阅|失联|防走丢|频道|群组|群|Telegram|tg群|t\.me/|电报|国内免流区|国外免流区|VIP群|expire|traffic|reset|website|official|[-—━─═]{3,})`
)

// SmartGroupName is the native mihomo group name for a subscription.
func SmartGroupName(subName string) string { return SmartGroupPrefix + subName }

// EffectiveExcludeFilter combines the built-in pattern with the optional
// per-subscription additions. The user value is grouped so top-level
// alternation cannot escape its intended precedence.
func EffectiveExcludeFilter(user string) string {
	user = strings.TrimSpace(user)
	if user == "" {
		return DefaultExcludeFilter
	}
	return "(?:" + DefaultExcludeFilter + ")|(?:" + user + ")"
}

func mapOf(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func stringOf(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func stringSliceOf(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s := stringOf(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}

type rawProviderNode struct {
	subName string
	rawName string
	name    string
}

func readRawProviderNodes(p paths.Paths, subName string) []rawProviderNode {
	data, err := os.ReadFile(p.ProviderFile(subName))
	if err != nil {
		return nil
	}
	var doc struct {
		Proxies []struct {
			Name string `yaml:"name"`
		} `yaml:"proxies"`
	}
	if yaml.Unmarshal(data, &doc) != nil {
		return nil
	}
	out := make([]rawProviderNode, 0, len(doc.Proxies))
	prefix := "[" + subName + "] "
	for _, px := range doc.Proxies {
		if px.Name == "" {
			continue
		}
		out = append(out, rawProviderNode{subName: subName, rawName: px.Name, name: prefix + px.Name})
	}
	return out
}

func isManagedProviderPath(p paths.Paths, value string) bool {
	clean := filepath.Clean(value)
	dir := filepath.Clean(p.ProvidersDir()) + string(filepath.Separator)
	return strings.HasPrefix(clean, dir)
}

// ApplySubscriptionOverlay rewrites proxy-providers and proxy-groups in the
// merged config from subscriptions/meta.json. It never touches user fragments
// and is idempotent. All subscriptions are mounted unconditionally.
//
// Generated layout:
//   - proxy-providers.<sub_name>: type file + override.additional-prefix
//   - Smart · <sub_name>: type smart, use [sub], lazy true, filters, REJECT
//   - PROXY: type select, DIRECT + every Smart group + use of every sub
func ApplySubscriptionOverlay(merged map[string]any, p paths.Paths, state *submeta.State) (defaultSelected string, warnings []string, err error) {
	names := []string{}
	subs := map[string]submeta.Subscription{}
	if state != nil {
		names = state.Names()
		subs = state.Subscriptions
	}

	oldGroups, _ := merged["proxy-groups"].([]any)
	oldProxy := map[string]any(nil)
	// Business groups are managed by this overlay too. The fragment only
	// carries a stub with the persisted default-selected (written by
	// `nodes preselect`); capture it and regenerate the full group.
	businessDefaults := map[string]string{}
	customFile, cgErr := customgroups.Load(p)
	if cgErr != nil {
		return "", nil, cgErr
	}
	customEnabled := customFile.EnabledNames()
	customDefaults := map[string]string{}
	otherGroups := make([]any, 0, len(oldGroups)+len(names)+1)
	for _, item := range oldGroups {
		g := mapOf(item)
		if g == nil {
			continue
		}
		name := stringOf(g["name"])
		if name == "PROXY" {
			oldProxy = g
			continue
		}
		if IsBusinessGroup(name) {
			businessDefaults[name] = strings.TrimSpace(stringOf(g["default-selected"]))
			continue
		}
		if customEnabled[name] {
			customDefaults[name] = strings.TrimSpace(stringOf(g["default-selected"]))
			continue
		}
		// SMART was the old global group. All Smart · * groups are managed by
		// this overlay and must not be carried over from generated fragments.
		if name == "SMART" || strings.HasPrefix(name, SmartGroupPrefix) {
			continue
		}
		otherGroups = append(otherGroups, item)
	}
	if oldProxy == nil {
		return "", nil, fmt.Errorf("config/proxy-groups.yaml must define the top-level PROXY select group")
	}

	providers := mapOf(merged["proxy-providers"])
	if providers == nil {
		providers = map[string]any{}
	}
	// Drop stale generated provider definitions left by old versions. A
	// hand-written provider pointing outside subscriptions/providers is kept.
	for name, item := range providers {
		pm := mapOf(item)
		if pm == nil {
			continue
		}
		if path := filepath.Clean(stringOf(pm["path"])); path != "." && isManagedProviderPath(p, path) {
			delete(providers, name)
		}
	}
	rawNodes := make([]rawProviderNode, 0)
	for _, name := range names {
		providerPath, _ := filepath.Abs(p.ProviderFile(name))
		if _, statErr := os.Stat(providerPath); statErr != nil {
			warnings = append(warnings, fmt.Sprintf("subscription %q: provider file missing (%v)", name, statErr))
		}
		providers[name] = map[string]any{
			"type": "file",
			"path": providerPath,
			"override": map[string]any{
				"additional-prefix": "[" + name + "] ",
			},
		}
		rawNodes = append(rawNodes, readRawProviderNodes(p, name)...)
	}
	merged["proxy-providers"] = providers

	proxyCandidates := make([]any, 0, len(names)+1)
	proxyCandidates = append(proxyCandidates, "DIRECT")
	proxyUse := make([]any, 0, len(names))
	for _, name := range names {
		proxyCandidates = append(proxyCandidates, SmartGroupName(name))
		proxyUse = append(proxyUse, name)
	}

	prevDefault := strings.TrimSpace(stringOf(oldProxy["default-selected"]))
	valid := map[string]bool{"DIRECT": true}
	for _, name := range names {
		valid[SmartGroupName(name)] = true
	}
	nodeSub := map[string]string{}
	for _, n := range rawNodes {
		valid[n.name] = true
		nodeSub[n.name] = n.subName
	}
	firstSmart := ""
	if len(names) > 0 {
		firstSmart = SmartGroupName(names[0])
	}
	switch {
	case prevDefault != "" && valid[prevDefault]:
		defaultSelected = prevDefault
	case prevDefault != "" && prevDefault != "SMART":
		// Upgrade from the unprefixed layout: map a selected raw node to its
		// effective prefixed runtime name before falling back.
		for _, n := range rawNodes {
			if n.rawName == prevDefault {
				defaultSelected = n.name
				warnings = append(warnings, fmt.Sprintf("PROXY default-selected %q migrated to %q", prevDefault, defaultSelected))
				break
			}
		}
		if defaultSelected == "" {
			if firstSmart != "" {
				defaultSelected = firstSmart
			} else {
				defaultSelected = "DIRECT"
			}
		}
	default:
		if firstSmart != "" {
			defaultSelected = firstSmart
		} else {
			defaultSelected = "DIRECT"
		}
	}
	if prevDefault != "" && prevDefault != defaultSelected && prevDefault != "SMART" &&
		!strings.HasPrefix(defaultSelected, "[") {
		warnings = append(warnings, fmt.Sprintf("PROXY default-selected %q is no longer available; fell back to %q", prevDefault, defaultSelected))
	}

	newGroups := make([]any, 0, len(otherGroups)+len(names)+1)
	newGroups = append(newGroups, map[string]any{
		"name":             "PROXY",
		"type":             "select",
		"proxies":          proxyCandidates,
		"use":              proxyUse,
		"default-selected": defaultSelected,
	})
	newGroups = append(newGroups, otherGroups...)
	// Fixed business groups: select over PROXY (follow the main selection,
	// the default) + every Smart group + all subscription nodes. No DIRECT
	// member, so business traffic can never silently bypass the proxy.
	// A persisted selection that no longer exists (airport switched or node
	// renamed) falls back to PROXY instead of breaking the build.
	for _, bg := range BusinessGroups {
		candidates := make([]any, 0, len(names)+1)
		candidates = append(candidates, "PROXY")
		for _, name := range names {
			candidates = append(candidates, SmartGroupName(name))
		}
		def := businessDefaults[bg.Name]
		if def == "" || def == "DIRECT" || (def != "PROXY" && !valid[def]) {
			if def != "" && def != "PROXY" {
				warnings = append(warnings, "business group "+bg.Name+" default-selected "+def+" is no longer available; fell back to PROXY")
			}
			def = "PROXY"
		}
		newGroups = append(newGroups, map[string]any{
			"name":             bg.Name,
			"type":             "select",
			"proxies":          candidates,
			"use":              proxyUse,
			"default-selected": def,
		})
	}
	// Custom policy groups: members are exactly what the user picked.
	// MemberAll expands to use: of every provider; concrete members that
	// no longer exist (node renamed, subscription removed) are dropped
	// with a warning, and a group left empty falls back to PROXY so the
	// build never breaks and traffic never silently goes DIRECT.
	for _, cg := range customFile.Groups {
		if !cg.Enabled {
			continue
		}
		candidates := []any{}
		useAll := false
		// Concrete provider nodes cannot be referenced by name in proxies:
		// mihomo only registers groups/builtins at top level, provider
		// nodes exist solely through use:. Render picked nodes as
		// use:<their providers> + filter:<exact-name alternation>.
		nodeMembers := []string{}
		nodeProviders := []any{}
		seenProvider := map[string]bool{}
		for _, m := range cg.Members {
			switch {
			case m == customgroups.MemberAll:
				useAll = true
			case m == "PROXY" || IsBusinessGroup(m) || strings.HasPrefix(m, SmartGroupPrefix):
				if m == "PROXY" || IsBusinessGroup(m) || valid[m] {
					candidates = append(candidates, m)
				} else {
					warnings = append(warnings, "custom group "+cg.Name+" member "+m+" is no longer available; dropped")
				}
			case valid[m]:
				nodeMembers = append(nodeMembers, m)
				if sub, ok := nodeSub[m]; ok && !seenProvider[sub] {
					seenProvider[sub] = true
					nodeProviders = append(nodeProviders, sub)
				}
			default:
				warnings = append(warnings, "custom group "+cg.Name+" member "+m+" is no longer available; dropped")
			}
		}
		if len(candidates) == 0 && len(nodeMembers) == 0 && !useAll {
			candidates = append(candidates, "PROXY")
			warnings = append(warnings, "custom group "+cg.Name+" has no available members; fell back to PROXY")
		}
		memberSet := map[string]bool{}
		for _, c := range candidates {
			memberSet[c.(string)] = true
		}
		for _, m := range nodeMembers {
			memberSet[m] = true
		}
		def := customDefaults[cg.Name]
		if def == "" || (!memberSet[def] && !(useAll && valid[def])) {
			if def != "" {
				warnings = append(warnings, "custom group "+cg.Name+" default-selected "+def+" is no longer available; fell back")
			}
			if memberSet["PROXY"] {
				def = "PROXY"
			} else if len(candidates) > 0 {
				def = candidates[0].(string)
			} else if len(nodeMembers) > 0 {
				def = nodeMembers[0]
			} else {
				// useAll with no explicit candidates: first Smart group,
				// or PROXY when there are no subscriptions at all.
				def = firstSmart
				if def == "" {
					candidates = append(candidates, "PROXY")
					def = "PROXY"
				}
			}
		}
		group := map[string]any{
			"name":             cg.Name,
			"type":             "select",
			"default-selected": def,
		}
		if len(candidates) > 0 {
			group["proxies"] = candidates
		}
		if useAll {
			group["use"] = proxyUse
		} else if len(nodeMembers) > 0 {
			escaped := make([]string, len(nodeMembers))
			for i, m := range nodeMembers {
				escaped[i] = regexp.QuoteMeta(m)
			}
			group["use"] = nodeProviders
			group["filter"] = "^(" + strings.Join(escaped, "|") + ")$"
		}
		newGroups = append(newGroups, group)
	}
	// Smart's IPv6 preference must follow the global dual-stack switch (the
	// "全局双栈（海外 AAAA）" option). That switch is OFF when a #PROXY nameserver
	// carries the AAAA-suppression filter (same detector as custom-rule DNS
	// injection and dns ipv6). Turning the switch rebuilds Smart from scratch.
	preferIPv6 := !proxyAAAAOff(mapOf(merged["dns"]))
	for _, name := range names {
		sub := subs[name]
		group := map[string]any{
			"name":              SmartGroupName(name),
			"type":              "smart",
			"url":               SmartTestURL,
			"interval":          300,
			"lazy":              true,
			"prefer-udp":        true,
			"prefer-ipv6":       preferIPv6,
			"penalize-unstable": true,
			"sticky":            false,
			"empty-fallback":    "REJECT",
			"uselightgbm":       false,
			"collectdata":       false,
			"exclude-filter":    EffectiveExcludeFilter(sub.ExcludeFilter),
			"use":               []any{name},
		}
		if f := strings.TrimSpace(sub.Filter); f != "" {
			group["filter"] = f
		}
		newGroups = append(newGroups, group)
	}
	merged["proxy-groups"] = newGroups
	return defaultSelected, warnings, nil
}

// PersistProxyDefaultSelected writes the normalized PROXY.default-selected
// back to the source fragment with yaml.v3 Node editing (2-space indent).
func PersistProxyDefaultSelected(p paths.Paths, selected string) (bool, error) {
	if strings.TrimSpace(selected) == "" {
		return false, nil
	}
	path := p.ConfigFragment("proxy-groups.yaml")
	data, err := os.ReadFile(path)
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
	group := yamlutil.FindGroup(root, "PROXY")
	if group == nil {
		return false, fmt.Errorf("PROXY group missing in config/proxy-groups.yaml")
	}
	if yamlutil.ScalarValue(yamlutil.MapGet(group, "default-selected")) == selected {
		return false, nil
	}
	yamlutil.MapSet(group, "default-selected", yamlutil.StrNode(selected))
	out, err := yamlutil.Marshal(doc)
	if err != nil {
		return false, err
	}
	if err := fsx.AtomicWriteFile(path, out, 0o600); err != nil {
		return false, err
	}
	return true, nil
}
