package configx

import (
	"fmt"

	"mihomoctl/internal/androidnet"
	"mihomoctl/internal/paths"
)

// injectSystemDNSPolicy adds the last Android mobile DNS
// selection for operator-private 3GPP names. The state is deliberately separate
// from config/dns.yaml so a Wi-Fi/LTE change neither edits user config nor
// requires the state to be persisted in subscription fragments.
func injectSystemDNSPolicy(merged map[string]any, p paths.Paths) []string {
	state, exists, err := androidnet.LoadPolicyState(p.SystemDNSPolicyState())
	if err != nil {
		return []string{fmt.Sprintf("system DNS policy: %v; ignored", err)}
	}
	if !exists || !state.Usable() {
		return nil
	}
	if collisions := proxyNameCollisions(merged, state); len(collisions) > 0 {
		return []string{fmt.Sprintf("system DNS policy: interface name collides with proxy/group %q; +.3gppnetwork.org injection skipped", collisions[0])}
	}
	dns, _ := merged["dns"].(map[string]any)
	if dns == nil {
		dns = map[string]any{}
		merged["dns"] = dns
	}
	policy, _ := dns["nameserver-policy"].(map[string]any)
	if policy == nil {
		policy = map[string]any{}
		dns["nameserver-policy"] = policy
	}
	servers := make([]any, len(state.Nameservers))
	for i, server := range state.Nameservers {
		servers[i] = server
	}
	policy[androidnet.ThreeGPPDomainPolicy] = servers
	return nil
}

func proxyNameCollisions(merged map[string]any, state androidnet.PolicyState) []string {
	ifaces := map[string]bool{}
	for _, server := range state.Nameservers {
		if iface := androidnet.NameserverInterface(server); iface != "" {
			ifaces[iface] = true
		}
	}
	if len(ifaces) == 0 {
		return nil
	}
	names := map[string]bool{}
	collectNamedMaps := func(key string) {
		if items, ok := merged[key].([]any); ok {
			for _, item := range items {
				if m, ok := item.(map[string]any); ok {
					if name, ok := m["name"].(string); ok {
						names[name] = true
					}
				}
			}
		}
	}
	collectNamedMaps("proxy-groups")
	collectNamedMaps("proxies")
	if providers, ok := merged["proxy-providers"].(map[string]any); ok {
		for name := range providers {
			names[name] = true
		}
	}
	var out []string
	for iface := range ifaces {
		if names[iface] {
			out = append(out, iface)
		}
	}
	return out
}
