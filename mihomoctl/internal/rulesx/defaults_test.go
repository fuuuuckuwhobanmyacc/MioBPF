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
