package configx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomoctl/internal/paths"
	"mihomoctl/internal/submeta"
)

func TestBusinessGroupsGeneratedWithPersistedDefault(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	writeTestProvider(t, p, "sub_a", "proxies:\n  - name: 日本01\n    type: ss\n  - name: 香港01\n    type: ss\n")
	state := &submeta.State{Subscriptions: map[string]submeta.Subscription{"sub_a": {}}}
	merged := map[string]any{
		"proxy-groups": []any{
			map[string]any{"name": "PROXY", "type": "select", "proxies": []any{"DIRECT"}, "default-selected": "Smart · sub_a"},
			// Persisted stub from `nodes preselect AI ...`.
			map[string]any{"name": "AI", "type": "select", "proxies": []any{"PROXY"}, "default-selected": "[sub_a] 日本01"},
			// Stale selection (airport switched): must fall back to PROXY.
			map[string]any{"name": "YouTube", "type": "select", "proxies": []any{"PROXY"}, "default-selected": "[gone] 节点X"},
		},
	}
	if _, warnings, err := ApplySubscriptionOverlay(merged, p, state); err != nil {
		t.Fatal(err)
	} else if len(warnings) == 0 {
		t.Fatal("expected a fallback warning for the stale YouTube selection")
	}
	groups := groupByName(merged)
	for _, bg := range BusinessGroups {
		g, ok := groups[bg.Name]
		if !ok {
			t.Fatalf("business group %s missing", bg.Name)
		}
		if g["type"] != "select" {
			t.Errorf("%s type = %v, want select", bg.Name, g["type"])
		}
		for _, m := range g["proxies"].([]any) {
			if m == "DIRECT" {
				t.Errorf("%s must not contain DIRECT", bg.Name)
			}
		}
	}
	if got := groups["AI"]["default-selected"]; got != "[sub_a] 日本01" {
		t.Errorf("AI default-selected = %v, want persisted node", got)
	}
	if got := groups["YouTube"]["default-selected"]; got != "PROXY" {
		t.Errorf("YouTube default-selected = %v, want PROXY fallback", got)
	}
	if got := groups["GitHub"]["default-selected"]; got != "PROXY" {
		t.Errorf("GitHub default-selected = %v, want PROXY default", got)
	}
}

func TestInjectBusinessRulesOrderAndMissingFiles(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	if err := os.MkdirAll(p.RulesDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	// Only youtube.mrs present: other business rules must be skipped.
	if err := os.WriteFile(filepath.Join(p.RulesDir(), "youtube.mrs"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	merged := map[string]any{
		"rules": []any{
			"DOMAIN-SUFFIX,googleapis.com,PROXY",
			"RULE-SET,cn_domain,DIRECT",
			"MATCH,PROXY",
		},
	}
	warnings := injectBusinessRules(merged, p)
	if len(warnings) == 0 {
		t.Fatal("expected missing-file warnings")
	}
	rules := []string{}
	for _, r := range merged["rules"].([]any) {
		rules = append(rules, r.(string))
	}
	joined := strings.Join(rules, "\n")
	play := strings.Index(joined, "googleapis.com")
	yt := strings.Index(joined, "RULE-SET,youtube,YouTube")
	cn := strings.Index(joined, "cn_domain")
	if !(play >= 0 && play < yt && yt < cn) {
		t.Fatalf("rule order wrong (play=%d youtube=%d cn=%d):\n%s", play, yt, cn, joined)
	}
	if strings.Contains(joined, "RULE-SET,openai,AI") {
		t.Fatal("openai rule must be skipped while openai.mrs is missing")
	}
	// Idempotent: a second injection must not duplicate lines.
	injectBusinessRules(merged, p)
	count := 0
	for _, r := range merged["rules"].([]any) {
		if r == "RULE-SET,youtube,YouTube" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("youtube rule duplicated: %d", count)
	}
}
