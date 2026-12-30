package configx

import (
	"path/filepath"
	"strings"

	"mihomoctl/internal/paths"
	"mihomoctl/internal/regionx"
)

// injectRegionRules applies the task #047 multi-region bypass overlay at merge
// time. When rules/region.json selects a region other than cn it:
//
//   - injects the region's rule-providers (type file, format mrs, absolute path),
//   - overrides every listener's bypass-rule-set with the region's ipcidr
//     provider (single-region replacement: the default cn BPF bypass is removed),
//   - appends the region's DIRECT rule-set rules just before the trailing MATCH,
//   - regionalizes the direct-side DNS (bootstrap/proxy-server resolvers and
//     direct DoH policy) so overseas regions stop using the cn defaults.
//
// When no region is selected, or cn is selected, nothing is injected: the static
// defaults (inbound.yaml `bypass-rule-set: [cn_ip]`, rules.yaml cn rules) stay in
// effect, so an upgrade never changes behavior. The default cn_ip / cn_domain
// providers and rules remain in the config as a rule-engine fallback even for
// other regions — they are not referenced by bypass-rule-set, so they never enter
// the BPF bypass map (only bypass-rule-set providers are compiled into it).
func injectRegionRules(merged map[string]any, p paths.Paths) ([]string, error) {
	region, err := regionx.LoadRegion(p)
	if err != nil {
		return nil, err
	}
	if region == "" || region == "cn" {
		return nil, nil
	}
	injectRegionDNS(merged, region)
	specs := regionx.Providers(region)
	ipProvider := regionx.IPProvider(region)
	var warnings []string

	// rule-providers for the region's rule-sets.
	providersMap, _ := merged["rule-providers"].(map[string]any)
	if providersMap == nil {
		providersMap = map[string]any{}
		merged["rule-providers"] = providersMap
	}
	for _, s := range specs {
		providersMap[s.Name] = map[string]any{
			"type":     "file",
			"behavior": s.Behavior,
			"format":   "mrs",
			"path":     filepath.ToSlash(p.RuleFile(s.Name)),
		}
	}

	// Override bypass-rule-set on every listener (single-region replacement).
	if ipProvider == "" {
		warnings = append(warnings, "region "+region+": no ipcidr provider; bypass-rule-set not overridden")
	} else {
		listeners, ok := merged["listeners"].([]any)
		if !ok || len(listeners) == 0 {
			warnings = append(warnings, "region bypass: listeners list missing or has an unexpected shape; bypass-rule-set override skipped")
		} else {
			for _, l := range listeners {
				if lm, ok := l.(map[string]any); ok {
					setBypassRuleSet(lm, ipProvider)
				}
			}
		}
	}

	// Append the region's DIRECT rules before the trailing MATCH so they are
	// evaluated before the final proxy fallback. Idempotent: a rule line that
	// already exists is not duplicated.
	rules, present := merged["rules"]
	if !present {
		rules = []any{}
	}
	list, ok := rules.([]any)
	if !ok {
		warnings = append(warnings, "region rules: rules list has an unexpected shape; DIRECT injection skipped")
		return warnings, nil
	}
	exists := make(map[string]bool, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			exists[strings.TrimSpace(s)] = true
		}
	}
	var add []string
	for _, s := range specs {
		line := "RULE-SET," + s.Name + ",DIRECT"
		if s.Behavior == "ipcidr" {
			line += ",no-resolve"
		}
		if !exists[line] {
			add = append(add, line)
		}
	}
	if len(add) > 0 {
		insertAt := len(list)
		for i := len(list) - 1; i >= 0; i-- {
			if s, ok := list[i].(string); ok && strings.HasPrefix(strings.TrimSpace(s), "MATCH,") {
				insertAt = i
				break
			}
		}
		out := make([]any, 0, len(list)+len(add))
		out = append(out, list[:insertAt]...)
		for _, line := range add {
			out = append(out, line)
		}
		out = append(out, list[insertAt:]...)
		merged["rules"] = out
	}
	return warnings, nil
}

// setBypassRuleSet replaces the bypass-rule-set on a listener map with the single
// region ipcidr provider. The local/shared scopes are only rewritten when they
// already carry a bypass-rule-set (the default fragment sets it at the top level
// only), so no new fields are invented.
func setBypassRuleSet(lm map[string]any, provider string) {
	lm["bypass-rule-set"] = []any{provider}
	for _, scope := range []string{"local", "shared"} {
		sub, ok := lm[scope].(map[string]any)
		if !ok {
			continue
		}
		if _, had := sub["bypass-rule-set"]; had {
			sub["bypass-rule-set"] = []any{provider}
		}
	}
}

// injectRegionDNS rewrites the direct-side DNS for a non-cn region. The
// static dns.yaml defaults are cn-flavored; without this, an overseas user
// who switched the bypass region would still resolve node domains through
// plaintext 223.5.5.5/119.29.29.29 and direct domains through AliDNS/DNSPod
// DoH. Only the known cn defaults are rewritten: a user custom.yaml that
// deliberately sets its own resolvers keeps them, except the exact cn
// default DoH pair in nameserver-policy (injected for custom direct rules),
// which follows the region. The #PROXY overseas DoH in nameserver and the
// Play policy entries are untouched.
func injectRegionDNS(merged map[string]any, region string) {
	dns, ok := merged["dns"].(map[string]any)
	if !ok {
		return
	}
	bootstrap := regionx.BootstrapDNS(region)
	for _, key := range []string{"default-nameserver", "proxy-server-nameserver"} {
		if isStringList(dns[key], regionx.BootstrapDNS("cn")) {
			dns[key] = toAnyList(bootstrap)
		}
	}
	policy, _ := dns["nameserver-policy"].(map[string]any)
	if policy == nil {
		policy = map[string]any{}
		dns["nameserver-policy"] = policy
	}
	// cn_domain no longer decides direct routing outside cn; its domestic
	// DoH policy goes away with it.
	delete(policy, "rule-set:cn_domain")
	// Custom direct rules were injected earlier with the cn DoH pair.
	for key, value := range policy {
		if isStringList(value, regionx.DirectDoH("cn")) {
			policy[key] = toAnyList(regionx.DirectDoH(region))
		}
	}
	// The region's own domain rule-sets resolve via direct overseas DoH so
	// local domains get local CDN answers.
	for _, spec := range regionx.Providers(region) {
		if spec.Behavior != "domain" {
			continue
		}
		key := "rule-set:" + spec.Name
		if _, exists := policy[key]; !exists {
			policy[key] = toAnyList(regionx.DirectDoH(region))
		}
	}
}

func toAnyList(items []string) []any {
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = item
	}
	return out
}

// isStringList reports whether value is a YAML list of exactly want, in order.
func isStringList(value any, want []string) bool {
	list, ok := value.([]any)
	if !ok || len(list) != len(want) {
		return false
	}
	for i, item := range list {
		s, ok := item.(string)
		if !ok || s != want[i] {
			return false
		}
	}
	return true
}
