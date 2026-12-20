package rulesx

import (
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestDefaultConfigPlayExceptions(t *testing.T) {
	defaults := filepath.Join("..", "..", "..", "module", "defaults")

	rulesYAML := string(readFile(t, filepath.Join(defaults, "rules.yaml")))
	var rulesDoc struct {
		RuleProviders map[string]struct {
			Type string `yaml:"type"`
			Path string `yaml:"path"`
		} `yaml:"rule-providers"`
	}
	if err := yaml.Unmarshal([]byte(rulesYAML), &rulesDoc); err != nil {
		t.Fatalf("parse default rules.yaml: %v", err)
	}
	for _, name := range []string{"cn_ip", "cn_domain"} {
		rp, ok := rulesDoc.RuleProviders[name]
		if !ok {
			t.Errorf("default rules.yaml is missing rule-provider %q", name)
			continue
		}
		if rp.Type != "file" {
			t.Errorf("rule-provider %q type=%q, want file", name, rp.Type)
		}
		if !strings.Contains(rp.Path, "__DATA_DIR__/rules/"+name+".mrs") {
			t.Errorf("rule-provider %q path=%q does not use the install-time data directory placeholder", name, rp.Path)
		}
	}
	cnDomainRule := "RULE-SET,cn_domain,DIRECT"
	cnDomainPos := strings.Index(rulesYAML, cnDomainRule)
	if cnDomainPos < 0 {
		t.Fatalf("default rules.yaml is missing %q", cnDomainRule)
	}
	playDomains := []string{
		"xn--ngstr-lra8j.com",
		"googleapis.cn",
		"gvt0.com",
		"gvt1.com",
		"gvt2.com",
		"gvt3.com",
		"googleusercontent.com",
		"googleapis.com",
	}
	for _, domain := range playDomains {
		rule := "DOMAIN-SUFFIX," + domain + ",PROXY"
		pos := strings.Index(rulesYAML, rule)
		if pos < 0 {
			t.Errorf("default rules.yaml is missing %q", rule)
			continue
		}
		if pos > cnDomainPos {
			t.Errorf("%q must be before %q", rule, cnDomainRule)
		}
	}

	dnsYAML := string(readFile(t, filepath.Join(defaults, "dns.yaml")))
	cnDomainPolicyPos := strings.Index(dnsYAML, "rule-set:cn_domain:")
	if cnDomainPolicyPos < 0 {
		t.Fatalf("default dns.yaml is missing nameserver-policy rule-set:cn_domain")
	}
	playDNSPolicies := []string{
		`"+.xn--ngstr-lra8j.com":`,
		`"+.googleapis.cn":`,
		`"+.googleapis.com":`,
		`"+.gvt1.com":`,
		`"+.gvt2.com":`,
		`"+.gvt3.com":`,
	}
	for _, policy := range playDNSPolicies {
		pos := strings.Index(dnsYAML, policy)
		if pos < 0 {
			t.Errorf("default dns.yaml is missing nameserver-policy %s", policy)
			continue
		}
		if pos > cnDomainPolicyPos {
			t.Errorf("nameserver-policy %s must be before rule-set:cn_domain:", policy)
		}
	}
	if strings.Contains(dnsYAML, "\n    - rule-set:cn_domain") {
		t.Errorf("default fake-ip-filter must not contain cn_domain")
	}
	var dnsDoc struct {
		DNS struct {
			FakeIPFilter []string `yaml:"fake-ip-filter"`
		} `yaml:"dns"`
	}
	if err := yaml.Unmarshal([]byte(dnsYAML), &dnsDoc); err != nil {
		t.Fatalf("parse default dns.yaml: %v", err)
	}
	for _, filter := range dnsDoc.DNS.FakeIPFilter {
		for _, token := range []string{
			"services.googleapis.cn",
			"xn--ngstr-lra8j.com",
			"play-fe.googleapis.com",
			"rule-set:cn_domain",
		} {
			if strings.Contains(filter, token) {
				t.Errorf("default fake-ip-filter unexpectedly contains %q: %q", token, filter)
			}
		}
	}

	inboundYAML := string(readFile(t, filepath.Join(defaults, "inbound.yaml")))
	for _, want := range []string{
		"bypass-rule-set: [cn_ip]",
		"data-plane: cgroup",
		"dns-mode: hijack",
	} {
		if !strings.Contains(inboundYAML, want) {
			t.Errorf("default inbound.yaml is missing %q", want)
		}
	}
}

// TestDefaultDNSDoesNotMixOverseasAndDomesticResolvers locks the resolver
// jurisdiction boundary. mihomo's matchPolicy is first-match and batchExchange
// races every entry in the chosen list (NXDOMAIN counts as a response), so the
// global nameserver list must stay proxy-only; a domestic fallback list would
// let a fast domestic answer race an overseas query.
func TestDefaultDNSDoesNotMixOverseasAndDomesticResolvers(t *testing.T) {
	defaults := filepath.Join("..", "..", "..", "module", "defaults")
	data := readFile(t, filepath.Join(defaults, "dns.yaml"))

	var raw struct {
		DNS map[string]any `yaml:"dns"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		t.Fatalf("parse default dns.yaml: %v", err)
	}
	for _, key := range []string{"fallback", "direct-nameserver"} {
		if _, exists := raw.DNS[key]; exists {
			t.Errorf("default dns.yaml must not configure dns.%s: overseas and domestic resolvers could race", key)
		}
	}

	var doc struct {
		DNS struct {
			EnhancedMode string   `yaml:"enhanced-mode"`
			IPv6         bool     `yaml:"ipv6"`
			Nameserver   []string `yaml:"nameserver"`
		} `yaml:"dns"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse default dns.yaml resolvers: %v", err)
	}
	if doc.DNS.EnhancedMode != "redir-host" {
		t.Errorf("default enhanced-mode=%q, want redir-host", doc.DNS.EnhancedMode)
	}
	if !doc.DNS.IPv6 {
		t.Error("default dns.ipv6 must be true so direct/cn_domain/3gpp paths can receive AAAA")
	}
	if len(doc.DNS.Nameserver) == 0 {
		t.Fatal("default dns.yaml has no global nameserver")
	}
	domestic := []string{
		"223.5.5.5", "223.6.6.6", "119.29.29.29", "114.114.114.114",
		"dns.alidns.com", "doh.pub", "doh.360.cn", "dns.114dns.com",
	}
	for _, server := range doc.DNS.Nameserver {
		at := strings.Index(server, "#")
		if !strings.Contains(server, "://") || at < 0 {
			t.Errorf("global nameserver %q must be a proxy-routed DoH/DoT URL with #PROXY", server)
			continue
		}
		fragments := strings.Split(server[at+1:], "&")
		hasProxy, disablesAAAA := false, false
		for _, fragment := range fragments {
			switch fragment {
			case "PROXY":
				hasProxy = true
			case "disable-qtype-28=true", "disable-ipv6=true":
				disablesAAAA = true
			}
		}
		if !hasProxy {
			t.Errorf("global nameserver %q is not routed through #PROXY", server)
		}
		if disablesAAAA {
			t.Errorf("default global dual-stack is ON: global proxy nameserver %q must not carry an AAAA filter", server)
		}
		for _, token := range domestic {
			if strings.Contains(strings.ToLower(server), token) {
				t.Errorf("global nameserver %q mixes in domestic resolver %q; overseas queries could leak or race", server, token)
			}
		}
	}
	// The explicit Google Play policies use the same proxy-routed DoH pair.
	// v1.1.1 makes global dual-stack (overseas AAAA) the default, so none of
	// the #PROXY entries may start with an AAAA filter; the user can still turn
	// the switch off later with `mihomoctl dns ipv6 off`.
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, "://") && strings.Contains(line, "#PROXY") {
			if strings.Contains(line, "disable-qtype-28=true") || strings.Contains(line, "disable-ipv6=true") {
				t.Errorf("proxy nameserver %q must not carry an AAAA filter in the default dual-stack-ON config", strings.TrimSpace(line))
			}
		}
	}
}
