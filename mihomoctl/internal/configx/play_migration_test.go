package configx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomoctl/internal/paths"
)

const oldRulesFixture = `# keep top rules comment
rule-providers:
  cn_domain:
    type: file
    path: "/data/adb/mihomo-ebpf/rules/cn_domain.mrs"
rules:
  - DOMAIN-SUFFIX,keep.example,DIRECT
  # keep rule comment
  - RULE-SET,cn_domain,DIRECT
  - MATCH,PROXY
custom-top-level: keep-me
`

const oldDNSFixture = `# keep top dns comment
dns:
  enable: true
  nameserver-policy:
    "+.keep.example":
      - https://keep.example/dns-query
    rule-set:cn_domain:
      - https://dns.alidns.com/dns-query
  fake-ip-filter:
    - "*.lan"
custom-top-level: keep-me
`

func migrationTestPaths(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	p := paths.Paths{
		ModuleDir:  filepath.Join(root, "module"),
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
		CoreBin:    filepath.Join(root, "module", "bin", "mihomo"),
	}
	if err := p.EnsureDataDirs(); err != nil {
		t.Fatalf("EnsureDataDirs: %v", err)
	}
	return p
}

func writeMigrationFixtures(t *testing.T, p paths.Paths, rules, dns string) {
	t.Helper()
	if err := os.WriteFile(p.ConfigFragment("rules.yaml"), []byte(rules), 0o600); err != nil {
		t.Fatalf("write rules: %v", err)
	}
	if err := os.WriteFile(p.ConfigFragment("dns.yaml"), []byte(dns), 0o600); err != nil {
		t.Fatalf("write dns: %v", err)
	}
}

func readMigrationFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func TestMigratePlayExceptionsAddsMissingAndIsIdempotent(t *testing.T) {
	p := migrationTestPaths(t)
	writeMigrationFixtures(t, p, oldRulesFixture, oldDNSFixture)

	res, err := MigratePlayExceptions(p)
	if err != nil {
		t.Fatalf("MigratePlayExceptions: %v", err)
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", res.Warnings)
	}
	if len(res.RulesAdded) != len(playRuleExceptions) {
		t.Fatalf("rules added=%d, want %d: %v", len(res.RulesAdded), len(playRuleExceptions), res.RulesAdded)
	}
	if len(res.DNSAdded) != len(playDNSExceptions) {
		t.Fatalf("dns added=%d, want %d: %v", len(res.DNSAdded), len(playDNSExceptions), res.DNSAdded)
	}

	rules := readMigrationFile(t, p.ConfigFragment("rules.yaml"))
	cnDomainPos := strings.Index(rules, "RULE-SET,cn_domain,DIRECT")
	if cnDomainPos < 0 {
		t.Fatalf("cn_domain rule missing after migration:\n%s", rules)
	}
	for _, rule := range playRuleExceptions {
		pos := strings.Index(rules, rule)
		if pos < 0 {
			t.Fatalf("migrated rules missing %q:\n%s", rule, rules)
		}
		if pos > cnDomainPos {
			t.Fatalf("migrated rule %q was inserted after cn_domain:\n%s", rule, rules)
		}
	}
	for _, must := range []string{"# keep top rules comment", "# keep rule comment", "DOMAIN-SUFFIX,keep.example,DIRECT", "custom-top-level: keep-me"} {
		if !strings.Contains(rules, must) {
			t.Fatalf("migrated rules lost %q:\n%s", must, rules)
		}
	}
	if !strings.Contains(rules, "\n  - DOMAIN-SUFFIX,keep.example,DIRECT") {
		t.Fatalf("migrated rules were re-indented:\n%s", rules)
	}

	dns := readMigrationFile(t, p.ConfigFragment("dns.yaml"))
	cnDomainPolicyPos := strings.Index(dns, "rule-set:cn_domain:")
	if cnDomainPolicyPos < 0 {
		t.Fatalf("cn_domain nameserver-policy missing after migration:\n%s", dns)
	}
	for _, entry := range playDNSExceptions {
		needle := `"` + entry.Key + `":`
		pos := strings.Index(dns, needle)
		if pos < 0 {
			t.Fatalf("migrated DNS missing %s:\n%s", needle, dns)
		}
		if pos > cnDomainPolicyPos {
			t.Fatalf("migrated DNS %s was inserted after cn_domain:\n%s", needle, dns)
		}
	}
	for _, must := range []string{"# keep top dns comment", `"+.keep.example":`, "https://keep.example/dns-query", "fake-ip-filter:", `"*.lan"`, "custom-top-level: keep-me"} {
		if !strings.Contains(dns, must) {
			t.Fatalf("migrated dns lost %q:\n%s", must, dns)
		}
	}
	if !strings.Contains(dns, "\n    \"+.keep.example\":") {
		t.Fatalf("migrated dns was re-indented:\n%s", dns)
	}

	rulesBefore, dnsBefore := rules, dns
	res, err = MigratePlayExceptions(p)
	if err != nil {
		t.Fatalf("second MigratePlayExceptions: %v", err)
	}
	if len(res.RulesAdded) != 0 || len(res.DNSAdded) != 0 || len(res.Warnings) != 0 {
		t.Fatalf("second migration was not a no-op: %+v", res)
	}
	if got := readMigrationFile(t, p.ConfigFragment("rules.yaml")); got != rulesBefore {
		t.Fatalf("second migration changed rules.yaml")
	}
	if got := readMigrationFile(t, p.ConfigFragment("dns.yaml")); got != dnsBefore {
		t.Fatalf("second migration changed dns.yaml")
	}
}

