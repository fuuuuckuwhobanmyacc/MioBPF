package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mihomoctl/internal/paths"
	"mihomoctl/internal/rulesx"
)

func TestRulesUpdateIfDueFlagValidation(t *testing.T) {
	setAutostartTestEnv(t)
	for _, args := range [][]string{
		{"update", "--if-due", "cn_ip"},
		{"update", "cn_ip", "--if-due"},
		{"update", "--if-due", "--url", "http://example.invalid/a.mrs"},
		{"update", "--if-due", "--sha256", "deadbeef"},
	} {
		if _, err := cmdRules(args); err == nil {
			t.Fatalf("args %v: expected usage error", args)
		}
	}
}

func TestRulesAutoUpdateToggle(t *testing.T) {
	setAutostartTestEnv(t)
	p := paths.Load()

	got, err := cmdRules([]string{"auto-update"})
	if err != nil {
		t.Fatalf("query default: %v", err)
	}
	m := got.(map[string]any)
	if m["enabled"] != true || m["persisted"] != false {
		t.Fatalf("default auto-update = %#v", m)
	}

	got, err = cmdRules([]string{"auto-update", "off"})
	if err != nil {
		t.Fatalf("set off: %v", err)
	}
	m = got.(map[string]any)
	if m["enabled"] != false || m["changed"] != true || m["persisted"] != true {
		t.Fatalf("set off = %#v", m)
	}
	data, err := os.ReadFile(p.RulesAutoUpdateConf())
	if err != nil {
		t.Fatalf("read conf: %v", err)
	}
	if strings.TrimSpace(string(data)) != "off" {
		t.Fatalf("conf=%q, want off", data)
	}

	got, err = cmdRules([]string{"auto-update"})
	if err != nil {
		t.Fatalf("query off: %v", err)
	}
	if m = got.(map[string]any); m["enabled"] != false || m["persisted"] != true {
		t.Fatalf("query off = %#v", m)
	}

	if _, err := cmdRules([]string{"auto-update", "maybe"}); err == nil {
		t.Fatalf("invalid value should be rejected")
	}
	if _, err := cmdRules([]string{"auto-update", "on", "extra"}); err == nil {
		t.Fatalf("extra positional argument should be rejected")
	}
}

func TestRulesListIncludesAutoUpdate(t *testing.T) {
	setAutostartTestEnv(t)
	got, err := cmdRules([]string{"list"})
	if err != nil {
		t.Fatalf("rules list: %v", err)
	}
	m := got.(map[string]any)
	auto, ok := m["auto_update"].(map[string]any)
	if !ok {
		t.Fatalf("rules list missing auto_update: %#v", m)
	}
	if auto["enabled"] != true {
		t.Fatalf("auto_update.enabled = %#v, want true", auto["enabled"])
	}
}

func TestInitWritesRulesAutoUpdateDefaults(t *testing.T) {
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
	firstMap := first.(map[string]any)
	if firstMap["rules_auto_update_baseline"] != true {
		t.Fatalf("first init baseline = %#v, want true", firstMap["rules_auto_update_baseline"])
	}
	p := paths.Load()
	conf, err := os.ReadFile(p.RulesAutoUpdateConf())
	if err != nil {
		t.Fatalf("read rules-auto-update.conf: %v", err)
	}
	if strings.TrimSpace(string(conf)) != "on" {
		t.Fatalf("conf=%q, want on", conf)
	}
	st, exists, err := rulesx.LoadAutoState(p)
	if err != nil || !exists {
		t.Fatalf("state exists=%v err=%v", exists, err)
	}
	if st.NextAttempt < time.Now().Add(24*time.Hour).Unix()-5 || st.NextAttempt > time.Now().Add(24*time.Hour).Unix()+5 {
		t.Fatalf("baseline next=%d not ~now+24h", st.NextAttempt)
	}
	next, err := os.ReadFile(p.RulesAutoUpdateNext())
	if err != nil || strings.TrimSpace(string(next)) == "" {
		t.Fatalf("next file missing err=%v", err)
	}

	// A custom on/off choice and existing baseline are preserved on re-init.
	if err := os.WriteFile(p.RulesAutoUpdateConf(), []byte("off\n"), 0o600); err != nil {
		t.Fatalf("write off: %v", err)
	}
	st.NextAttempt = 12345
	if err := rulesx.SaveAutoState(p, st); err != nil {
		t.Fatalf("save state: %v", err)
	}
	second, err := cmdInit(nil)
	if err != nil {
		t.Fatalf("second init: %v", err)
	}
	if second.(map[string]any)["rules_auto_update_baseline"] != false {
		t.Fatalf("second init should not recreate baseline")
	}
	conf, _ = os.ReadFile(p.RulesAutoUpdateConf())
	if strings.TrimSpace(string(conf)) != "off" {
		t.Fatalf("conf overwritten on re-init: %q", conf)
	}
	st2, _, _ := rulesx.LoadAutoState(p)
	if st2.NextAttempt != 12345 {
		t.Fatalf("state overwritten on re-init: %+v", st2)
	}
}

func TestRulesListMarksMissingSources(t *testing.T) {
	setAutostartTestEnv(t)
	got, err := cmdRules([]string{"list"})
	if err != nil {
		t.Fatalf("rules list: %v", err)
	}
	files, ok := got.(map[string]any)["files"].([]map[string]any)
	if !ok {
		t.Fatalf("files missing or wrong type: %#v", got)
	}
	missing := map[string]bool{}
	for _, f := range files {
		if f["missing"] == true {
			missing[f["name"].(string)] = true
			if f["valid"] != false || f["size"] != int64(0) {
				t.Fatalf("missing entry = %#v", f)
			}
		}
	}
	// cn pair + thirteen business rule-sets, all default sources.
	if !missing["cn_ip"] || !missing["cn_domain"] || !missing["openai"] || len(missing) != 15 {
		t.Fatalf("missing entries = %#v, want cn pair + business rule-sets", missing)
	}
}
