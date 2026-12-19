package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomoctl/internal/paths"
)

func setupDevRoot(t *testing.T) (string, paths.Paths) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("MIHOMO_DEV_ROOT", root)
	p := paths.Load()
	if err := os.MkdirAll(p.LogsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(p.ModuleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return root, p
}

func logsReq(target string, lines int) *Request {
	params := map[string]any{"target": target}
	if lines >= 0 {
		params["lines"] = lines
	}
	b, _ := json.Marshal(params)
	return &Request{V: ProtocolVersion, ID: "logs-1", Method: "logs.tail", Params: b}
}

func TestLogsTailOnlyCoreOrService(t *testing.T) {
	_, p := setupDevRoot(t)
	core := strings.Join([]string{"core-1", "core-2", "core-3", "core-4", "core-5"}, "\n") + "\n"
	service := "svc-1\nsvc-2\nsvc-3\n"
	if err := os.WriteFile(p.CoreLog(), []byte(core), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.ServiceLog(), []byte(service), 0o600); err != nil {
		t.Fatal(err)
	}

	resp := handleLogsTail(logsReq("core", 2))
	if !resp.OK || resp.Error != nil {
		t.Fatalf("logs core = %#v", resp)
	}
	got := resp.Result.(map[string]any)["text"].(string)
	if got != "core-4\ncore-5" {
		t.Fatalf("core tail = %q", got)
	}

	resp = handleLogsTail(logsReq("service", -1))
	if !resp.OK {
		t.Fatalf("logs service = %#v", resp)
	}
	if got := resp.Result.(map[string]any)["text"].(string); got != "svc-1\nsvc-2\nsvc-3" {
		t.Fatalf("service tail = %q", got)
	}

	for _, target := range []string{"mihomoctl", "../config/base.yaml", "", "shell"} {
		resp = handleLogsTail(logsReq(target, 10))
		if resp.OK || resp.Error == nil || resp.Error.Code != "bad_params" {
			t.Errorf("target %q response = %#v, want bad_params", target, resp)
		}
	}
	for _, lines := range []int{0, 2001} {
		resp = handleLogsTail(logsReq("core", lines))
		if resp.OK || resp.Error == nil || resp.Error.Code != "bad_params" {
			t.Errorf("lines %d response = %#v, want bad_params", lines, resp)
		}
	}
}

func TestLogsTailHasByteLimit(t *testing.T) {
	_, p := setupDevRoot(t)
	// One very long line, much larger than the tail byte cap.
	huge := strings.Repeat("x", logsMaxBytes+200000)
	if err := os.WriteFile(p.CoreLog(), []byte(huge), 0o600); err != nil {
		t.Fatal(err)
	}
	resp := handleLogsTail(logsReq("core", 10))
	if !resp.OK {
		t.Fatalf("logs tail failed: %#v", resp)
	}
	text := resp.Result.(map[string]any)["text"].(string)
	if len(text) > logsMaxBytes {
		t.Fatalf("logs.tail returned %d bytes, want <= %d", len(text), logsMaxBytes)
	}
	if len(text) == 0 {
		t.Fatal("logs.tail lost all content")
	}
}

func fileReq(path string) *Request {
	b, _ := json.Marshal(map[string]any{"path": path})
	return &Request{V: ProtocolVersion, ID: "file-1", Method: "file.read", Params: b}
}

func TestFileReadWhitelistAndTraversal(t *testing.T) {
	root, p := setupDevRoot(t)
	prop := filepath.Join(p.ModuleDir, "module.prop")
	if err := os.WriteFile(prop, []byte("id=test\nversion=1.0.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	diag := filepath.Join(p.LogsDir(), "diagnose-20261219.json")
	if err := os.WriteFile(diag, []byte(`{"ok":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(p.LogsDir(), "other.json")
	if err := os.WriteFile(other, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(outside, []byte("outside secret"), 0o600); err != nil {
		t.Fatal(err)
	}

	resp := handleFileRead(fileReq(prop))
	if !resp.OK || resp.Result.(map[string]any)["text"] != "id=test\nversion=1.0.0\n" {
		t.Fatalf("module.prop read = %#v", resp)
	}
	resp = handleFileRead(fileReq(diag))
	if !resp.OK || resp.Result.(map[string]any)["text"] != `{"ok":true}` {
		t.Fatalf("diagnose read = %#v", resp)
	}

	denied := []string{
		other,
		outside,
		filepath.Join(p.LogsDir(), "..", "secret.txt"),
		filepath.Join(p.LogsDir(), "subdir", "diagnose-x.json"),
		"module.prop", // relative path
	}
	for _, path := range denied {
		resp = handleFileRead(fileReq(path))
		if resp.OK || resp.Error == nil || resp.Error.Code != "not_allowed" {
			t.Errorf("file.read(%q) = %#v, want not_allowed", path, resp)
		}
	}

	// A non-empty params object without path is a bad_params error.
	resp = handleFileRead(&Request{V: ProtocolVersion, ID: "f", Method: "file.read", Params: json.RawMessage(`{}`)})
	if resp.OK || resp.Error == nil || resp.Error.Code != "bad_params" {
		t.Fatalf("missing path response = %#v", resp)
	}
}

func TestFileReadRejectsSymlinkEscape(t *testing.T) {
	root, p := setupDevRoot(t)
	outside := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(outside, []byte("outside secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(p.LogsDir(), "diagnose-link.json")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable in this test environment: %v", err)
	}
	resp := handleFileRead(fileReq(link))
	if resp.OK || resp.Error == nil || resp.Error.Code != "not_allowed" {
		t.Fatalf("symlink escape was not rejected: %#v", resp)
	}
}

func TestFileReadSizeLimit(t *testing.T) {
	_, p := setupDevRoot(t)
	big := filepath.Join(p.LogsDir(), "diagnose-big.json")
	if err := os.WriteFile(big, []byte(strings.Repeat("x", maxFileReadBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	resp := handleFileRead(fileReq(big))
	if resp.OK || resp.Error == nil || resp.Error.Code != "file_too_large" {
		t.Fatalf("oversized file response = %#v, want file_too_large", resp)
	}
}