func TestMigratePlayExceptionsPreservesExistingPlayValues(t *testing.T) {
	p := migrationTestPaths(t)
	rules := strings.Replace(oldRulesFixture, "  - RULE-SET,cn_domain,DIRECT", "  - DOMAIN-SUFFIX,gvt0.com,PROXY\n  - RULE-SET,cn_domain,DIRECT", 1)
	dns := strings.Replace(oldDNSFixture, "  nameserver-policy:\n", "  nameserver-policy:\n    \"+.gvt1.com\":\n      - https://custom.example/dns-query\n", 1)
	writeMigrationFixtures(t, p, rules, dns)

	res, err := MigratePlayExceptions(p)
	if err != nil {
		t.Fatalf("MigratePlayExceptions: %v", err)
	}
	for _, added := range res.RulesAdded {
		if added == "DOMAIN-SUFFIX,gvt0.com,PROXY" {
			t.Fatalf("existing rule was reported as added")
		}
	}
	for _, added := range res.DNSAdded {
		if added == "+.gvt1.com" {
			t.Fatalf("existing DNS entry was reported as added")
		}
	}
	rulesOut := readMigrationFile(t, p.ConfigFragment("rules.yaml"))
	if strings.Count(rulesOut, "DOMAIN-SUFFIX,gvt0.com,PROXY") != 1 {
		t.Fatalf("existing gvt0 rule was duplicated:\n%s", rulesOut)
	}
	dnsOut := readMigrationFile(t, p.ConfigFragment("dns.yaml"))
	if strings.Count(dnsOut, `"+.gvt1.com":`) != 1 {
		t.Fatalf("existing gvt1 DNS entry was duplicated:\n%s", dnsOut)
	}
	if !strings.Contains(dnsOut, "https://custom.example/dns-query") {
		t.Fatalf("existing custom DNS servers were overwritten:\n%s", dnsOut)
	}
}

func TestMigratePlayExceptionsWarnsOnMalformedFragment(t *testing.T) {
	p := migrationTestPaths(t)
	writeMigrationFixtures(t, p, "rules: [unclosed\n", oldDNSFixture)

	res, err := MigratePlayExceptions(p)
	if err != nil {
		t.Fatalf("malformed fragment should be a warning, got error: %v", err)
	}
	if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0], "rules.yaml") {
		t.Fatalf("expected rules.yaml warning, got %v", res.Warnings)
	}
	if got := readMigrationFile(t, p.ConfigFragment("rules.yaml")); got != "rules: [unclosed\n" {
		t.Fatalf("malformed rules.yaml was modified: %q", got)
	}
	if len(res.DNSAdded) == 0 {
		t.Fatalf("valid dns.yaml should still be migrated")
	}
}

// TestPlayRuleAndDNSExceptionsMatch guards against the two exception lists
// drifting: every DOMAIN-SUFFIX,xxx,PROXY Play rule must have a matching
// nameserver-policy key, and vice versa.
func TestPlayRuleAndDNSExceptionsMatch(t *testing.T) {
	ruleKeys := map[string]bool{}
	for _, rule := range playRuleExceptions {
		key, ok := playRuleToDNSPolicyKey(rule)
		if !ok {
			t.Fatalf("play rule %q is not a DOMAIN-SUFFIX,...,PROXY rule", rule)
		}
		if ruleKeys[key] {
			t.Fatalf("duplicate play rule key %q", key)
		}
		ruleKeys[key] = true
	}
	dnsKeys := map[string]bool{}
	for _, entry := range playDNSExceptions {
		if dnsKeys[entry.Key] {
			t.Fatalf("duplicate DNS exception key %q", entry.Key)
		}
		dnsKeys[entry.Key] = true
	}
	for key := range ruleKeys {
		if !dnsKeys[key] {
			t.Errorf("play rule %q has no nameserver-policy exception", key)
		}
	}
	for key := range dnsKeys {
		if !ruleKeys[key] {
			t.Errorf("nameserver-policy %q has no matching play rule", key)
		}
	}
	if len(ruleKeys) != 8 {
		t.Fatalf("play exceptions = %d, want 8", len(ruleKeys))
	}
}

// TestDefaultDNSHasAllPlayExceptions ensures the shipped defaults dns.yaml
// already carries every exception, so fresh installs do not rely on init
// migration to add them.
func TestDefaultDNSHasAllPlayExceptions(t *testing.T) {
	root := findRepoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "module", "defaults", "dns.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range playDNSExceptions {
		if !strings.Contains(string(data), `"`+entry.Key+`"`) {
			t.Errorf("defaults dns.yaml is missing %q", entry.Key)
		}
	}
}

func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// module/defaults sits at the repo root, one level above the Go module
	// directory that contains go.mod.
	for i := 0; i < 8; i++ {
		if _, err := os.Stat(filepath.Join(dir, "module", "defaults", "dns.yaml")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Fatalf("module/defaults/dns.yaml not found above %s", dir)
	return ""
}
