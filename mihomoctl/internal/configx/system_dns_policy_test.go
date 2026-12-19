package configx

import (
	"strings"
	"testing"

	"mihomoctl/internal/androidnet"
)

func TestInjectSystemDNSPolicyIntoRuntimeOnly(t *testing.T) {
	p := migrationTestPaths(t)
	state := androidnet.PolicyState{
		Version:   1,
		Source:    "ims",
		NetworkID: 102,
		Interface: "rmnet_data2",
		DNS:       []string{"2408:8662::1", "2408:8663::1"},
		Nameservers: []string{
			"udp://[2408:8662::1]:53#rmnet_data2",
			"udp://[2408:8663::1]:53#rmnet_data2",
		},
	}
	if err := androidnet.SavePolicyState(p.SystemDNSPolicyState(), state); err != nil {
		t.Fatal(err)
	}
	merged := map[string]any{
		"dns": map[string]any{
			"nameserver-policy": map[string]any{"+.keep.example": []any{"https://keep.example/dns-query"}},
		},
		"proxy-groups": []any{map[string]any{"name": "PROXY"}},
	}
	if warnings := injectSystemDNSPolicy(merged, p); len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	policy := merged["dns"].(map[string]any)["nameserver-policy"].(map[string]any)
	servers, ok := policy[androidnet.ThreeGPPDomainPolicy].([]any)
	if !ok || len(servers) != 2 || servers[0] != state.Nameservers[0] {
		t.Fatalf("3gpp policy not injected: %v", policy)
	}
	if policy["+.keep.example"] == nil {
		t.Fatal("existing nameserver-policy was lost")
	}
}

func TestInjectSystemDNSPolicySkipsInterfaceCollidingWithProxyGroup(t *testing.T) {
	p := migrationTestPaths(t)
	state := androidnet.PolicyState{
		Version:     1,
		Source:      "ims",
		NetworkID:   102,
		Interface:   "PROXY",
		DNS:         []string{"2408:8663::1"},
		Nameservers: []string{"udp://[2408:8663::1]:53#PROXY"},
	}
	if err := androidnet.SavePolicyState(p.SystemDNSPolicyState(), state); err != nil {
		t.Fatal(err)
	}
	merged := map[string]any{
		"dns":          map[string]any{"nameserver-policy": map[string]any{}},
		"proxy-groups": []any{map[string]any{"name": "PROXY"}},
	}
	warnings := injectSystemDNSPolicy(merged, p)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "collides") {
		t.Fatalf("collision warning=%v", warnings)
	}
	policy := merged["dns"].(map[string]any)["nameserver-policy"].(map[string]any)
	if len(policy) != 0 {
		t.Fatalf("colliding interface must not be injected: %v", policy)
	}
}
