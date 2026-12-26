package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomoctl/internal/diagnosex"
	"mihomoctl/internal/paths"
)

// Task #023: cmdDiagnose must write logs/low_aid_snapshot.json next to the
// bundle, expose it in the command output and the bundle, and never let a
// snapshot write failure block the diagnose main flow.

func lowAIDCmdEnv(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	t.Setenv("MIHOMO_DEV_ROOT", root)
	t.Setenv("MIHOMO_MODULE_DIR", "")
	t.Setenv("MIHOMO_DATA_DIR", "")
	t.Setenv("MIHOMO_RUNTIME_DIR", "")
	p := paths.Load()
	if err := p.EnsureDataDirs(); err != nil {
		t.Fatalf("EnsureDataDirs: %v", err)
	}
	pmDir := filepath.Join(root, "pm")
	if err := os.MkdirAll(pmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	table := "package:com.android.phone uid:1001\npackage:com.tencent.mm uid:10123\n"
	if err := os.WriteFile(filepath.Join(pmDir, "user-0.txt"), []byte(table), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MIHOMO_PM_DIR", pmDir)
	t.Setenv("MIHOMO_PACKAGES_LIST", filepath.Join(root, "no-such-packages.list"))
	procDir := filepath.Join(root, "proc", "4242")
	if err := os.MkdirAll(procDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(procDir, "status"), []byte("Name:\tsystem_server\nUid:\t1001\t1001\t1001\t1001\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(procDir, "comm"), []byte("system_server\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MIHOMO_PROC_DIR", filepath.Join(root, "proc"))
	return p
}

func TestCmdDiagnoseWritesLowAIDSnapshot(t *testing.T) {
	p := lowAIDCmdEnv(t)
	val, err := Dispatch([]string{"diagnose"}, nil)
	if err != nil {
		t.Fatalf("diagnose: %v", err)
	}
	out, ok := val.(map[string]any)
	if !ok {
		t.Fatalf("diagnose result = %#v, want map", val)
	}
	ref, ok := out["low_aid_snapshot"].(*diagnosex.LowAIDSnapshotRef)
	if !ok {
		t.Fatalf("output missing low_aid_snapshot ref: %+v", out)
	}
	if ref.Status != "ok" || ref.Path == "" {
		t.Fatalf("low_aid_snapshot ref = %+v, want status ok with path", ref)
	}
	snapPath := ref.Path
	if snapPath != p.LowAIDSnapshot() {
		t.Fatalf("snapshot path = %q, want %q", snapPath, p.LowAIDSnapshot())
	}
	data, err := os.ReadFile(snapPath)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	var snap struct {
		Status  string `json:"status"`
		LowAIDs []struct {
			UID   uint32   `json:"uid"`
			Pkgs  []string `json:"pkgs"`
			Comms []string `json:"comms"`
		} `json:"low_aids"`
	}
	if err := json.Unmarshal(data, &snap); err != nil {
		t.Fatalf("snapshot JSON: %v", err)
	}
	if snap.Status != "ok" {
		t.Fatalf("snapshot status = %q, want ok", snap.Status)
	}
	found := false
	for _, e := range snap.LowAIDs {
		if e.UID == 1001 && len(e.Pkgs) > 0 && len(e.Comms) > 0 && e.Comms[0] == "system_server" {
			found = true
		}
	}
	if !found {
		t.Fatalf("uid 1001 with pkg+comm missing from snapshot: %+v", snap.LowAIDs)
	}
	// The bundle itself must carry the same reference.
	bundlePath, _ := out["bundle_path"].(string)
	braw, err := os.ReadFile(bundlePath)
	if err != nil {
		t.Fatalf("read bundle: %v", err)
	}
	if !strings.Contains(string(braw), `"low_aid_snapshot"`) {
		t.Fatal("bundle JSON missing low_aid_snapshot section")
	}
}

func TestCmdDiagnoseSnapshotFailureDoesNotBlockBundle(t *testing.T) {
	p := lowAIDCmdEnv(t)
	// Replace the logs directory with a regular file: the snapshot write fails
	// while an explicit --out target stays writable.
	if err := os.RemoveAll(p.LogsDir()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.LogsDir(), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(t.TempDir(), "bundle.json")
	val, err := Dispatch([]string{"diagnose", "--out", outPath}, nil)
	if err != nil {
		t.Fatalf("diagnose must succeed despite the snapshot failure: %v", err)
	}
	out, ok := val.(map[string]any)
	if !ok {
		t.Fatalf("diagnose result = %#v, want map", val)
	}
	ref, ok := out["low_aid_snapshot"].(*diagnosex.LowAIDSnapshotRef)
	if !ok {
		t.Fatalf("output missing low_aid_snapshot ref: %+v", out)
	}
	if ref.Status != "error" {
		t.Fatalf("ref status = %v, want error", ref.Status)
	}
	if strings.TrimSpace(ref.Error) == "" {
		t.Fatalf("ref must carry the failure reason: %+v", ref)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("bundle must still be written: %v", err)
	}
}
