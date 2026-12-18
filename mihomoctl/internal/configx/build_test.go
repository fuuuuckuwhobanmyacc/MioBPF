package configx

import (
	"os"
	"path/filepath"
	"testing"

	"mihomoctl/internal/paths"
)

func TestDeepMerge(t *testing.T) {
	dst := map[string]any{
		"profile": map[string]any{"store-selected": false, "store-fake-ip": false},
		"rules":   []any{"A", "B"},
	}
	src := map[string]any{
		"profile": map[string]any{"store-selected": true},
		"rules":   []any{"C"},
		"custom":  true,
	}
	DeepMerge(dst, src)
	p := dst["profile"].(map[string]any)
	if p["store-selected"] != true || p["store-fake-ip"] != false {
		t.Errorf("profile merge wrong: %v", p)
	}
	r := dst["rules"].([]any)
	if len(r) != 1 || r[0] != "C" {
		t.Errorf("list should be replaced: %v", r)
	}
	if dst["custom"] != true {
		t.Errorf("new key missing")
	}
}

func TestControllerInfo(t *testing.T) {
	addr, secret := ControllerInfo(map[string]any{"external-controller": "127.0.0.1:19090", "secret": "abc"})
	if addr != "127.0.0.1:19090" || secret != "abc" {
		t.Fatalf("addr=%s secret=%s", addr, secret)
	}
	addr, secret = ControllerInfo(map[string]any{})
	if addr != "127.0.0.1:9090" || secret != "" {
		t.Fatalf("defaults wrong: %s %s", addr, secret)
	}
}

func writeMeta(t *testing.T, p paths.Paths, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p.SubMeta()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.SubMeta(), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFilterDisabledSubscriptionProviders(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	writeMeta(t, p, `{"schema":1,"subscriptions":{
		"active":{"enabled":true},
		"inactive":{"enabled":false}
	}}`)
	merged := map[string]any{
		"proxy-providers": map[string]any{
			"active":   map[string]any{"type": "file"},
			"inactive": map[string]any{"type": "file"},
			"custom":   map[string]any{"type": "file"},
		},
	}
	if err := filterDisabledSubscriptionProviders(merged, p); err != nil {
		t.Fatalf("filter: %v", err)
	}
	providers, ok := merged["proxy-providers"].(map[string]any)
	if !ok {
		t.Fatal("proxy-providers type changed")
	}
	if _, ok := providers["active"]; !ok {
		t.Fatal("enabled provider was removed")
	}
	if _, ok := providers["inactive"]; ok {
		t.Fatal("disabled provider was kept")
	}
	if _, ok := providers["custom"]; !ok {
		t.Fatal("unmanaged custom provider was removed")
	}
}

func TestFilterDisabledSubscriptionProvidersMissingMetaKeepsAll(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	merged := map[string]any{
		"proxy-providers": map[string]any{
			"anything": map[string]any{"type": "file"},
		},
	}
	if err := filterDisabledSubscriptionProviders(merged, p); err != nil {
		t.Fatalf("filter: %v", err)
	}
	if _, ok := merged["proxy-providers"].(map[string]any)["anything"]; !ok {
		t.Fatal("provider was removed without meta.json")
	}
}

func TestFilterDisabledSubscriptionProvidersCorruptMeta(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	writeMeta(t, p, `{broken`)
	merged := map[string]any{"proxy-providers": map[string]any{"x": map[string]any{}}}
	if err := filterDisabledSubscriptionProviders(merged, p); err == nil {
		t.Fatal("corrupt meta.json should fail")
	}
}
