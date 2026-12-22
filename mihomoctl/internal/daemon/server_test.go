package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func execRequest(t *testing.T, argv ...string) *Request {
	t.Helper()
	params, err := json.Marshal(execParams{Argv: argv})
	if err != nil {
		t.Fatal(err)
	}
	return &Request{V: ProtocolVersion, ID: "t-1", Method: "exec", Params: params}
}

func TestHandleMetaVersion(t *testing.T) {
	s := NewServer(ServerOptions{})
	resp := s.handleRequest(&Request{V: ProtocolVersion, ID: "p1", Method: "meta.version"})
	if !resp.OK || resp.ID != "p1" {
		t.Fatalf("meta.version response = %#v", resp)
	}
	result, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("result type = %T", resp.Result)
	}
	if result["protocol"] != ProtocolVersion || result["version"] == "" || result["pid"] == nil {
		t.Fatalf("meta.version result = %#v", result)
	}
}

func TestHandleExecReadOnlyVersion(t *testing.T) {
	s := NewServer(ServerOptions{})
	resp := s.handleRequest(execRequest(t, "version"))
	if !resp.OK {
		t.Fatalf("exec version failed: %#v", resp)
	}
	result, ok := resp.Result.(map[string]any)
	if !ok || result["name"] != "mihomoctl" {
		t.Fatalf("exec version result = %#v", resp.Result)
	}
}

func TestHandleExecPolicyAndBadParams(t *testing.T) {
	s := NewServer(ServerOptions{})
	for _, argv := range [][]string{
		{"init"},
		{"merge"},
		{"cleanup"},
		{"help"},
		{"daemon", "run"},
		{"__logpipe", "/tmp/x"},
		{"smart", "flush"},
		{"oplus-gms", "clear"},
		{"shared", "sync"},
		{"sub", "add", "--headers-file", "/etc/passwd"},
		{"sub", "edit", "x", "--headers-file=/etc/passwd"},
		{"sub", "update", "all", "--headers-file", "x"},
		{"rules", "auto-update", "maybe"},
		{"core", "update"},
		{"core", "rollback"},
		{"shared", "mode", "bad"},
		{"diagnose", "--out", "/tmp/x"},
		{"start", "--timeout", "0"},
		{"start", "--timeout", "121"},
		{"start", "--timeout", "abc"},
		{"stop", "extra"},
		{"nodes", "preselect", "PROXY"},
	} {
		resp := s.handleRequest(execRequest(t, argv...))
		if resp.OK || resp.Error == nil || resp.Error.Code != "not_allowed" {
			t.Errorf("exec %v = %#v, want not_allowed", argv, resp)
		}
	}

	// --headers-stdin is allowed to the handler but must come with params.stdin.
	resp := s.handleRequest(execRequest(t, "sub", "add", "--url", "https://example.invalid/sub", "--headers-stdin"))
	if resp.OK || resp.Error == nil || resp.Error.Code != "bad_params" {
		t.Fatalf("headers-stdin without params.stdin = %#v, want bad_params", resp)
	}
	resp = s.handleRequest(execRequest(t, "apps", "apply", "--format", "json"))
	if resp.OK || resp.Error == nil || resp.Error.Code != "bad_params" {
		t.Fatalf("apps apply without params.stdin = %#v, want bad_params", resp)
	}
	resp = s.handleRequest(execRequest(t, "rules", "custom", "apply", "--stdin"))
	if resp.OK || resp.Error == nil || resp.Error.Code != "bad_params" {
		t.Fatalf("rules custom apply without params.stdin = %#v, want bad_params", resp)
	}

	malformed := &Request{V: ProtocolVersion, ID: "x", Method: "exec", Params: json.RawMessage(`{"argv":"status"}`)}
	if resp := s.handleRequest(malformed); resp.OK || resp.Error == nil || resp.Error.Code != "bad_params" {
		t.Fatalf("malformed exec params response = %#v", resp)
	}
	if resp := s.handleRequest(&Request{V: ProtocolVersion, ID: "x", Method: "no.such.method"}); resp.OK || resp.Error == nil || resp.Error.Code != "unsupported_method" {
		t.Fatalf("unknown method response = %#v", resp)
	}
}

