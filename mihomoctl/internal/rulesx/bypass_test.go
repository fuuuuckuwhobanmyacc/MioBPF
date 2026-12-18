package rulesx

import (
	"os"
	"testing"
)

func TestParseBypassRuleSets(t *testing.T) {
	data := []byte(`listeners:
  - name: ebpf-inbound
    type: ebpf
    bypass-rule-set: [cn_ip]
    local:
      bypass-rule-set: ["rule-set:local_set"]
    shared:
      bypass-rule-set:
        - shared_set
  - name: another
    type: ebpf
    bypass-rule-set: []
`)
	got, err := parseBypassRuleSets(data)
	if err != nil {
		t.Fatalf("parseBypassRuleSets: %v", err)
	}
	for _, name := range []string{"cn_ip", "local_set", "shared_set"} {
		if !got[name] {
			t.Fatalf("missing bypass rule set %q in %#v", name, got)
		}
	}
	if got["another"] || got[""] {
		t.Fatalf("unexpected bypass rule set in %#v", got)
	}
}

func TestParseBypassRuleSetsRejectsInvalidYAML(t *testing.T) {
	if _, err := parseBypassRuleSets([]byte("listeners: [unclosed\n")); err == nil {
		t.Fatalf("invalid YAML accepted")
	}
}

func TestLoadBypassRuleSetsUnionsRuntimeAndFragment(t *testing.T) {
	p := ruleTestPaths(t)
	runtime := []byte(`listeners:
  - type: ebpf
    bypass-rule-set: [cn_ip]
`)
	fragment := []byte(`listeners:
  - type: ebpf
    bypass-rule-set: [cn_domain]
`)
	if err := os.WriteFile(p.RuntimeConfig(), runtime, 0o600); err != nil {
		t.Fatalf("write runtime config: %v", err)
	}
	if err := os.WriteFile(p.ConfigFragment("inbound.yaml"), fragment, 0o600); err != nil {
		t.Fatalf("write inbound fragment: %v", err)
	}
	got, err := loadBypassRuleSets(p)
	if err != nil {
		t.Fatalf("loadBypassRuleSets: %v", err)
	}
	if !got["cn_ip"] || !got["cn_domain"] {
		t.Fatalf("union missing entries: %#v", got)
	}
}
