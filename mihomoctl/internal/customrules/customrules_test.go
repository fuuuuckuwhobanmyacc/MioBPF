package customrules

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomoctl/internal/paths"
)

func rule(id, action, typ, value string) Rule {
	return Rule{ID: id, Enabled: true, Action: action, Type: typ, Value: value}
}

func TestNormalizeDomainInputs(t *testing.T) {
	cases := []struct {
		in, typ, want string
	}{
		{"https://Example.COM:8443/path?q=1#frag", TypeDomainSuffix, "example.com"},
		{"http://sub.example.com/a/b", TypeDomain, "sub.example.com"},
		{"+.example.com", TypeDomainSuffix, "example.com"},
		{"*.example.com", TypeDomainSuffix, "example.com"},
		{"example.com.", TypeDomainSuffix, "example.com"},
		{"example.com:443", TypeDomain, "example.com"},
		{"  Example.com/foo  ", TypeDomainSuffix, "example.com"},
		{"api.example.com", TypeDomain, "api.example.com"},
	}
	for _, c := range cases {
		got, err := Normalize([]Rule{rule("r_0001", ActionProxy, c.typ, c.in)})
		if err != nil {
			t.Errorf("Normalize(%q): %v", c.in, err)
			continue
		}
		if got[0].Value != c.want {
			t.Errorf("Normalize(%q) = %q, want %q", c.in, got[0].Value, c.want)
		}
	}
}

func TestNormalizeRejectsBadDomains(t *testing.T) {
	bad := []string{
		"", " ", "exa mple.com", "example.com,evil", `example"com`,
		"exa*mple.com", "例子.com", "-bad.example.com", "bad-.example.com",
		"a..b", strings.Repeat("a", 64) + ".com", strings.Repeat("a.", 130) + "com",
	}
	for _, in := range bad {
		if _, err := Normalize([]Rule{rule("r_0001", ActionProxy, TypeDomainSuffix, in)}); err == nil {
			t.Errorf("Normalize(%q) should fail", in)
		}
	}
}

func TestNormalizeKeyword(t *testing.T) {
	got, err := Normalize([]Rule{rule("r_0001", ActionProxy, TypeDomainKeyword, " OpenAI ")})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Value != "openai" {
		t.Fatalf("keyword = %q", got[0].Value)
	}
	for _, in := range []string{"a", "a b", "a,b", "a*b", "a\"b", "中文", "a#b", ""} {
		if _, err := Normalize([]Rule{rule("r_0001", ActionProxy, TypeDomainKeyword, in)}); err == nil {
			t.Errorf("keyword %q should fail", in)
		}
	}
}

func TestNormalizeIP(t *testing.T) {
	cases := []struct {
		in, typ, value, wantType string
	}{
		{"1.1.1.1", TypeIPCIDR, "1.1.1.1/32", TypeIPCIDR},
		{"192.168.1.5/24", TypeIPCIDR, "192.168.1.0/24", TypeIPCIDR},
		{"2001:db8::1", TypeIPCIDR6, "2001:db8::1/128", TypeIPCIDR6},
		{"2001:db8::1/64", TypeIPCIDR6, "2001:db8::/64", TypeIPCIDR6},
		// family is detected from the value even if the caller sent the other type
		{"2001:db8::/32", TypeIPCIDR, "2001:db8::/32", TypeIPCIDR6},
		{"10.0.0.0/8", TypeIPCIDR6, "10.0.0.0/8", TypeIPCIDR},
		{"::ffff:1.2.3.4", TypeIPCIDR, "1.2.3.4/32", TypeIPCIDR},
	}
	for _, c := range cases {
		got, err := Normalize([]Rule{rule("r_0001", ActionProxy, c.typ, c.in)})
		if err != nil {
			t.Errorf("Normalize(%q): %v", c.in, err)
			continue
		}
		if got[0].Type != c.wantType || got[0].Value != c.value {
			t.Errorf("Normalize(%q) = %s %s, want %s %s", c.in, got[0].Type, got[0].Value, c.wantType, c.value)
		}
	}
	for _, in := range []string{"", "1.2.3.4/33", "not-an-ip", "1.2.3.4/24/8", "300.1.1.1"} {
		if _, err := Normalize([]Rule{rule("r_0001", ActionProxy, TypeIPCIDR, in)}); err == nil {
			t.Errorf("IP %q should fail", in)
		}
	}
}

func TestNormalizePort(t *testing.T) {
	cases := map[string]string{
		"443":       "443",
		" 8000-8080 ": "8000-8080",
		"1":         "1",
		"65535":     "65535",
	}
	for in, want := range cases {
		got, err := Normalize([]Rule{rule("r_0001", ActionProxy, TypeDSTPort, in)})
		if err != nil {
			t.Errorf("port %q: %v", in, err)
			continue
		}
		if got[0].Value != want {
			t.Errorf("port %q = %q, want %q", in, got[0].Value, want)
		}
	}
	for _, in := range []string{"", "0", "65536", "8080-8000", "80,443", "abc", "1-2-3", "443-"} {
		if _, err := Normalize([]Rule{rule("r_0001", ActionProxy, TypeDSTPort, in)}); err == nil {
			t.Errorf("port %q should fail", in)
		}
	}
}

