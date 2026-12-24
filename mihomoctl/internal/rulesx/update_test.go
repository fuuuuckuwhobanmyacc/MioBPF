package rulesx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomoctl/internal/paths"
)

func fakeMRS(fill byte) []byte {
	b := make([]byte, 128)
	copy(b, []byte{0x28, 0xb5, 0x2f, 0xfd})
	for i := 4; i < len(b); i++ {
		b[i] = fill
	}
	return b
}

func ruleTestPaths(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	p := paths.Paths{
		ModuleDir:  filepath.Join(root, "module"),
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
		CoreBin:    filepath.Join(root, "module", "bin", "mihomo"),
	}
	if err := p.EnsureDataDirs(); err != nil {
		t.Fatalf("EnsureDataDirs: %v", err)
	}
	return p
}

func stageRuleUpdate(t *testing.T, name string, oldBytes, newBytes []byte) (paths.Paths, string) {
	t.Helper()
	p := ruleTestPaths(t)
	if err := os.WriteFile(p.RuleFile(name), oldBytes, 0o600); err != nil {
		t.Fatalf("write old rule: %v", err)
	}
	// Local file:// sources are allowlisted to user storage dirs (#011), so
	// the staged source is served over HTTP instead of a bare temp path.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(newBytes)
	}))
	t.Cleanup(srv.Close)
	return p, srv.URL + "/new-rule.mrs"
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}

func TestUpdateOneBypassRuleHotReloadsAsync(t *testing.T) {
	oldBytes, newBytes := fakeMRS(0x11), fakeMRS(0x22)
	p, src := stageRuleUpdate(t, "cn_ip", oldBytes, newBytes)

	reloaded := 0
	res, err := updateOne(p, "cn_ip", src, "", runtimeOps{
		running:        func(paths.Paths) (bool, int) { return true, 100 },
		bypassRuleSets: func(paths.Paths) (map[string]bool, error) { return map[string]bool{"cn_ip": true}, nil },
		hotReload: func(paths.Paths, string) error {
			reloaded++
			return nil
		},
	})
	if err != nil {
		t.Fatalf("updateOne: %v", err)
	}
	if !res.OK || res.Restarted || res.RolledBack || !res.HotReloaded || !res.ProviderUpdated || res.BPFSync != BPFSyncAsync {
		t.Fatalf("unexpected result: %+v", res)
	}
	if reloaded != 1 {
		t.Fatalf("reload=%d, want 1 (provider only; no core restart)", reloaded)
	}
	if got := readFile(t, p.RuleFile("cn_ip")); string(got) != string(newBytes) {
		t.Fatalf("target was not replaced")
	}
	if got := readFile(t, p.RuleFile("cn_ip")+".bak"); string(got) != string(oldBytes) {
		t.Fatalf("backup does not contain old rule")
	}
}

func TestUpdateOneOrdinaryRuleHotReloads(t *testing.T) {
	oldBytes, newBytes := fakeMRS(0x31), fakeMRS(0x32)
	p, src := stageRuleUpdate(t, "cn_domain", oldBytes, newBytes)

	reloaded := 0
	res, err := updateOne(p, "cn_domain", src, "", runtimeOps{
		running:        func(paths.Paths) (bool, int) { return true, 100 },
		bypassRuleSets: func(paths.Paths) (map[string]bool, error) { return map[string]bool{"cn_ip": true}, nil },
		hotReload: func(paths.Paths, string) error {
			reloaded++
			return nil
		},
	})
	if err != nil {
		t.Fatalf("updateOne: %v", err)
	}
	if !res.OK || res.Restarted || !res.HotReloaded || !res.ProviderUpdated || res.BPFSync != "" || res.RolledBack {
		t.Fatalf("unexpected result: %+v", res)
	}
	if reloaded != 1 {
		t.Fatalf("reload=%d, want 1", reloaded)
	}
}

func TestUpdateOneBypassHotReloadFailureRestoresBackup(t *testing.T) {
	oldBytes, newBytes := fakeMRS(0x21), fakeMRS(0x22)
	p, src := stageRuleUpdate(t, "cn_ip", oldBytes, newBytes)

	res, err := updateOne(p, "cn_ip", src, "", runtimeOps{
		running:        func(paths.Paths) (bool, int) { return true, 100 },
		bypassRuleSets: func(paths.Paths) (map[string]bool, error) { return map[string]bool{"cn_ip": true}, nil },
		hotReload: func(paths.Paths, string) error {
			return errors.New("simulated provider update failure")
		},
	})
	if err == nil {
		t.Fatalf("expected update failure")
	}
	if res == nil || !res.RolledBack || res.Restarted || res.HotReloaded || res.ProviderUpdated || res.BPFSync != "" || res.OK {
		t.Fatalf("unexpected result: %+v", res)
	}
	if !strings.Contains(err.Error(), "simulated provider update failure") {
		t.Fatalf("error does not explain provider update failure: %v", err)
	}
	if got := readFile(t, p.RuleFile("cn_ip")); string(got) != string(oldBytes) {
		t.Fatalf("target was not restored from .bak")
	}
	if got := readFile(t, p.RuleFile("cn_ip")+".bak"); string(got) != string(oldBytes) {
		t.Fatalf("backup was modified during rollback")
	}
}

func TestUpdateOneHotReloadFailureRestoresBackup(t *testing.T) {
	oldBytes, newBytes := fakeMRS(0x41), fakeMRS(0x42)
	p, src := stageRuleUpdate(t, "cn_domain", oldBytes, newBytes)

	res, err := updateOne(p, "cn_domain", src, "", runtimeOps{
		running:        func(paths.Paths) (bool, int) { return true, 100 },
		bypassRuleSets: func(paths.Paths) (map[string]bool, error) { return map[string]bool{}, nil },
		hotReload:      func(paths.Paths, string) error { return errors.New("simulated reload failure") },
	})
	if err == nil {
		t.Fatalf("expected update failure")
	}
	if res == nil || !res.RolledBack || res.OK || res.Restarted || res.HotReloaded || res.ProviderUpdated {
		t.Fatalf("unexpected result: %+v", res)
	}
	if got := readFile(t, p.RuleFile("cn_domain")); string(got) != string(oldBytes) {
		t.Fatalf("target was not restored after hot reload failure")
	}
}

func TestUpdateOneStoppedCoreDoesNotStart(t *testing.T) {
	oldBytes, newBytes := fakeMRS(0x51), fakeMRS(0x52)
	p, src := stageRuleUpdate(t, "cn_ip", oldBytes, newBytes)

	res, err := updateOne(p, "cn_ip", src, "", runtimeOps{
		running: func(paths.Paths) (bool, int) { return false, 0 },
		bypassRuleSets: func(paths.Paths) (map[string]bool, error) {
			t.Fatal("bypass-rule-set must not be read while stopped")
			return nil, nil
		},
		hotReload: func(paths.Paths, string) error { t.Fatal("hot reload must not run while stopped"); return nil },
	})
	if err != nil {
		t.Fatalf("updateOne: %v", err)
	}
	if !res.OK || res.Restarted || res.HotReloaded || res.ProviderUpdated || res.BPFSync != "" || res.RolledBack {
		t.Fatalf("unexpected result: %+v", res)
	}
	if got := readFile(t, p.RuleFile("cn_ip")); string(got) != string(newBytes) {
		t.Fatalf("target was not replaced while stopped")
	}
	if got := readFile(t, p.RuleFile("cn_ip")+".bak"); string(got) != string(oldBytes) {
		t.Fatalf("backup does not contain old rule")
	}
}
