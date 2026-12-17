package configx

import "testing"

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
