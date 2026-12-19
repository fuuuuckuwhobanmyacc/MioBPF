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

func TestAutostartDefaultsOffAndToggles(t *testing.T) {
	setAutostartTestEnv(t)
	p := paths.Load()

	got, err := cmdAutostart(nil)
	if err != nil {
		t.Fatalf("default query: %v", err)
	}
	info := got.(map[string]any)
	if info["enabled"] != false || info["persisted"] != false {
		t.Fatalf("default query = %#v, want enabled=false persisted=false", info)
	}

	got, err = cmdAutostart([]string{"on"})
	if err != nil {
		t.Fatalf("set on: %v", err)
	}
	info = got.(map[string]any)
	if info["enabled"] != true || info["changed"] != true || info["persisted"] != true {
		t.Fatalf("set on = %#v", info)
	}
	data, err := os.ReadFile(p.AutostartFile())
	if err != nil {
		t.Fatalf("read autostart.conf: %v", err)
	}
	if strings.TrimSpace(string(data)) != "on" {
		t.Fatalf("autostart.conf = %q, want on", data)
	}

	got, err = cmdAutostart(nil)
	if err != nil {
		t.Fatalf("query on: %v", err)
	}
	if info = got.(map[string]any); info["enabled"] != true || info["persisted"] != true {
		t.Fatalf("query on = %#v", info)
	}

	got, err = cmdAutostart([]string{"OFF"})
	if err != nil {
		t.Fatalf("set off: %v", err)
	}
	info = got.(map[string]any)
	if info["enabled"] != false || info["changed"] != true {
		t.Fatalf("set off = %#v", info)
	}
	data, err = os.ReadFile(p.AutostartFile())
	if err != nil {
		t.Fatalf("read autostart.conf: %v", err)
	}
	if strings.TrimSpace(string(data)) != "off" {
		t.Fatalf("autostart.conf = %q, want off", data)
	}
}

func TestInitWritesAutostartOffAndPreservesExistingChoice(t *testing.T) {
	root := t.TempDir()
	moduleDir := filepath.Join("..", "..", "..", "module")
	t.Setenv("MIHOMO_DEV_ROOT", "")
	t.Setenv("MIHOMO_MODULE_DIR", moduleDir)
	t.Setenv("MIHOMO_DATA_DIR", filepath.Join(root, "data"))
	t.Setenv("MIHOMO_RUNTIME_DIR", filepath.Join(root, "runtime"))

	if _, err := cmdInit(nil); err != nil {
		t.Fatalf("first init: %v", err)
	}
	p := paths.Load()
	data, err := os.ReadFile(p.AutostartFile())
	if err != nil {
		t.Fatalf("read fresh autostart.conf: %v", err)
	}
	if strings.TrimSpace(string(data)) != "off" {
		t.Fatalf("fresh autostart.conf = %q, want off", data)
	}

	if err := os.WriteFile(p.AutostartFile(), []byte("on\n"), 0o600); err != nil {
		t.Fatalf("write on: %v", err)
	}
	if _, err := cmdInit(nil); err != nil {
		t.Fatalf("second init: %v", err)
	}
	data, err = os.ReadFile(p.AutostartFile())
	if err != nil {
		t.Fatalf("read preserved autostart.conf: %v", err)
	}
	if strings.TrimSpace(string(data)) != "on" {
		t.Fatalf("autostart.conf after re-init = %q, want on preserved", data)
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
		t.Fatalf("configured.autostart default = %#v, want enabled=false", configured["autostart"])
	}
	if _, err := cmdAutostart([]string{"on"}); err != nil {
		t.Fatalf("set on: %v", err)
	}
	got, err = cmdStatus(nil)
	if err != nil {
		t.Fatalf("status after on: %v", err)
	}
	configured = got.(map[string]any)["configured"].(map[string]any)
	auto, ok = configured["autostart"].(map[string]any)
	if !ok || auto["enabled"] != true {
		t.Fatalf("configured.autostart after on = %#v, want enabled=true", configured["autostart"])
	}
}
