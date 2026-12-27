package cmd

import (
	"os"
	"testing"

	"mihomoctl/internal/paths"
	"mihomoctl/internal/regionx"
)

func TestRulesRegionListDefault(t *testing.T) {
	setAutostartTestEnv(t)
	got, err := cmdRules([]string{"region", "list"})
	if err != nil {
		t.Fatalf("rules region list: %v", err)
	}
	m := got.(map[string]any)
	if m["region"] != "" || m["selected"] != false {
		t.Fatalf("default region = %v/%v, want \"\"/false", m["region"], m["selected"])
	}
	presets, ok := m["presets"].([]map[string]any)
	if !ok || len(presets) != len(regionx.PresetRegions) {
		t.Fatalf("presets = %v, want %d", m["presets"], len(regionx.PresetRegions))
	}
	if m["max_bypass_cidr_entries"] != regionx.MaxBypassCIDRPolicyEntries {
		t.Fatalf("max_bypass_cidr_entries = %v", m["max_bypass_cidr_entries"])
	}
}

func TestRulesRegionListAfterSet(t *testing.T) {
	setAutostartTestEnv(t)
	p := paths.Load()
	if err := regionx.SaveRegion(p, "ru"); err != nil {
		t.Fatalf("SaveRegion: %v", err)
	}
	got, err := cmdRules([]string{"region", "list"})
	if err != nil {
		t.Fatalf("rules region list: %v", err)
	}
	m := got.(map[string]any)
	if m["region"] != "ru" || m["selected"] != true {
		t.Fatalf("region = %v/%v, want ru/true", m["region"], m["selected"])
	}
	active, _ := m["active"].(map[string]any)
	provs, _ := active["providers"].([]string)
	if len(provs) != 3 || active["ip_provider"] != "ru_whitelist_ip" {
		t.Fatalf("active ru = %v", active)
	}
}

func TestRulesRegionSetValidation(t *testing.T) {
	setAutostartTestEnv(t)
	for _, args := range [][]string{
		{"region", "set"},
		{"region", "set", "1"},
		{"region", "set", "xyz"},
		{"region", "set", "cn", "extra"},
	} {
		if _, err := cmdRules(args); err == nil {
			t.Fatalf("args %v: expected usage error", args)
		}
	}
}

func TestRulesRegionSetNoChange(t *testing.T) {
	setAutostartTestEnv(t)
	p := paths.Load()
	if err := regionx.SaveRegion(p, "cn"); err != nil {
		t.Fatalf("SaveRegion: %v", err)
	}
	// prev == code → no download, changed=false.
	got, err := cmdRules([]string{"region", "set", "cn"})
	if err != nil {
		t.Fatalf("rules region set cn (no change): %v", err)
	}
	m := got.(map[string]any)
	if m["changed"] != false {
		t.Fatalf("changed = %v, want false", m["changed"])
	}
}

func TestRulesListIncludesRegion(t *testing.T) {
	setAutostartTestEnv(t)
	p := paths.Load()
	if err := regionx.SaveRegion(p, "ir"); err != nil {
		t.Fatalf("SaveRegion: %v", err)
	}
	got, err := cmdRules([]string{"list"})
	if err != nil {
		t.Fatalf("rules list: %v", err)
	}
	m := got.(map[string]any)
	region, ok := m["region"].(map[string]any)
	if !ok || region["code"] != "ir" || region["selected"] != true {
		t.Fatalf("rules list region = %v", m["region"])
	}
	provs, _ := region["providers"].([]any)
	if len(provs) != 2 {
		t.Fatalf("ir providers = %v, want 2", provs)
	}
}

// TestRulesListDefaultRegionProviders verifies that with no region selected,
// `rules list` reports the cn DEFAULT region's providers (the controller filters
// the on-disk rule-file list by these names, so the cn files show by default).
func TestRulesListDefaultRegionProviders(t *testing.T) {
	setAutostartTestEnv(t)
	got, err := cmdRules([]string{"list"})
	if err != nil {
		t.Fatalf("rules list: %v", err)
	}
	m := got.(map[string]any)
	region, ok := m["region"].(map[string]any)
	if !ok || region["code"] != "" || region["selected"] != false {
		t.Fatalf("rules list region = %v, want code=\"\"/selected=false", m["region"])
	}
	provs, _ := region["providers"].([]any)
	if len(provs) != 2 {
		t.Fatalf("default providers = %v, want 2 (cn_ip, cn_domain)", provs)
	}
	set := map[string]bool{}
	for _, p := range provs {
		pm, _ := p.(map[string]any)
		n, _ := pm["name"].(string)
		set[n] = true
	}
	if !set["cn_ip"] || !set["cn_domain"] {
		t.Fatalf("default providers = %v, want cn_ip+cn_domain", provs)
	}
	if region["ip_provider"] != "cn_ip" {
		t.Fatalf("ip_provider = %v, want cn_ip", region["ip_provider"])
	}
}

// TestApplyRegionRollbackOnBuildFailure verifies that when the merged config
// cannot be built (here: no core binary for `mihomo -t`), the region switch is
// rolled back: region.json and the freshly written rule files are removed so the
// on-disk state matches the pre-switch state.
func TestApplyRegionRollbackOnBuildFailure(t *testing.T) {
	setAutostartTestEnv(t)
	p := paths.Load()
	data := map[string][]byte{"jp_ip": []byte("fake"), "jp_domain": []byte("fake")}
	_, err := applyRegion(p, "jp", data)
	if err == nil {
		t.Fatalf("expected build failure (no core binary), got nil")
	}
	if _, statErr := os.Stat(p.RulesRegionState()); !os.IsNotExist(statErr) {
		t.Fatalf("region.json should be rolled back (removed), stat err = %v", statErr)
	}
	if _, statErr := os.Stat(p.RuleFile("jp_ip")); !os.IsNotExist(statErr) {
		t.Fatalf("jp_ip.mrs should be rolled back (removed), stat err = %v", statErr)
	}
	if _, statErr := os.Stat(p.RuleFile("jp_domain")); !os.IsNotExist(statErr) {
		t.Fatalf("jp_domain.mrs should be rolled back (removed), stat err = %v", statErr)
	}
}