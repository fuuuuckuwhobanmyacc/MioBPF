package nodesx

import (
	"os"
	"testing"

	"mihomoctl/internal/paths"
)

func writeProviderFile(t *testing.T, p paths.Paths, name, body string) {
	t.Helper()
	if err := os.MkdirAll(p.ProvidersDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.ProviderFile(name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFromMergedPrefixedNodesAndSmartFilters(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	writeProviderFile(t, p, "sub_a", `proxies:
  - name: 节点A
    type: ss
  - name: 剩余流量 50G
    type: ss
  - name: 节点B
    type: vmess
`)
	writeProviderFile(t, p, "sub_b", `proxies:
  - name: 节点A
    type: vless
  - name: HK 01
    type: vless
`)
	merged := map[string]any{
		"proxy-providers": map[string]any{
			"sub_a": map[string]any{"type": "file", "path": p.ProviderFile("sub_a"), "override": map[string]any{"additional-prefix": "[sub_a] "}},
			"sub_b": map[string]any{"type": "file", "path": p.ProviderFile("sub_b"), "override": map[string]any{"additional-prefix": "[sub_b] "}},
		},
		"proxy-groups": []any{
			map[string]any{"name": "PROXY", "type": "select", "proxies": []any{"DIRECT", "Smart · sub_a", "Smart · sub_b"}, "use": []any{"sub_a", "sub_b"}},
			map[string]any{"name": "Smart · sub_a", "type": "smart", "use": []any{"sub_a"}, "exclude-filter": `(?i)(剩余|流量)`},
			map[string]any{"name": "Smart · sub_b", "type": "smart", "use": []any{"sub_b"}, "filter": "HK"},
		},
	}
	idx := FromMerged(merged, p)
	a := idx.Nodes["[sub_a] 节点A"]
	if a.Provider != "sub_a" || a.DisplayName != "节点A" || a.Type != "ss" || a.Excluded {
		t.Fatalf("prefixed sub_a node wrong: %+v", a)
	}
	b := idx.Nodes["[sub_b] 节点A"]
	if b.Provider != "sub_b" || b.DisplayName != "节点A" || b.Type != "vless" {
		t.Fatalf("same raw name must coexist under different prefixes: %+v", b)
	}
	if !idx.Nodes["[sub_a] 剩余流量 50G"].Excluded {
		t.Fatal("fake-info node must be excluded from Smart sub_a")
	}
	if !idx.Nodes["[sub_b] 节点A"].Excluded {
		t.Fatal("positive filter should hide non-matching node from Smart sub_b UI")
	}
	if idx.Nodes["[sub_b] HK 01"].Excluded {
		t.Fatal("HK node should pass filter HK")
	}
	if _, raw := idx.Nodes["节点A"]; raw {
		t.Fatal("index must key nodes by effective prefixed names")
	}
	proxy := idx.Group("PROXY")
	if proxy == nil || len(proxy.Members) != 8 {
		t.Fatalf("PROXY members = %v", proxy.Members)
	}
	for _, want := range []string{"DIRECT", "Smart · sub_a", "Smart · sub_b", "[sub_a] 节点A", "[sub_a] 剩余流量 50G", "[sub_b] 节点A", "[sub_b] HK 01"} {
		if !idx.GroupHasMember("PROXY", want) {
			t.Fatalf("PROXY missing %q: %v", want, proxy.Members)
		}
	}
	sa := idx.Group("Smart · sub_a")
	if sa == nil || len(sa.Members) != 2 || sa.Members[0] != "[sub_a] 节点A" || sa.Members[1] != "[sub_a] 节点B" {
		t.Fatalf("Smart · sub_a members = %+v", sa)
	}
	sb := idx.Group("Smart · sub_b")
	if sb == nil || len(sb.Members) != 1 || sb.Members[0] != "[sub_b] HK 01" {
		t.Fatalf("Smart · sub_b members = %+v", sb)
	}
}