func TestExecAllowlistTable(t *testing.T) {
	allowed := [][]string{
		{"status"}, {"probe"}, {"version"}, {"diagnose"},
		{"mode"}, {"mode", "rule"}, {"mode", "GLOBAL"}, {"mode", "direct"},
		{"autostart"}, {"autostart", "on"}, {"autostart", "off"},
		{"dns", "ipv6"}, {"dns", "ipv6", "on"}, {"dns", "ipv6", "off"},
		{"start"}, {"start", "--timeout", "30"}, {"restart", "--timeout", "30"},
		{"stop"}, {"reload"},
		{"nodes", "list"}, {"nodes", "preselect", "PROXY", "node-a"},
		{"sub", "list"}, {"sub", "get", "sub-a"}, {"sub", "current"},
		{"sub", "add", "--url", "https://example.invalid/sub", "--headers-stdin"},
		{"sub", "edit", "sub-a", "--name", "b"}, {"sub", "update", "all"}, {"sub", "remove", "sub-a"},
		{"rules", "list"}, {"rules", "auto-update"}, {"rules", "auto-update", "on"},
		{"rules", "update", "cn_domain"}, {"rules", "update", "all"}, {"rules", "update", "--if-due"},
		{"rules", "custom", "list"}, {"rules", "custom", "apply", "--stdin"},
		{"core", "status"},
		{"apps", "list"}, {"apps", "set", "0:com.example", "proxy"}, {"apps", "remove", "0:com.example"},
		{"apps", "apply", "--format", "json"},
		{"shared", "status"}, {"shared", "mode"}, {"shared", "mode", "both"},
		{"shared", "mode", "local"}, {"shared", "mode", "shared"},
		{"delay", "group", "PROXY"}, {"delay", "proxy", "node-a", "--timeout", "5000"},
	}
	for _, argv := range allowed {
		if !execAllowed(argv) {
			t.Errorf("execAllowed(%v) = false, want true", argv)
		}
	}
	denied := [][]string{
		{}, {"init"}, {"merge"}, {"cleanup"}, {"help"}, {"__logpipe", "x"}, {"daemon", "run"},
		{"mode", "bogus"}, {"autostart", "maybe"},
		{"dns"}, {"dns", "ipv6", "maybe"}, {"dns", "ipv6", "ON"}, {"dns", "ipv6", "On"},
		{"dns", "ipv6", "on", "extra"}, {"dns", "other", "on"}, {"dns", "ipv6", "on", "--url", "x"},
		{"dns", "ipv6", "--quiet"}, {"dns", "ipv6", "on", "--timeout", "5"},
		{"start", "--timeout", "0"}, {"start", "--timeout", "121"}, {"start", "--timeout", "abc"},
		{"start", "--other"}, {"stop", "x"}, {"reload", "x"},
		{"nodes", "preselect", "PROXY"}, {"nodes", "preselect", "PROXY", "x", "extra"},
		{"sub", "add", "--headers-file", "/etc/hosts"},
		{"sub", "edit", "x", "--headers-file=/etc/hosts"},
		{"sub", "remove", "x", "--headers-file", "y"},
		{"sub", "enable", "x"}, {"sub", "disable", "x"},
		{"rules", "auto-update", "maybe"}, {"rules", "update"},
		{"rules", "custom"}, {"rules", "custom", "list", "x"},
		{"rules", "custom", "apply"}, {"rules", "custom", "apply", "--stdin", "x"},
		{"rules", "custom", "apply", "--force"}, {"rules", "custom", "add", "--stdin"},
		{"rules", "custom", "delete", "r_0001"}, {"rules", "custom", "set-enabled", "r_0001", "on"},
		{"rules", "custom", "list", "--stdin"}, {"rules", "custom", "apply", "--STDIN"},
		{"core", "status", "x"}, {"core", "update"}, {"core", "update", "https://example.invalid/core"},
		{"core", "update", "x", "--sha256", "abc"}, {"core", "rollback"}, {"core", "rollback", "x"},
		{"apps", "set"}, {"apps", "remove"}, {"apps", "list", "x"},
		{"shared", "sync"}, {"shared", "mode", "bad"}, {"shared", "status", "x"},
		{"diagnose", "--out", "/tmp/x"},
		{"delay", "group"}, {"delay", "weight", "x"}, {"delay", "group", "PROXY", "--timeout", "abc"},
		{"delay", "group", "PROXY", "--url", "x"}, {"delay", "group", "PROXY", "--timeout", "0"},
		{"smart", "flush"}, {"oplus-gms", "clear"},
	}
	for _, argv := range denied {
		if execAllowed(argv) {
			t.Errorf("execAllowed(%v) = true, want false", argv)
		}
	}
}

func TestHandleExecDNSIPv6ReadThroughDispatch(t *testing.T) {
	root := t.TempDir()
	t.Setenv("MIHOMO_DEV_ROOT", root)
	cfgDir := filepath.Join(root, "data", "config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// The #PROXY DoH carries the AAAA filter: dual-stack is OFF while dns.ipv6 stays true.
	fragment := "dns:\n  ipv6: true\n  nameserver:\n    - https://dns.alidns.com/dns-query\n    - https://dns.google/dns-query#PROXY&disable-qtype-28=true\n"
	if err := os.WriteFile(filepath.Join(cfgDir, "dns.yaml"), []byte(fragment), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewServer(ServerOptions{})
	resp := s.handleRequest(execRequest(t, "dns", "ipv6"))
	if !resp.OK || resp.Error != nil {
		t.Fatalf("exec dns ipv6 = %#v, want OK", resp)
	}
	result, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("result type = %T, want map[string]any", resp.Result)
	}
	if result["enabled"] != false || result["ipv6"] != true {
		t.Fatalf("dns ipv6 result = %#v, want enabled=false ipv6=true", result)
	}
}
