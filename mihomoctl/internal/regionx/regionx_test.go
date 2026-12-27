package regionx

import (
	"os"
	"testing"
	"time"

	"mihomoctl/internal/paths"
)

func TestProvidersPreset(t *testing.T) {
	cn := Providers("cn")
	if len(cn) != 2 || cn[0].Name != "cn_ip" || cn[0].Behavior != "ipcidr" || cn[1].Name != "cn_domain" || cn[1].Behavior != "domain" {
		t.Fatalf("cn providers wrong: %+v", cn)
	}
	ru := Providers("ru")
	if len(ru) != 3 {
		t.Fatalf("ru should have 3 providers, got %d: %+v", len(ru), ru)
	}
	// ru uses RussiaFancyLists: cidr (ipcidr) + whitelist domains + prefer-direct.
	if ru[0].Name != "ru_whitelist_ip" || ru[0].Behavior != "ipcidr" {
		t.Errorf("ru[0] = %+v, want ru_whitelist_ip ipcidr", ru[0])
	}
	if ru[1].Name != "ru_whitelist_domain" || ru[1].Behavior != "domain" {
		t.Errorf("ru[1] = %+v, want ru_whitelist_domain domain", ru[1])
	}
	if ru[2].Name != "ru_prefer_direct" || ru[2].Behavior != "domain" {
		t.Errorf("ru[2] = %+v, want ru_prefer_direct domain", ru[2])
	}
	for _, p := range ru {
		if len(p.URL) == 0 {
			t.Errorf("ru provider %s has empty URL", p.Name)
		}
	}
}

func TestProvidersArbitraryCode(t *testing.T) {
	jp := Providers("JP") // normalized to jp
	if len(jp) != 2 || jp[0].Name != "jp_ip" || jp[0].Behavior != "ipcidr" || jp[1].Name != "jp_domain" || jp[1].Behavior != "domain" {
		t.Fatalf("jp providers wrong: %+v", jp)
	}
}

func TestIPProvider(t *testing.T) {
	if got := IPProvider("ru"); got != "ru_whitelist_ip" {
		t.Errorf("IPProvider(ru) = %q", got)
	}
	if got := IPProvider("cn"); got != "cn_ip" {
		t.Errorf("IPProvider(cn) = %q", got)
	}
	if got := IPProvider("jp"); got != "jp_ip" {
		t.Errorf("IPProvider(jp) = %q", got)
	}
}

func TestValidate(t *testing.T) {
	for _, ok := range []string{"cn", "CN", " ru ", "jp", "ir"} {
		if _, err := Validate(ok); err != nil {
			t.Errorf("Validate(%q) should pass: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "x", "xyz", "12", "c1", "e u"} {
		if _, err := Validate(bad); err == nil {
			t.Errorf("Validate(%q) should fail", bad)
		}
	}
}

func TestIsPreset(t *testing.T) {
	if !IsPreset("ru") || !IsPreset("cn") || !IsPreset("PK") {
		t.Errorf("preset membership wrong")
	}
	if IsPreset("jp") || IsPreset("us") {
		t.Errorf("non-preset should not be preset")
	}
}

func TestAutoUpdateInterval(t *testing.T) {
	if got := AutoUpdateInterval("ru"); got != 3*time.Hour {
		t.Errorf("ru interval = %v, want 3h", got)
	}
	if got := AutoUpdateInterval("cn"); got != 24*time.Hour {
		t.Errorf("cn interval = %v, want 24h", got)
	}
	if got := AutoUpdateInterval("jp"); got != 24*time.Hour {
		t.Errorf("jp interval = %v, want 24h", got)
	}
}

func TestRegionStateRoundTrip(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	// Missing file → "" (default cn behavior).
	region, err := LoadRegion(p)
	if err != nil || region != "" {
		t.Fatalf("LoadRegion on missing = %q/%v, want \"\"/nil", region, err)
	}
	if err := SaveRegion(p, "Ru"); err != nil {
		t.Fatalf("SaveRegion: %v", err)
	}
	region, err = LoadRegion(p)
	if err != nil || region != "ru" {
		t.Fatalf("LoadRegion after save = %q/%v, want ru/nil", region, err)
	}
}

func TestLoadRegionCorrupt(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	if err := SaveRegion(p, "ru"); err != nil {
		t.Fatalf("SaveRegion: %v", err)
	}
	// Overwrite with garbage.
	if err := os.WriteFile(p.RulesRegionState(), []byte("{not json"), 0o600); err != nil {
		t.Fatalf("write garbage: %v", err)
	}
	if _, err := LoadRegion(p); err == nil {
		t.Fatalf("LoadRegion on corrupt file should error")
	}
}