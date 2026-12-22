package configx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomoctl/internal/paths"
	"mihomoctl/internal/submeta"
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

func writeTestProvider(t *testing.T, p paths.Paths, name, body string) {
	t.Helper()
	if err := os.MkdirAll(p.ProvidersDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.ProviderFile(name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func groupByName(merged map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, it := range merged["proxy-groups"].([]any) {
		g := it.(map[string]any)
		out[g["name"].(string)] = g
	}
	return out
}

func TestApplySubscriptionOverlayAllMountedNativeLayout(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	writeTestProvider(t, p, "sub_a", "proxies:\n  - name: 节点A\n    type: ss\n  - name: 剩余流量 50G\n    type: ss\n")
	writeTestProvider(t, p, "sub_b", "proxies:\n  - name: 节点A\n    type: vmess\n")
	state := &submeta.State{Subscriptions: map[string]submeta.Subscription{
		"sub_b": {Filter: "HK|US"},
		"sub_a": {ExcludeFilter: "(?i)广告"},
	}}
	merged := map[string]any{
		"proxy-groups": []any{
			map[string]any{"name": "PROXY", "type": "select", "proxies": []any{"SMART", "DIRECT"}, "use": []any{"sub_a"}, "default-selected": "节点A"},
			map[string]any{"name": "SMART", "type": "smart", "use": []any{"sub_a"}},
			map[string]any{"name": "CUSTOM", "type": "select", "proxies": []any{"DIRECT"}},
		},
		"proxy-providers": map[string]any{
			"sub_a":       map[string]any{"type": "file", "path": p.ProviderFile("sub_a")},
			"stale-owned": map[string]any{"type": "file", "path": filepath.Join(p.ProvidersDir(), "stale-owned.yaml")},
			"manual":      map[string]any{"type": "file", "path": "/tmp/manual.yaml"},
		},
	}
	sel, warnings, err := ApplySubscriptionOverlay(merged, p, state)
	if err != nil {
		t.Fatal(err)
	}
	if sel != "[sub_a] 节点A" {
		t.Fatalf("default-selected = %q, want migrated prefixed node; warnings=%v", sel, warnings)
	}
	if len(warnings) == 0 {
		t.Fatal("expected migration warning for unprefixed node default")
	}
	groups := groupByName(merged)
	if _, ok := groups["SMART"]; ok {
		t.Fatal("legacy global SMART must not survive the overlay")
	}
	if _, ok := groups["CUSTOM"]; !ok {
		t.Fatal("custom group must be preserved")
	}
	proxy := groups["PROXY"]
	if got := proxy["proxies"].([]any); len(got) != 3 || got[0] != "DIRECT" || got[1] != "Smart · sub_a" || got[2] != "Smart · sub_b" {
		t.Fatalf("PROXY proxies = %v", got)
	}
	if got := proxy["use"].([]any); len(got) != 2 || got[0] != "sub_a" || got[1] != "sub_b" {
		t.Fatalf("PROXY use = %v", got)
	}
	for _, name := range []string{"sub_a", "sub_b"} {
		g := groups[SmartGroupName(name)]
		if g == nil || g["type"] != "smart" || g["lazy"] != true || g["sticky"] != false || g["empty-fallback"] != "REJECT" {
			t.Fatalf("smart group %q invalid: %v", name, g)
		}
		if use := g["use"].([]any); len(use) != 1 || use[0] != name {
			t.Fatalf("smart group %q use = %v", name, use)
		}
		if ex, _ := g["exclude-filter"].(string); !strings.Contains(ex, "官网") || !strings.Contains(ex, "Telegram") {
			t.Fatalf("smart group %q missing default exclude-filter: %q", name, ex)
		}
	}
	if strings.Contains(groups["Smart · sub_a"]["exclude-filter"].(string), "广告") == false {
		t.Fatal("per-sub exclude_filter was not appended")
	}
	if groups["Smart · sub_b"]["filter"] != "HK|US" {
		t.Fatalf("smart group positive filter = %v", groups["Smart · sub_b"]["filter"])
	}
	providers := merged["proxy-providers"].(map[string]any)
	if _, ok := providers["stale-owned"]; ok {
		t.Fatal("stale managed provider was not removed")
	}
	if _, ok := providers["manual"]; !ok {
		t.Fatal("hand-written provider was removed")
	}
	pm := providers["sub_b"].(map[string]any)
	if pm["type"] != "file" || pm["override"].(map[string]any)["additional-prefix"] != "[sub_b] " {
		t.Fatalf("provider spec = %v", pm)
	}
	// The overlay is idempotent: applying it again yields the same selection.
	sel2, _, err := ApplySubscriptionOverlay(merged, p, state)
	if err != nil || sel2 != sel {
		t.Fatalf("second overlay sel=%q err=%v", sel2, err)
	}
}

func TestApplySubscriptionOverlayPreferIPv6FollowsDualStack(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	writeTestProvider(t, p, "sub_ds", "proxies:\n  - name: 节点A\n    type: ss\n")
	cases := []struct {
		name       string
		nameserver string
		want       bool
	}{
		{"dual_stack_on", "https://dns.google/dns-query#PROXY", true},
		{"dual_stack_off", "https://dns.google/dns-query#PROXY&disable-qtype-28=true", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			merged := map[string]any{
				"dns": map[string]any{
					"ipv6":       true,
					"nameserver": []any{tc.nameserver},
				},
				"proxy-groups": []any{
					map[string]any{"name": "PROXY", "type": "select", "proxies": []any{"DIRECT"}},
				},
			}
			if _, _, err := ApplySubscriptionOverlay(merged, p, &submeta.State{
				Subscriptions: map[string]submeta.Subscription{"sub_ds": {}},
			}); err != nil {
				t.Fatalf("ApplySubscriptionOverlay: %v", err)
			}
			g := groupByName(merged)[SmartGroupName("sub_ds")]
			if g == nil {
				t.Fatal("Smart group missing")
			}
			if got, ok := g["prefer-ipv6"].(bool); !ok || got != tc.want {
				t.Fatalf("prefer-ipv6 = %v (type %T), want %v", g["prefer-ipv6"], g["prefer-ipv6"], tc.want)
			}
			if got, ok := g["sticky"].(bool); !ok || got != false {
				t.Fatalf("sticky = %v (type %T), want explicit false", g["sticky"], g["sticky"])
			}
		})
	}
}

func TestApplySubscriptionOverlayFallbacks(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	for _, name := range []string{"alpha", "beta"} {
		writeTestProvider(t, p, name, "proxies:\n  - name: n1\n    type: ss\n")
	}
	state := &submeta.State{Subscriptions: map[string]submeta.Subscription{"beta": {}, "alpha": {}}}
	merged := map[string]any{"proxy-groups": []any{
		map[string]any{"name": "PROXY", "type": "select", "default-selected": "Smart · gone"},
	}}
	sel, _, err := ApplySubscriptionOverlay(merged, p, state)
	if err != nil || sel != "Smart · alpha" {
		t.Fatalf("fallback = %q err=%v", sel, err)
	}
	empty := map[string]any{"proxy-groups": []any{
		map[string]any{"name": "PROXY", "type": "select", "default-selected": "gone"},
	}}
	sel, _, err = ApplySubscriptionOverlay(empty, p, &submeta.State{})
	if err != nil || sel != "DIRECT" {
		t.Fatalf("empty fallback = %q err=%v", sel, err)
	}
}

func TestPersistProxyDefaultSelectedTwoSpaces(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	if err := os.MkdirAll(p.ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	src := "# top\nproxy-groups:\n  - name: PROXY\n    type: select\n    proxies: [DIRECT]\n    default-selected: DIRECT\n"
	if err := os.WriteFile(p.ConfigFragment("proxy-groups.yaml"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := PersistProxyDefaultSelected(p, "Smart · demo")
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	b, _ := os.ReadFile(p.ConfigFragment("proxy-groups.yaml"))
	s := string(b)
	if !strings.Contains(s, "    default-selected: Smart · demo") || !strings.Contains(s, "# top") || !strings.Contains(s, "\n  - name: PROXY\n") {
		t.Fatalf("patched YAML wrong:\n%s", s)
	}
}