func TestNormalizeRejectsBadFields(t *testing.T) {
	cases := [][]Rule{
		{rule("ab", ActionProxy, TypeDomain, "a.com")},                             // short id
		{rule("bad id!", ActionProxy, TypeDomain, "a.com")},                        // invalid id
		{rule("r_0001", "BAD,ACTION", TypeDomain, "a.com")},                        // bad action: comma not allowed in a group name
		{rule("r_0001", ActionProxy, "BOGUS", "a.com")},                            // bad type
		{rule("r_0001", ActionProxy, TypeDomain, "3gppnetwork.org")},               // protected
		{rule("r_0001", ActionProxy, TypeDomainSuffix, "ims.3gppnetwork.org")},     // protected suffix
		{rule("r_0001", ActionProxy, TypeDomain, "a.com"), rule("r_0001", ActionProxy, TypeDomain, "b.com")}, // dup id
		{rule("r_0001", ActionProxy, TypeDomain, "a.com"), rule("r_0002", ActionDirect, TypeDomain, "a.com")}, // conflict
		{{ID: "r_0001", Action: ActionProxy, Type: TypeDomain, Value: "a.com", Note: "line1\nline2"}},
		{{ID: "r_0001", Action: ActionProxy, Type: TypeDomain, Value: "a.com", Note: strings.Repeat("x", 201)}},
	}
	for i, rules := range cases {
		if _, err := Normalize(rules); err == nil {
			t.Errorf("case %d should fail: %+v", i, rules)
		}
	}
}

