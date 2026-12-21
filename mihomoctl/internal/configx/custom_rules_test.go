package configx

import (
	"os"
	"strings"
	"testing"

	"mihomoctl/internal/customrules"
	"mihomoctl/internal/paths"
)

func testPaths(t *testing.T) paths.Paths {
	t.Helper()
	return paths.Paths{DataDir: t.TempDir()}
}

func baseMerged() map[string]any {
	return map[string]any{
		"rules": []any{
			"DOMAIN-SUFFIX,googleapis.com,PROXY",
			"RULE-SET,cn_domain,DIRECT",
			"MATCH,PROXY",
		},
		"dns": map[string]any{
			"nameserver": []any{
				"https://dns.google/dns-query#PROXY",
				"https://cloudflare-dns.com/dns-query#PROXY",
			},
			"nameserver-policy": map[string]any{
				"+.googleapis.com": []any{
					"https://dns.google/dns-query#PROXY",
					"https://cloudflare-dns.com/dns-query#PROXY",
				},
				"rule-set:cn_domain": []any{
					"https://dns.alidns.com/dns-query",
					"https://doh.pub/dns-query",
				},
			},
		},
	}
}

func TestInjectCustomRulesOrderAndDNS(t *testing.T) {
	p := testPaths(t)
	err := customrules.Save(p, &customrules.File{Schema: customrules.SchemaVersion, Rules: []customrules.Rule{
		{ID: "r_0001", Enabled: true, Action: customrules.ActionProxy, Type: customrules.TypeDomainSuffix, Value: "example.com"},
		{ID: "r_0002", Enabled: true, Action: customrules.ActionDirect, Type: customrules.TypeDomain, Value: "direct.example"},
		{ID: "r_0003", Enabled: false, Action: customrules.ActionProxy, Type: customrules.TypeDomainSuffix, Value: "disabled.example"},
		{ID: "r_0004", Enabled: true, Action: customrules.ActionReject, Type: customrules.TypeDomainSuffix, Value: "ads.example"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	merged := baseMerged()
	warnings, err := injectCustomRules(merged, p)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	rules := merged["rules"].([]any)
	wantPrefix := []string{
		"DOMAIN-SUFFIX,example.com,PROXY",
		"DOMAIN,direct.example,DIRECT",
		"DOMAIN-SUFFIX,ads.example,REJECT",
	}
	if len(rules) != len(wantPrefix)+3 {
		t.Fatalf("rules = %v", rules)
	}
	for i, want := range wantPrefix {
		if rules[i] != want {
			t.Errorf("rules[%d] = %v, want %q", i, rules[i], want)
		}
	}
	if rules[3] != "DOMAIN-SUFFIX,googleapis.com,PROXY" {
		t.Errorf("default rules must follow custom rules, got %v", rules[3])
	}

	policy := merged["dns"].(map[string]any)["nameserver-policy"].(map[string]any)
	proxyVals := policy["+.example.com"].([]any)
	if len(proxyVals) != 2 || proxyVals[0] != "https://dns.google/dns-query#PROXY" {
		t.Fatalf("proxy suffix policy = %v", proxyVals)
	}
	directVals := policy["direct.example"].([]any)
	if len(directVals) != 2 || directVals[0] != "https://dns.alidns.com/dns-query" {
		t.Fatalf("direct domain policy = %v", directVals)
	}
	if _, ok := policy["+.disabled.example"]; ok {
		t.Error("disabled rule must not be injected")
	}
	if _, ok := policy["+.ads.example"]; ok {
		t.Error("REJECT rule must not add a DNS policy")
	}
	if _, ok := policy["+.googleapis.com"]; !ok {
		t.Error("existing dns.yaml policy was lost")
	}
	if _, ok := policy["rule-set:cn_domain"]; !ok {
		t.Error("cn_domain policy was lost")
	}
}

func TestInjectCustomRulesDualStackOff(t *testing.T) {
	p := testPaths(t)
	if err := customrules.Save(p, &customrules.File{Schema: customrules.SchemaVersion, Rules: []customrules.Rule{
		{ID: "r_0001", Enabled: true, Action: customrules.ActionProxy, Type: customrules.TypeDomainSuffix, Value: "proxy.example"},
		{ID: "r_0002", Enabled: true, Action: customrules.ActionDirect, Type: customrules.TypeDomainSuffix, Value: "direct.example"},
	}}); err != nil {
		t.Fatal(err)
	}
	merged := baseMerged()
	merged["dns"].(map[string]any)["nameserver"] = []any{
		"https://dns.google/dns-query#PROXY&disable-qtype-28=true",
		"https://cloudflare-dns.com/dns-query#PROXY&disable-qtype-28=true",
	}
	if _, err := injectCustomRules(merged, p); err != nil {
		t.Fatal(err)
	}
	policy := merged["dns"].(map[string]any)["nameserver-policy"].(map[string]any)
	for _, v := range policy["+.proxy.example"].([]any) {
		if !strings.HasSuffix(v.(string), "&disable-qtype-28=true") {
			t.Errorf("proxy entry %v missing AAAA filter when dual-stack is OFF", v)
		}
	}
	for _, v := range policy["+.direct.example"].([]any) {
		if strings.Contains(v.(string), "disable-qtype-28") {
			t.Errorf("direct entry %v must not carry the proxy AAAA filter", v)
		}
	}
}

func TestInjectCustomRulesOverridesSameKey(t *testing.T) {
	p := testPaths(t)
	if err := customrules.Save(p, &customrules.File{Schema: customrules.SchemaVersion, Rules: []customrules.Rule{
		{ID: "r_0001", Enabled: true, Action: customrules.ActionDirect, Type: customrules.TypeDomainSuffix, Value: "googleapis.com"},
	}}); err != nil {
		t.Fatal(err)
	}
	merged := baseMerged()
	if _, err := injectCustomRules(merged, p); err != nil {
		t.Fatal(err)
	}
	policy := merged["dns"].(map[string]any)["nameserver-policy"].(map[string]any)
	got := policy["+.googleapis.com"].([]any)
	if len(got) != 2 || got[0] != "https://dns.alidns.com/dns-query" {
		t.Fatalf("user rule must override Play DNS key, got %v", got)
	}
	rules := merged["rules"].([]any)
	if rules[0] != "DOMAIN-SUFFIX,googleapis.com,DIRECT" {
		t.Fatalf("user rule must precede Play rule, got %v", rules)
	}
}

func TestInjectCustomRulesKeeps3GPPAndRejectsUser3GPP(t *testing.T) {
	p := testPaths(t)
	if err := customrules.Save(p, &customrules.File{Schema: customrules.SchemaVersion, Rules: []customrules.Rule{
		{ID: "r_0001", Enabled: true, Action: customrules.ActionProxy, Type: customrules.TypeDomainSuffix, Value: "example.com"},
	}}); err != nil {
		t.Fatal(err)
	}
	merged := baseMerged()
	merged["dns"].(map[string]any)["nameserver-policy"].(map[string]any)["+.3gppnetwork.org"] = []any{"192.0.0.1"}
	if _, err := injectCustomRules(merged, p); err != nil {
		t.Fatal(err)
	}
	policy := merged["dns"].(map[string]any)["nameserver-policy"].(map[string]any)
	if got := policy["+.3gppnetwork.org"].([]any); len(got) != 1 || got[0] != "192.0.0.1" {
		t.Fatalf("3gpp policy was modified: %v", got)
	}

	// A hand-edited file with a 3gpp rule must fail the merge (fail closed).
	if err := os.WriteFile(p.CustomRulesFile(), []byte(`{"schema":1,"rules":[{"id":"r_0001","enabled":true,"action":"PROXY","type":"DOMAIN-SUFFIX","value":"3gppnetwork.org"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := injectCustomRules(baseMerged(), p); err == nil {
		t.Fatal("3gpp rule in custom-rules.json must be rejected")
	}
}

func TestInjectCustomRulesEmptyAndCorrupt(t *testing.T) {
	p := testPaths(t)
	merged := baseMerged()
	if _, err := injectCustomRules(merged, p); err != nil {
		t.Fatal(err)
	}
	if rules := merged["rules"].([]any); len(rules) != 3 || rules[0] != "DOMAIN-SUFFIX,googleapis.com,PROXY" {
		t.Fatalf("empty file must leave rules untouched: %v", rules)
	}

	if err := os.MkdirAll(p.ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.CustomRulesFile(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := injectCustomRules(baseMerged(), p); err == nil {
		t.Fatal("corrupt custom-rules.json must fail the merge")
	}
}

func TestProxyAAAAOffDetection(t *testing.T) {
	on := map[string]any{
		"nameserver": []any{"https://dns.google/dns-query#PROXY"},
		"nameserver-policy": map[string]any{
			"+.example.com": []any{"https://dns.google/dns-query#PROXY"},
		},
	}
	if proxyAAAAOff(on) {
		t.Fatal("filter-free dns must be treated as dual-stack ON")
	}
	off := map[string]any{
		"nameserver": []any{"https://dns.google/dns-query#PROXY"},
		"nameserver-policy": map[string]any{
			"+.example.com": []any{"https://dns.google/dns-query#PROXY&disable-qtype-28=true"},
		},
	}
	if !proxyAAAAOff(off) {
		t.Fatal("policy entry with filter must be treated as dual-stack OFF")
	}
	if !HasProxyAAAAFilter("https://dns.google/dns-query#PROXY&disable-qtype-28=true") {
		t.Fatal("HasProxyAAAAFilter missed disable-qtype-28=true")
	}
	if HasProxyAAAAFilter("https://dns.google/dns-query#PROXY") {
		t.Fatal("HasProxyAAAAFilter false positive")
	}
}
