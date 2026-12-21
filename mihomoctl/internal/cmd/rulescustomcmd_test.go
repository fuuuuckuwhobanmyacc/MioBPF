package cmd

import (
	"os"
	"strings"
	"testing"

	"mihomoctl/internal/customrules"
	"mihomoctl/internal/paths"
)

func TestCustomRulesListEmpty(t *testing.T) {
	setAutostartTestEnv(t)
	got, err := cmdRules([]string{"custom", "list"})
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	if m["count"].(int) != 0 || m["enabled_count"].(int) != 0 || m["schema"].(int) != customrules.SchemaVersion {
		t.Fatalf("empty list = %#v", m)
	}
	if rules, ok := m["rules"].([]customrules.Rule); !ok || len(rules) != 0 {
		t.Fatalf("rules should be an empty slice, got %#v", m["rules"])
	}
}

func TestCustomRulesApplyRequiresStdinAndValidJSON(t *testing.T) {
	setAutostartTestEnv(t)
	if _, err := cmdRulesWithStdin([]string{"custom", "apply"}, nil); err == nil {
		t.Fatal("apply without --stdin must fail")
	}
	if _, err := cmdRulesWithStdin([]string{"custom", "apply", "--stdin"}, nil); err == nil {
		t.Fatal("apply without stdin reader must fail")
	}
	bad := []string{
		`{not json`,
		`{"schema":1,"rules":[],"extra":1}`,
		`{"schema":2,"rules":[]}`,
		`{"schema":1,"rules":[]} trailing`,
		`{"schema":1,"rules":[{"id":"r_0001","enabled":true,"action":"PROXY","type":"BOGUS","value":"x"}]}`,
		`{"schema":1,"rules":[{"id":"r_0001","enabled":true,"action":"PROXY","type":"DOMAIN","value":"bad domain"}]}`,
	}
	for _, body := range bad {
		if _, err := cmdRulesWithStdin([]string{"custom", "apply", "--stdin"}, strings.NewReader(body)); err == nil {
			t.Errorf("apply should reject %s", body)
		}
	}
}

func TestCustomRulesUnknownSubcommand(t *testing.T) {
	setAutostartTestEnv(t)
	if _, err := cmdRules([]string{"custom", "bogus"}); err == nil {
		t.Fatal("unknown subcommand must fail")
	}
	if _, err := cmdRules([]string{"custom", "list", "extra"}); err == nil {
		t.Fatal("extra positional arg must fail")
	}
}

func TestApplyCustomRulesRollsBackWhenBuildFails(t *testing.T) {
	setAutostartTestEnv(t)
	p := paths.Load()
	if _, err := applyCustomRules(p, []customrules.Rule{
		{ID: "r_0001", Enabled: true, Action: customrules.ActionProxy, Type: customrules.TypeDomainSuffix, Value: "example.com"},
	}); err == nil {
		t.Fatal("apply must fail when the core binary is missing")
	}
	if _, err := os.Stat(p.CustomRulesFile()); !os.IsNotExist(err) {
		t.Fatalf("custom-rules.json must be rolled back on build failure, stat err = %v", err)
	}
	if _, err := os.Stat(p.RuntimeConfig()); !os.IsNotExist(err) {
		t.Fatalf("runtime config must not be written on build failure, stat err = %v", err)
	}
}
