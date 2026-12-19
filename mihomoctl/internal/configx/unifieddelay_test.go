package configx

import (
	"os"
	"strings"
	"testing"

	"mihomoctl/internal/paths"
)

func writeUnifiedDelayBase(t *testing.T, p paths.Paths, body string) {
	t.Helper()
	if err := os.MkdirAll(p.ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.ConfigFragment("base.yaml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureUnifiedDelayFragmentAddsWhenMissing(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	writeUnifiedDelayBase(t, p, "# keep me\nmode: rule\nipv6: true\n")
	added, err := EnsureUnifiedDelayFragment(p)
	if err != nil || !added {
		t.Fatalf("first run: added=%v err=%v", added, err)
	}
	data, err := os.ReadFile(p.ConfigFragment("base.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, "unified-delay: true") || !strings.Contains(s, "# keep me") || !strings.Contains(s, "mode: rule") {
		t.Fatalf("unexpected base.yaml:\n%s", s)
	}
	added, err = EnsureUnifiedDelayFragment(p)
	if err != nil || added {
		t.Fatalf("second run should be a no-op: added=%v err=%v", added, err)
	}
}

func TestEnsureUnifiedDelayFragmentRespectsExplicitValue(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	writeUnifiedDelayBase(t, p, "unified-delay: false\nmode: rule\n")
	added, err := EnsureUnifiedDelayFragment(p)
	if err != nil || added {
		t.Fatalf("explicit false must not be overwritten: added=%v err=%v", added, err)
	}
	data, err := os.ReadFile(p.ConfigFragment("base.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.Contains(s, "unified-delay: false") || strings.Contains(s, "unified-delay: true") {
		t.Fatalf("explicit false changed:\n%s", s)
	}
}
