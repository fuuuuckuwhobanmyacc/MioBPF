package daemon

import (
	"encoding/json"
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

func TestHandleExecRejectsWritesAndBadParams(t *testing.T) {
	s := NewServer(ServerOptions{})
	for _, argv := range [][]string{
		{"stop"},
		{"start"},
		{"mode", "rule"},
		{"shared", "mode", "both"},
		{"sub", "update", "all"},
		{"sub", "add", "--headers-stdin"},
		{"rules", "update", "cn_domain"},
		{"core", "update", "https://example.invalid/core"},
		{"apps", "set", "0:com.example", "proxy"},
		{"daemon", "run"},
		{"__logpipe", "/tmp/x"},
	} {
		resp := s.handleRequest(execRequest(t, argv...))
		if resp.OK || resp.Error == nil || resp.Error.Code != "not_allowed" {
			t.Errorf("exec %v = %#v, want not_allowed", argv, resp)
		}
	}

	malformed := &Request{V: ProtocolVersion, ID: "x", Method: "exec", Params: json.RawMessage(`{"argv":"status"}`)}
	if resp := s.handleRequest(malformed); resp.OK || resp.Error == nil || resp.Error.Code != "bad_params" {
		t.Fatalf("malformed exec params response = %#v", resp)
	}
	if resp := s.handleRequest(&Request{V: ProtocolVersion, ID: "x", Method: "api.request"}); resp.OK || resp.Error == nil || resp.Error.Code != "unsupported_method" {
		t.Fatalf("unknown method response = %#v", resp)
	}
}

func TestReadOnlyExecAllowlistTable(t *testing.T) {
	allowed := [][]string{
		{"status"}, {"probe"}, {"version"}, {"mode"}, {"autostart"},
		{"nodes", "list"}, {"sub", "list"}, {"sub", "get", "sub-a"}, {"sub", "current"},
		{"rules", "list"}, {"rules", "auto-update"}, {"core", "status"},
		{"apps", "list"}, {"shared", "status"}, {"shared", "mode"},
	}
	for _, argv := range allowed {
		if !readOnlyExecAllowed(argv) {
			t.Errorf("readOnlyExecAllowed(%v) = false, want true", argv)
		}
	}
	denied := [][]string{
		{}, {"init"}, {"merge"}, {"reload"}, {"cleanup"}, {"diagnose"}, {"help"}, {"__logpipe", "x"},
		{"mode", "rule"}, {"autostart", "on"}, {"nodes", "preselect", "PROXY", "x"},
		{"sub", "add", "--url", "x"}, {"sub", "edit", "a"}, {"sub", "update", "all"}, {"sub", "remove", "a"},
		{"rules", "update", "cn_domain"}, {"rules", "auto-update", "on"}, {"core", "update", "x"}, {"core", "rollback"},
		{"apps", "set", "0:x", "proxy"}, {"apps", "remove", "0:x"},
		{"shared", "sync"}, {"shared", "mode", "both"},
		{"delay", "group", "PROXY"}, {"smart", "flush"},
		{"status", "extra"},
	}
	for _, argv := range denied {
		if readOnlyExecAllowed(argv) {
			t.Errorf("readOnlyExecAllowed(%v) = true, want false", argv)
		}
	}
}
