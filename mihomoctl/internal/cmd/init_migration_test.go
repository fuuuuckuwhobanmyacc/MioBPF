package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/paths"
)

const oldRulesForInit = `rule-providers:
  cn_domain:
    type: file
    path: "/data/adb/mihomo-ebpf/rules/cn_domain.mrs"
rules:
  - DOMAIN-SUFFIX,keep.example,DIRECT
  - RULE-SET,cn_domain,DIRECT
  - MATCH,PROXY
`

const oldDNSForInit = `dns:
  nameserver-policy:
    "+.keep.example":
      - https://keep.example/dns-query
    rule-set:cn_domain:
      - https://dns.alidns.com/dns-query
`

func TestInitMigratesPlayExceptionsIdempotently(t *testing.T) {
	root := t.TempDir()
	moduleDir := filepath.Join("..", "..", "..", "module")
	t.Setenv("MIHOMO_DEV_ROOT", "")
	t.Setenv("MIHOMO_MODULE_DIR", moduleDir)
	t.Setenv("MIHOMO_DATA_DIR", filepath.Join(root, "data"))
	t.Setenv("MIHOMO_RUNTIME_DIR", filepath.Join(root, "runtime"))

	first, err := cmdInit(nil)
	if err != nil {
		t.Fatalf("first init: %v", err)
	}
	if res, ok := first.(map[string]any)["play_migration"].(*configx.PlayMigrationResult); !ok || res == nil {
		t.Fatalf("first init did not report play_migration")
	} else if len(res.RulesAdded) != 0 || len(res.DNSAdded) != 0 {
		t.Fatalf("fresh install should not need Play migration: %+v", res)
	}

	p := paths.Load()
	if err := os.WriteFile(p.ConfigFragment("rules.yaml"), []byte(oldRulesForInit), 0o600); err != nil {
		t.Fatalf("write old rules: %v", err)
	}
	if err := os.WriteFile(p.ConfigFragment("dns.yaml"), []byte(oldDNSForInit), 0o600); err != nil {
		t.Fatalf("write old dns: %v", err)
	}

	second, err := cmdInit(nil)
	if err != nil {
		t.Fatalf("second init: %v", err)
	}
	res, ok := second.(map[string]any)["play_migration"].(*configx.PlayMigrationResult)
	if !ok || res == nil {
		t.Fatalf("second init did not report play_migration")
	}
	if len(res.RulesAdded) != 8 || len(res.DNSAdded) != 8 {
		t.Fatalf("unexpected migration counts: %+v", res)
	}

	rules := readInitFile(t, p.ConfigFragment("rules.yaml"))
	if !strings.Contains(rules, "DOMAIN-SUFFIX,xn--ngstr-lra8j.com,PROXY") ||
		!strings.Contains(rules, "DOMAIN-SUFFIX,googleapis.com,PROXY") ||
		!strings.Contains(rules, "DOMAIN-SUFFIX,keep.example,DIRECT") {
		t.Fatalf("rules.yaml was not migrated correctly:\n%s", rules)
	}
	dns := readInitFile(t, p.ConfigFragment("dns.yaml"))
	if !strings.Contains(dns, `"+.xn--ngstr-lra8j.com":`) ||
		!strings.Contains(dns, `"+.gvt3.com":`) ||
		!strings.Contains(dns, `"+.gvt0.com":`) ||
		!strings.Contains(dns, `"+.googleusercontent.com":`) ||
		!strings.Contains(dns, `"+.keep.example":`) {
		t.Fatalf("dns.yaml was not migrated correctly:\n%s", dns)
	}

	third, err := cmdInit(nil)
	if err != nil {
		t.Fatalf("third init: %v", err)
	}
	res, ok = third.(map[string]any)["play_migration"].(*configx.PlayMigrationResult)
	if !ok || res == nil {
		t.Fatalf("third init did not report play_migration")
	}
	if len(res.RulesAdded) != 0 || len(res.DNSAdded) != 0 {
		t.Fatalf("third init should be a no-op: %+v", res)
	}
}

func readInitFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}
