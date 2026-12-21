package configx

import (
	"strings"

	"mihomoctl/internal/customrules"
	"mihomoctl/internal/paths"
)

// HasProxyAAAAFilter reports whether a resolver URL already carries the
// AAAA-suppression parameter used when the global dual-stack switch is OFF.
// Shared by cmd/dnscmd (fragment yaml.Node edits) and the merge-time custom
// rule DNS injection so the two cannot drift.
func HasProxyAAAAFilter(value string) bool {
	for _, token := range strings.Split(value, "&") {
		if token == "disable-qtype-28=true" || token == "disable-ipv6=true" {
			return true
		}
	}
	return false
}

// proxyAAAAOff mirrors cmd/dnscmd's readDNSState on a merged config: the
// dual-stack switch is OFF when any #PROXY resolver entry carries the filter.
func proxyAAAAOff(dns map[string]any) bool {
	checkList := func(v any) bool {
		items, ok := v.([]any)
		if !ok {
			return false
		}
		for _, item := range items {
			s, ok := item.(string)
			if !ok {
				continue
			}
			at := strings.Index(s, "#")
			if at < 0 || !strings.Contains(s, "://") {
				continue
			}
			isProxy := false
			for _, token := range strings.Split(s[at+1:], "&") {
				if token == "PROXY" {
					isProxy = true
					break
				}
			}
			if isProxy && HasProxyAAAAFilter(s) {
				return true
			}
		}
		return false
	}
	if dns == nil {
		return false
	}
	if checkList(dns["nameserver"]) {
		return true
	}
	if policy, ok := dns["nameserver-policy"].(map[string]any); ok {
		for _, v := range policy {
			if checkList(v) {
				return true
			}
		}
	}
	return false
}

// injectCustomRules prepends enabled custom rules to the merged rules list and
// injects their DNS upstreams into dns.nameserver-policy. It must run before
// injectSystemDNSPolicy so the dynamic +.3gppnetwork.org policy always wins
// over user rules and IMS/VoLTE stays protected.
func injectCustomRules(merged map[string]any, p paths.Paths) ([]string, error) {
	cf, err := customrules.Load(p)
	if err != nil {
		return nil, err
	}
	ruleLines := customrules.RenderRules(cf.Rules)
	if len(ruleLines) > 0 {
		existing, _ := merged["rules"].([]any)
		combined := make([]any, 0, len(ruleLines)+len(existing))
		for _, line := range ruleLines {
			combined = append(combined, line)
		}
		combined = append(combined, existing...)
		merged["rules"] = combined
	}

	dns, _ := merged["dns"].(map[string]any)
	entries, warnings := customrules.DNSPolicy(cf.Rules, proxyAAAAOff(dns))
	if len(entries) == 0 {
		return warnings, nil
	}
	if dns == nil {
		dns = map[string]any{}
		merged["dns"] = dns
	}
	policy, _ := dns["nameserver-policy"].(map[string]any)
	if policy == nil {
		policy = map[string]any{}
		dns["nameserver-policy"] = policy
	}
	for key, servers := range entries {
		vals := make([]any, len(servers))
		for i, s := range servers {
			vals[i] = s
		}
		// User rules override same-named keys from dns.yaml (e.g. Play
		// exceptions); 3gppnetwork.org is re-applied later.
		policy[key] = vals
	}
	return warnings, nil
}
