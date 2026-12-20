package rulesx

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/paths"
)

// TestUpdateOneConflictOnTargetChange simulates a concurrent update landing
// while our download is in flight: the server handler rewrites the target
// file, and the lock-section re-check must abort without overwriting it.
func TestUpdateOneConflictOnTargetChange(t *testing.T) {
	p := ruleTestPaths(t)
	oldBytes := fakeMRS(0x11)
	concurrent := fakeMRS(0x99)
	if err := os.WriteFile(p.RuleFile("cn_domain"), oldBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Another writer updates the target during our download.
		if err := os.WriteFile(p.RuleFile("cn_domain"), concurrent, 0o600); err != nil {
			t.Errorf("concurrent write: %v", err)
		}
		_, _ = w.Write(fakeMRS(0x22))
	}))
	defer srv.Close()

	ops := runtimeOps{
		running:        func(paths.Paths) (bool, int) { return false, 0 },
		bypassRuleSets: func(paths.Paths) (map[string]bool, error) { return map[string]bool{}, nil },
		hotReload:      func(paths.Paths, string) error { return nil },
		restart:        func(paths.Paths) error { return nil },
	}
	res, err := updateOne(p, "cn_domain", srv.URL, "", ops)
	if err == nil {
		t.Fatalf("expected conflict error, got result=%+v", res)
	}
	ee, ok := err.(*errs.Error)
	if !ok || ee.Code != "conflict" {
		t.Fatalf("error = %v, want code conflict", err)
	}
	if got := readFile(t, p.RuleFile("cn_domain")); string(got) != string(concurrent) {
		t.Fatalf("concurrent update was overwritten: %x", got)
	}
	if res != nil && res.OK {
		t.Fatalf("conflict result must not claim success: %+v", res)
	}
}