func TestNormalizeDedupesIdenticalAndCapsCount(t *testing.T) {
	got, err := Normalize([]Rule{
		rule("r_0001", ActionProxy, TypeDomainSuffix, "example.com"),
		rule("r_0002", ActionProxy, TypeDomainSuffix, "EXAMPLE.com"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "r_0001" {
		t.Fatalf("dedupe = %+v", got)
	}
	tooMany := make([]Rule, 0, MaxRules+1)
	for i := 0; i <= MaxRules; i++ {
		tooMany = append(tooMany, Rule{
			ID:      fmt.Sprintf("r_%04d", i),
			Enabled: true,
			Action:  ActionProxy,
			Type:    TypeDomain,
			Value:   fmt.Sprintf("d%d.example", i),
		})
	}
	if _, err := Normalize(tooMany); err == nil {
		t.Fatal("over-limit rules should fail")
	}
}

func TestRenderRulesOrderAndNoResolve(t *testing.T) {
	rules := []Rule{
		{ID: "r_0001", Enabled: true, Action: ActionProxy, Type: TypeDomainSuffix, Value: "example.com"},
		{ID: "r_0002", Enabled: false, Action: ActionDirect, Type: TypeDomain, Value: "off.example.com"},
		{ID: "r_0003", Enabled: true, Action: ActionDirect, Type: TypeIPCIDR, Value: "10.0.0.0/8"},
		{ID: "r_0004", Enabled: true, Action: ActionReject, Type: TypeDSTPort, Value: "443"},
		{ID: "r_0005", Enabled: true, Action: ActionDirect, Type: TypeIPCIDR6, Value: "2001:db8::/32"},
	}
	got := RenderRules(rules)
	want := []string{
		"DOMAIN-SUFFIX,example.com,PROXY",
		"IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
		"DST-PORT,443,REJECT",
		"IP-CIDR6,2001:db8::/32,DIRECT,no-resolve",
	}
	if len(got) != len(want) {
		t.Fatalf("RenderRules = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("RenderRules[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestDNSPolicyMatrix(t *testing.T) {
	rules := []Rule{
		{ID: "r_0001", Enabled: true, Action: ActionProxy, Type: TypeDomainSuffix, Value: "proxy.example"},
		{ID: "r_0002", Enabled: true, Action: ActionDirect, Type: TypeDomain, Value: "direct.example"},
		{ID: "r_0003", Enabled: true, Action: ActionReject, Type: TypeDomainSuffix, Value: "reject.example"},
		{ID: "r_0004", Enabled: true, Action: ActionProxy, Type: TypeDomainKeyword, Value: "keyword"},
		{ID: "r_0005", Enabled: true, Action: ActionProxy, Type: TypeIPCIDR, Value: "1.1.1.1/32"},
		{ID: "r_0006", Enabled: true, Action: ActionProxy, Type: TypeDSTPort, Value: "443"},
		{ID: "r_0007", Enabled: false, Action: ActionProxy, Type: TypeDomainSuffix, Value: "disabled.example"},
	}
	policy, warnings := DNSPolicy(rules, false)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if got := policy["+.proxy.example"]; len(got) != 2 || got[0] != "https://dns.google/dns-query#PROXY" || got[1] != "https://cloudflare-dns.com/dns-query#PROXY" {
		t.Fatalf("proxy suffix policy = %v", got)
	}
	if got := policy["direct.example"]; len(got) != 2 || got[0] != "https://dns.alidns.com/dns-query" || got[1] != "https://doh.pub/dns-query" {
		t.Fatalf("direct domain policy = %v", got)
	}
	for _, key := range []string{"+.reject.example", "+.disabled.example"} {
		if _, ok := policy[key]; ok {
			t.Errorf("policy must not contain %s", key)
		}
	}
	if len(policy) != 2 {
		t.Fatalf("policy keys = %v", policy)
	}

	offPolicy, _ := DNSPolicy(rules, true)
	for _, s := range offPolicy["+.proxy.example"] {
		if !strings.HasSuffix(s, AAAAFilter) {
			t.Errorf("dual-stack OFF proxy server %q missing AAAA filter", s)
		}
	}
	for _, s := range offPolicy["direct.example"] {
		if strings.Contains(s, "disable-qtype-28") {
			t.Errorf("direct server %q must not carry the proxy AAAA filter", s)
		}
	}
}

func TestDNSPolicyFirstRuleWinsOnCollision(t *testing.T) {
	rules := []Rule{
		{ID: "r_0001", Enabled: true, Action: ActionDirect, Type: TypeDomain, Value: "example.com"},
		{ID: "r_0002", Enabled: true, Action: ActionProxy, Type: TypeDomain, Value: "example.com"},
	}
	// Same (type, value) with different actions is rejected by Normalize, but
	// DNSPolicy must still keep the earlier entry if given un-normalized input.
	policy, warnings := DNSPolicy(rules, false)
	if got := policy["example.com"]; len(got) != 2 || got[0] != "https://dns.alidns.com/dns-query" {
		t.Fatalf("first rule should win, got %v", got)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected one collision warning, got %v", warnings)
	}
}

func TestDNSPolicySkips3GPP(t *testing.T) {
	policy, warnings := DNSPolicy([]Rule{
		{ID: "r_0001", Enabled: true, Action: ActionProxy, Type: TypeDomainSuffix, Value: "3gppnetwork.org"},
	}, false)
	if len(policy) != 0 {
		t.Fatalf("3gpp must not be injected: %v", policy)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected a warning, got %v", warnings)
	}
}

func TestSaveLoadRoundTripAndCorrupt(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	empty, err := Load(p)
	if err != nil || len(empty.Rules) != 0 || empty.Schema != SchemaVersion {
		t.Fatalf("missing file Load = %+v, %v", empty, err)
	}
	in := []Rule{
		{ID: "r_0001", Enabled: true, Action: ActionProxy, Type: TypeDomainSuffix, Value: "example.com", Note: "测试"},
		{ID: "r_0002", Enabled: false, Action: ActionReject, Type: TypeDSTPort, Value: "443"},
	}
	if err := Save(p, &File{Schema: SchemaVersion, Rules: in}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rules) != 2 || got.Rules[0].Value != "example.com" || got.Rules[1].Enabled {
		t.Fatalf("round trip = %+v", got)
	}
	// unknown field / bad schema / bad rule must be rejected, not silently dropped
	if err := os.WriteFile(p.CustomRulesFile(), []byte(`{"schema":1,"rules":[],"extra":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Fatal("unknown field should be rejected")
	}
	if err := os.WriteFile(p.CustomRulesFile(), []byte(`{"schema":2,"rules":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Fatal("unsupported schema should be rejected")
	}
	if err := os.WriteFile(p.CustomRulesFile(), []byte(`{"schema":1,"rules":[{"id":"r_0001","action":"PROXY","type":"DOMAIN","value":"bad domain"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Fatal("invalid rule should be rejected")
	}
}

func TestDefaultDNSMatchesRenderedUpstreams(t *testing.T) {
	// Keep ProxyDNS/DirectDNS in sync with the shipped defaults dns.yaml.
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	var data []byte
	for i := 0; i < 6; i++ {
		candidate := filepath.Join(dir, "module", "defaults", "dns.yaml")
		if b, rerr := os.ReadFile(candidate); rerr == nil {
			data = b
			break
		}
		dir = filepath.Dir(dir)
	}
	if data == nil {
		t.Skip("module/defaults/dns.yaml not found from test working directory")
	}
	text := string(data)
	for _, s := range append(append([]string{}, ProxyDNS...), DirectDNS...) {
		if !strings.Contains(text, s) {
			t.Errorf("module/defaults/dns.yaml is missing upstream %q", s)
		}
	}
}
