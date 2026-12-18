package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomoctl/internal/paths"
)

func setAutostartTestEnv(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("MIHOMO_DEV_ROOT", "")
	t.Setenv("MIHOMO_MODULE_DIR", filepath.Join(root, "module"))
	t.Setenv("MIHOMO_DATA_DIR", filepath.Join(root, "data"))
	t.Setenv("MIHOMO_RUNTIME_DIR", filepath.Join(root, "runtime"))
}

func TestAutostartDefaultsOnAndToggles(t *testing.T) {
	setAutostartTestEnv(t)
	p := paths.Load()

	got, err := cmdAutostart(nil)
	if err != nil {
		t.Fatalf("default query: %v", err)
	}
	info := got.(map[string]any)
	if info["enabled"] != true || info["persisted"] != false {
		t.Fatalf("default query = %#v, want enabled=true persisted=false", info)
	}

	got, err = cmdAutostart([]string{"off"})
	if err != nil {
		t.Fatalf("set off: %v", err)
	}
	info = got.(map[string]any)
	if info["enabled"] != false || info["changed"] != true || info["persisted"] != true {
		t.Fatalf("set off = %#v", info)
	}
	data, err := os.ReadFile(p.AutostartFile())
	if err != nil {
		t.Fatalf("read autostart.conf: %v", err)
	}
	if strings.TrimSpace(string(data)) != "off" {
		t.Fatalf("autostart.conf = %q, want off", data)
	}

	got, err = cmdAutostart(nil)
	if err != nil {
		t.Fatalf("query off: %v", err)
	}
	if info = got.(map[string]any); info["enabled"] != false || info["persisted"] != true {
		t.Fatalf("query off = %#v", info)
	}

	got, err = cmdAutostart([]string{"ON"})
	if err != nil {
		t.Fatalf("set on: %v", err)
	}
	info = got.(map[string]any)
	if info["enabled"] != true || info["changed"] != true {
		t.Fatalf("set on = %#v", info)
	}
	data, err = os.ReadFile(p.AutostartFile())
	if err != nil {
		t.Fatalf("read autostart.conf: %v", err)
	}
	if strings.TrimSpace(string(data)) != "on" {
		t.Fatalf("autostart.conf = %q, want on", data)
	}
}

func TestAutostartRejectsInvalidArguments(t *testing.T) {
	setAutostartTestEnv(t)
	if _, err := cmdAutostart([]string{"maybe"}); err == nil {
		t.Fatal("invalid value should be rejected")
	}
	if _, err := cmdAutostart([]string{"on", "extra"}); err == nil {
		t.Fatal("extra positional argument should be rejected")
	}
}

func TestStatusExposesAutostart(t *testing.T) {
	setAutostartTestEnv(t)
	if _, err := cmdAutostart([]string{"off"}); err != nil {
		t.Fatalf("set off: %v", err)
	}
	got, err := cmdStatus(nil)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	configured, ok := got.(map[string]any)["configured"].(map[string]any)
	if !ok {
		t.Fatalf("status has no configured object: %#v", got)
	}
	auto, ok := configured["autostart"].(map[string]any)
	if !ok || auto["enabled"] != false {
		t.Fatalf("configured.autostart = %#v, want enabled=false", configured["autostart"])
	}
}
