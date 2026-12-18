package nodesx

import (
	"os"
	"path/filepath"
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

func writeNodeMeta(t *testing.T, p paths.Paths) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p.SubMeta()), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"schema":1,"subscriptions":{
		"sub_a":{"name":"sub_a","enabled":true},
		"sub_b":{"name":"sub_b","enabled":false}
	}}`
	if err := os.WriteFile(p.SubMeta(), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFromMergedIndexesDisabledSubscriptionNodes(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	writeProviderFile(t, p, "sub_a", `proxies:
  - name: A1
    type: ss
  - name: A2
    type: vmess
`)
	writeProviderFile(t, p, "sub_b", `proxies:
  - name: B1
    type: ss
  - name: B2
    type: vless
`)
	writeNodeMeta(t, p)

	merged := map[string]any{
		"proxy-providers": map[string]any{
			"sub_a": map[string]any{"type": "file", "path": p.ProviderFile("sub_a")},
		},
		"proxy-groups": []any{
			map[string]any{"name": "PROXY", "type": "select", "proxies": []any{"SMART"}, "use": []any{"sub_a"}},
			map[string]any{"name": "SMART", "type": "smart", "use": []any{"sub_a"}},
		},
	}
	idx := FromMerged(merged, p)

	for _, name := range []string{"A1", "A2"} {
		node, ok := idx.Nodes[name]
		if !ok || node.Provider != "sub_a" || !node.Enabled {
			t.Fatalf("%s = %+v, want enabled sub_a node", name, node)
		}
	}
	for _, name := range []string{"B1", "B2"} {
		node, ok := idx.Nodes[name]
		if !ok || node.Provider != "sub_b" || node.Enabled {
			t.Fatalf("%s = %+v, want disabled sub_b node", name, node)
		}
	}

	proxy := idx.Group("PROXY")
	if proxy == nil {
		t.Fatal("PROXY group missing")
	}
	for _, member := range proxy.Members {
		if member == "B1" || member == "B2" {
			t.Fatalf("disabled node %q leaked into PROXY members: %v", member, proxy.Members)
		}
	}
	smart := idx.Group("SMART")
	if smart == nil {
		t.Fatal("SMART group missing")
	}
	if len(smart.Members) != 2 || smart.Members[0] != "A1" || smart.Members[1] != "A2" {
		t.Fatalf("SMART members = %v, want [A1 A2]", smart.Members)
	}
}
