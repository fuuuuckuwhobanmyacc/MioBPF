package rulesx

import (
	"errors"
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
	src := filepath.Join(t.TempDir(), "new-rule.mrs")
	if err := os.WriteFile(src, newBytes, 0o600); err != nil {
		t.Fatalf("write new rule: %v", err)
	}
	return p, src
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}

func TestUpdateOneBypassRuleRestarts(t *testing.T) {
	oldBytes, newBytes := fakeMRS(0x11), fakeMRS(0x22)
	p, src := stageRuleUpdate(t, "cn_ip", oldBytes, newBytes)

	restarted := 0
	reloaded := 0
	res, err := updateOne(p, "cn_ip", src, "", runtimeOps{
		running:        func(paths.Paths) (bool, int) { return true, 100 },
		bypassRuleSets: func(paths.Paths) (map[string]bool, error) { return map[string]bool{"cn_ip": true}, nil },
		hotReload: func(paths.Paths, string) error {
			reloaded++
			return nil
		},
		restart: func(paths.Paths) error {
			restarted++
			return nil
		},
	})
	if err != nil {
		t.Fatalf("updateOne: %v", err)
	}
	if !res.OK || !res.Restarted || res.HotReloaded || res.RolledBack {
		t.Fatalf("unexpected result: %+v", res)
	}
	if restarted != 1 || reloaded != 0 {
		t.Fatalf("restart=%d reload=%d, want restart=1 reload=0", restarted, reloaded)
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

	restarted := 0
	reloaded := 0
	res, err := updateOne(p, "cn_domain", src, "", runtimeOps{
		running:        func(paths.Paths) (bool, int) { return true, 100 },
		bypassRuleSets: func(paths.Paths) (map[string]bool, error) { return map[string]bool{"cn_ip": true}, nil },
		hotReload: func(paths.Paths, string) error {
			reloaded++
			return nil
		},
		restart: func(paths.Paths) error {
			restarted++
			return nil
		},
	})
	if err != nil {
		t.Fatalf("updateOne: %v", err)
	}
	if !res.OK || res.Restarted || !res.HotReloaded || res.RolledBack {
		t.Fatalf("unexpected result: %+v", res)
	}
	if restarted != 0 || reloaded != 1 {
		t.Fatalf("restart=%d reload=%d, want restart=0 reload=1", restarted, reloaded)
	}
}

func TestUpdateOneBypassRestartFailureRestoresBackup(t *testing.T) {
	oldBytes, newBytes := fakeMRS(0x21), fakeMRS(0x22)
	p, src := stageRuleUpdate(t, "cn_ip", oldBytes, newBytes)

	restartCalls := 0
	res, err := updateOne(p, "cn_ip", src, "", runtimeOps{
		running:        func(paths.Paths) (bool, int) { return true, 100 },
		bypassRuleSets: func(paths.Paths) (map[string]bool, error) { return map[string]bool{"cn_ip": true}, nil },
		hotReload: func(paths.Paths, string) error {
			t.Fatal("hot reload must not be used for a bypass rule set")
			return nil
		},
		restart: func(paths.Paths) error {
			restartCalls++
			if restartCalls == 1 {
				return errors.New("simulated restart failure")
			}
			return nil
		},
	})
	if err == nil {
		t.Fatalf("expected update failure")
	}
	if res == nil || !res.RolledBack || res.Restarted || res.OK {
		t.Fatalf("unexpected result: %+v", res)
	}
	if restartCalls != 2 {
		t.Fatalf("restart calls=%d, want 2 (initial + recovery)", restartCalls)
	}
	if !strings.Contains(err.Error(), "restart failed") {
		t.Fatalf("error does not explain restart failure: %v", err)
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
		restart: func(paths.Paths) error {
			t.Fatal("restart must not be used for a non-bypass rule set")
			return nil
		},
	})
	if err == nil {
		t.Fatalf("expected update failure")
	}
	if res == nil || !res.RolledBack || res.OK || res.Restarted || res.HotReloaded {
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
		restart: func(paths.Paths) error {
			t.Fatal("restart must not run while stopped")
			return nil
		},
	})
	if err != nil {
		t.Fatalf("updateOne: %v", err)
	}
	if !res.OK || res.Restarted || res.HotReloaded || res.RolledBack {
		t.Fatalf("unexpected result: %+v", res)
	}
	if got := readFile(t, p.RuleFile("cn_ip")); string(got) != string(newBytes) {
		t.Fatalf("target was not replaced while stopped")
	}
	if got := readFile(t, p.RuleFile("cn_ip")+".bak"); string(got) != string(oldBytes) {
		t.Fatalf("backup does not contain old rule")
	}
}
