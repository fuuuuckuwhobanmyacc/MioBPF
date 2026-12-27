package configx

import (
	"os"
	"strings"
	"testing"

	"mihomoctl/internal/paths"
	"mihomoctl/internal/regionx"
)

func writeCorruptRegion(p paths.Paths) error {
	return os.WriteFile(p.RulesRegionState(), []byte("{not json"), 0o600)
}

// regionTestConfig builds a merged-config map shaped like the real merge output:
// one eBPF listener with the default cn bypass, the default cn providers, and a
// rules list ending in MATCH,PROXY.
func regionTestConfig() map[string]any {
	return map[string]any{
		"rule-providers": map[string]any{
			"cn_ip":     map[string]any{"type": "file", "behavior": "ipcidr", "format": "mrs", "path": "/data/rules/cn_ip.mrs"},
			"cn_domain": map[string]any{"type": "file", "behavior": "domain", "format": "mrs", "path": "/data/rules/cn_domain.mrs"},
		},
		"listeners": []any{
			map[string]any{
				"name":             "ebpf-inbound",
				"type":             "ebpf",
				"bypass-rule-set":  []any{"cn_ip"},
				"local":            map[string]any{"data-plane": "cgroup"},
			},
		},
		"rules": []any{
			"RULE-SET,cn_domain,DIRECT",
			"RULE-SET,cn_ip,DIRECT,no-resolve",
			"MATCH,PROXY",
		},
	}
}

func TestInjectRegionRulesRu(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	if err := regionx.SaveRegion(p, "ru"); err != nil {
		t.Fatalf("SaveRegion: %v", err)
	}
	merged := regionTestConfig()
	warnings, err := injectRegionRules(merged, p)
	if err != nil {
		t.Fatalf("injectRegionRules: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}

	// rule-providers: region providers injected, cn providers kept.
	provs, _ := merged["rule-providers"].(map[string]any)
	for _, name := range []string{"ru_whitelist_ip", "ru_whitelist_domain", "ru_prefer_direct"} {
		v, ok := provs[name].(map[string]any)
		if !ok {
			t.Fatalf("provider %s not injected", name)
		}
		if v["format"] != "mrs" || v["type"] != "file" {
			t.Errorf("provider %s shape wrong: %v", name, v)
		}
		if !strings.HasSuffix(v["path"].(string), "/"+name+".mrs") {
			t.Errorf("provider %s path wrong: %v", name, v["path"])
		}
	}
	if _, ok := provs["cn_ip"]; !ok {
		t.Errorf("cn_ip provider should be kept as rule-engine fallback")
	}
	if provs["ru_whitelist_ip"].(map[string]any)["behavior"] != "ipcidr" {
		t.Errorf("ru_whitelist_ip behavior should be ipcidr")
	}

	// bypass-rule-set overridden to the region ipcidr provider (single-region replacement).
	listeners, _ := merged["listeners"].([]any)
	l0, _ := listeners[0].(map[string]any)
	brs, _ := l0["bypass-rule-set"].([]any)
	if len(brs) != 1 || brs[0] != "ru_whitelist_ip" {
		t.Fatalf("bypass-rule-set = %v, want [ru_whitelist_ip]", brs)
	}

	// DIRECT rules added before the trailing MATCH.
	rules, _ := merged["rules"].([]any)
	strs := make([]string, 0, len(rules))
	for _, r := range rules {
		strs = append(strs, r.(string))
	}
	want := []string{
		"RULE-SET,ru_whitelist_ip,DIRECT,no-resolve",
		"RULE-SET,ru_whitelist_domain,DIRECT",
		"RULE-SET,ru_prefer_direct,DIRECT",
	}
	for _, w := range want {
		idx := -1
		for i, s := range strs {
			if s == w {
				idx = i
				break
			}
		}
		if idx < 0 {
			t.Fatalf("rule %q not added: %v", w, strs)
		}
		if strs[len(strs)-1] != "MATCH,PROXY" {
			t.Fatalf("MATCH should stay last: %v", strs)
		}
		if idx > len(strs)-2 {
			t.Fatalf("rule %q should be before MATCH: %v", w, strs)
		}
	}
}

func TestInjectRegionRulesNoopForCnAndEmpty(t *testing.T) {
	// cn selected → no injection (static defaults stay).
	p := paths.Paths{DataDir: t.TempDir()}
	if err := regionx.SaveRegion(p, "cn"); err != nil {
		t.Fatalf("SaveRegion: %v", err)
	}
	merged := regionTestConfig()
	if _, err := injectRegionRules(merged, p); err != nil {
		t.Fatalf("injectRegionRules(cn): %v", err)
	}
	provs, _ := merged["rule-providers"].(map[string]any)
	if _, ok := provs["ru_whitelist_ip"]; ok {
		t.Errorf("cn should not inject ru providers")
	}
	listeners, _ := merged["listeners"].([]any)
	l0, _ := listeners[0].(map[string]any)
	brs, _ := l0["bypass-rule-set"].([]any)
	if len(brs) != 1 || brs[0] != "cn_ip" {
		t.Errorf("cn should keep default bypass [cn_ip], got %v", brs)
	}

	// No state file → no injection.
	p2 := paths.Paths{DataDir: t.TempDir()}
	merged2 := regionTestConfig()
	if _, err := injectRegionRules(merged2, p2); err != nil {
		t.Fatalf("injectRegionRules(empty): %v", err)
	}
	listeners2, _ := merged2["listeners"].([]any)
	l0b, _ := listeners2[0].(map[string]any)
	brs2, _ := l0b["bypass-rule-set"].([]any)
	if len(brs2) != 1 || brs2[0] != "cn_ip" {
		t.Errorf("no region should keep default bypass [cn_ip], got %v", brs2)
	}
}

func TestInjectRegionRulesIdempotent(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	if err := regionx.SaveRegion(p, "ir"); err != nil {
		t.Fatalf("SaveRegion: %v", err)
	}
	merged := regionTestConfig()
	if _, err := injectRegionRules(merged, p); err != nil {
		t.Fatalf("first inject: %v", err)
	}
	first := len(merged["rules"].([]any))
	if _, err := injectRegionRules(merged, p); err != nil {
		t.Fatalf("second inject: %v", err)
	}
	second := len(merged["rules"].([]any))
	if first != second {
		t.Errorf("injection not idempotent: %d then %d rules", first, second)
	}
}

func TestInjectRegionRulesCorruptState(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	if err := regionx.SaveRegion(p, "ru"); err != nil {
		t.Fatalf("SaveRegion: %v", err)
	}
	// Corrupt the state file.
	if err := writeCorruptRegion(p); err != nil {
		t.Fatalf("corrupt: %v", err)
	}
	merged := regionTestConfig()
	if _, err := injectRegionRules(merged, p); err == nil {
		t.Fatalf("corrupt region.json should fail the build, not be guessed")
	}
}