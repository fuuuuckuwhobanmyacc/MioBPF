package redact

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStringRedactsCredentials(t *testing.T) {
	in := `GET https://sub.example.com/link?token=abc123&flag=1 failed; secret: "s3cr3t-value" password=pw123 Authorization: Bearer eyJhbGciOiJIUzI1`
	out := String(in)
	for _, leak := range []string{"sub.example.com", "abc123", "s3cr3t-value", "pw123", "eyJhbGciOiJIUzI1"} {
		if strings.Contains(out, leak) {
			t.Errorf("leaked %q in %q", leak, out)
		}
	}
	if !strings.Contains(out, "https://***") {
		t.Errorf("URL not masked: %q", out)
	}
	if !strings.Contains(out, `secret: "***"`) {
		t.Errorf("secret not masked: %q", out)
	}
}

func TestAnyRedactsSensitiveKeys(t *testing.T) {
	in := map[string]any{
		"name":       "demo",
		"source":     "https://sub.example.com/api?token=zzz",
		"headers":    map[string]string{"X-Token": "abc"},
		"secret":     "topsecret",
		"nested":     map[string]any{"uuid": "1111-2222", "url": "https://example.com/path"},
		"plain_text": "hello",
	}
	b, _ := json.Marshal(Any(in))
	s := string(b)
	for _, leak := range []string{"sub.example.com", "zzz", "abc", "topsecret", "1111-2222"} {
		if strings.Contains(s, leak) {
			t.Errorf("leaked %q in %s", leak, s)
		}
	}
	if !strings.Contains(s, "hello") {
		t.Errorf("harmless value dropped: %s", s)
	}
}

func TestURLKeepsLocalPath(t *testing.T) {
	if got := URL("/data/adb/mihomo-ebpf/sub.yaml"); got != "/data/adb/mihomo-ebpf/sub.yaml" {
		t.Errorf("local path changed: %s", got)
	}
	if got := URL("https://user:pass@host/path?token=x"); got != "https://***" {
		t.Errorf("remote URL not redacted: %s", got)
	}
}
