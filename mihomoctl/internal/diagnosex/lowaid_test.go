package diagnosex

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomoctl/internal/paths"
)

// Task #023: the low-AID snapshot unit tests. Fixtures use the same host-test
// hook pattern as apppolicy (MIHOMO_PM_DIR for the package table, MIHOMO_PROC_DIR
// for a captured /proc tree), so the uid→pkg/comm assembly is testable on any host.

func writeProcPID(t *testing.T, root, pid string, uid int, comm string) {
	t.Helper()
	dir := filepath.Join(root, pid)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	status := fmt.Sprintf("Name:\t%s\nUid:\t%d\t%d\t%d\t%d\n", comm, uid, uid, uid, uid)
	if err := os.WriteFile(filepath.Join(dir, "status"), []byte(status), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "comm"), []byte(comm+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// lowAIDTestEnv builds a temp paths layout plus package-table and /proc
// fixtures: uid 1001 (two shared packages, one running process), uid 10123
// (app package, above the platform bound, running process), uid 9999 (low UID
// with a running process but no package).
func lowAIDTestEnv(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	p := paths.Paths{
		ModuleDir:  root,
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
	}
	pmDir := filepath.Join(root, "pm")
	if err := os.MkdirAll(pmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	table := "package:com.android.phone uid:1001\n" +
		"package:com.android.providers.telephony uid:1001\n" +
		"package:com.tencent.mm uid:10123\n"
	if err := os.WriteFile(filepath.Join(pmDir, "user-0.txt"), []byte(table), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MIHOMO_PM_DIR", pmDir)
	t.Setenv("MIHOMO_PACKAGES_LIST", filepath.Join(root, "no-such-packages.list"))
	procDir := filepath.Join(root, "proc")
	writeProcPID(t, procDir, "4242", 1001, "system_server")
	writeProcPID(t, procDir, "5678", 10123, "mm")
	writeProcPID(t, procDir, "7777", 9999, "orphan_low")
	t.Setenv("MIHOMO_PROC_DIR", procDir)
	return p
}

func entryFor(t *testing.T, snap *LowAIDSnapshot, uid uint32) *LowAIDEntry {
	t.Helper()
	for i := range snap.LowAIDs {
		if snap.LowAIDs[i].UID == uid {
			return &snap.LowAIDs[i]
		}
	}
	t.Fatalf("low-AID entry uid=%d missing; entries=%+v", uid, snap.LowAIDs)
	return nil
}

func assertDeviceFieldHonest(t *testing.T, name string, f DeviceField) {
	t.Helper()
	switch f.Status {
	case "ok":
		if strings.TrimSpace(f.Value) == "" {
			t.Fatalf("device field %s: status ok with empty value", name)
		}
	case "missing":
		if strings.TrimSpace(f.Reason) == "" {
			t.Fatalf("device field %s: status missing without reason", name)
		}
	default:
		t.Fatalf("device field %s: unexpected status %q", name, f.Status)
	}
}

func TestBuildLowAIDFieldsComplete(t *testing.T) {
	lowAIDTestEnv(t)
	snap := BuildLowAID()
	if snap.Status != "ok" {
		t.Fatalf("status = %q, want ok (notes=%v)", snap.Status, snap.Notes)
	}
	if snap.GeneratedAt == "" || snap.Definition == "" || snap.RedactionNote == "" {
		t.Fatalf("missing generated_at/definition/redaction_note: %+v", snap)
	}
	if !strings.Contains(snap.Definition, "10000") {
		t.Fatalf("definition must state the <10000 platform bound: %q", snap.Definition)
	}
	assertDeviceFieldHonest(t, "brand", snap.Device.Brand)
	assertDeviceFieldHonest(t, "rom", snap.Device.ROM)
	assertDeviceFieldHonest(t, "kernel", snap.Device.Kernel)

	e1001 := entryFor(t, snap, 1001)
	if strings.Join(e1001.Pkgs, ",") != "com.android.phone,com.android.providers.telephony" {
		t.Fatalf("uid 1001 pkgs = %v, want both shared packages sorted", e1001.Pkgs)
	}
	if len(e1001.Comms) != 1 || e1001.Comms[0] != "system_server" {
		t.Fatalf("uid 1001 comms = %v, want [system_server]", e1001.Comms)
	}
	if e1001.PkgMissingReason != "" || e1001.CommMissingReason != "" {
		t.Fatalf("uid 1001 must not carry missing reasons: %+v", e1001)
	}
	// uid 10123 is above the platform bound: absent even though a process runs.
	for _, e := range snap.LowAIDs {
		if e.UID == 10123 {
			t.Fatalf("uid 10123 (>=10000) must not be in the low-AID list: %+v", snap.LowAIDs)
		}
	}
	// uid 9999 exists only in /proc: pkg missing must be stated, not guessed.
	e9999 := entryFor(t, snap, 9999)
	if len(e9999.Pkgs) != 0 || e9999.PkgMissingReason == "" {
		t.Fatalf("uid 9999 must have empty pkgs + explicit missing reason: %+v", e9999)
	}
	if len(e9999.Comms) != 1 || e9999.Comms[0] != "orphan_low" {
		t.Fatalf("uid 9999 comms = %v, want [orphan_low]", e9999.Comms)
	}
	// UIDs must be sorted.
	for i := 1; i < len(snap.LowAIDs); i++ {
		if snap.LowAIDs[i-1].UID >= snap.LowAIDs[i].UID {
			t.Fatalf("low-AIDs not sorted: %+v", snap.LowAIDs)
		}
	}
}

func TestBuildLowAIDCommMissingStated(t *testing.T) {
	lowAIDTestEnv(t)
	// Valid but empty /proc capture: every package-table UID has no process.
	emptyProc := filepath.Join(t.TempDir(), "empty-proc")
	if err := os.MkdirAll(emptyProc, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MIHOMO_PROC_DIR", emptyProc)
	snap := BuildLowAID()
	e := entryFor(t, snap, 1001)
	if len(e.Comms) != 0 {
		t.Fatalf("comms = %v, want empty", e.Comms)
	}
	if e.CommMissingReason != "no running process observed for this UID at snapshot time" {
		t.Fatalf("comm missing reason = %q", e.CommMissingReason)
	}
	if len(snap.Notes) != 0 {
		t.Fatalf("empty proc dir is a valid scan (no notes expected): %v", snap.Notes)
	}
}

func TestBuildLowAIDProcScanUnavailableDegrades(t *testing.T) {
	lowAIDTestEnv(t)
	t.Setenv("MIHOMO_PROC_DIR", filepath.Join(t.TempDir(), "does-not-exist"))
	snap := BuildLowAID()
	if snap.Status != "ok" {
		t.Fatalf("package table is available: status = %q, want ok", snap.Status)
	}
	if len(snap.Notes) == 0 || !strings.Contains(snap.Notes[0], "process scan unavailable") {
		t.Fatalf("notes must state the scan degradation: %v", snap.Notes)
	}
	e := entryFor(t, snap, 1001)
	if !strings.Contains(e.CommMissingReason, "process scan unavailable") {
		t.Fatalf("entry comm reason must carry the scan reason: %q", e.CommMissingReason)
	}
}

func TestBuildLowAIDPackageTableUnavailableDegrades(t *testing.T) {
	lowAIDTestEnv(t)
	// PM hook dir exists but has no user-0 capture, and packages.list is
	// missing: no real source produced data.
	t.Setenv("MIHOMO_PM_DIR", t.TempDir())
	snap := BuildLowAID()
	if snap.Status != "degraded" {
		t.Fatalf("status = %q, want degraded", snap.Status)
	}
	found := false
	for _, n := range snap.Notes {
		if strings.Contains(n, "package table unavailable") {
			found = true
		}
	}
	if !found {
		t.Fatalf("notes must state the package-table degradation: %v", snap.Notes)
	}
	// The static known-system fallback still fills uid 1001 (same semantics as
	// the policy resolver); the snapshot must not pretend more than that.
	e := entryFor(t, snap, 1001)
	if len(e.Pkgs) == 0 {
		t.Fatalf("known-system fallback must still list uid 1001 packages: %+v", e)
	}
}

func TestWriteLowAIDLocalOnly(t *testing.T) {
	p := lowAIDTestEnv(t)
	snap := BuildLowAID()
	path, err := WriteLowAID(p, snap)
	if err != nil {
		t.Fatalf("WriteLowAID: %v", err)
	}
	if path != p.LowAIDSnapshot() {
		t.Fatalf("path = %q, want %q", path, p.LowAIDSnapshot())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	var back LowAIDSnapshot
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatalf("snapshot is not valid JSON: %v", err)
	}
	if back.Status != snap.Status || len(back.LowAIDs) != len(snap.LowAIDs) {
		t.Fatalf("round-trip mismatch: %+v", back)
	}
	// Local-only: the logs directory holds exactly the snapshot, nothing else
	// (no upload staging, no side artifacts).
	entries, err := os.ReadDir(p.LogsDir())
	if err != nil {
		t.Fatalf("read logs dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "low_aid_snapshot.json" {
		t.Fatalf("logs dir = %v, want only low_aid_snapshot.json", entries)
	}
}

func TestWriteLowAIDFailureReturnsError(t *testing.T) {
	p := lowAIDTestEnv(t)
	// Occupy the logs directory path with a regular file so the write fails.
	if err := os.MkdirAll(filepath.Dir(p.LogsDir()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.LogsDir(), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteLowAID(p, BuildLowAID()); err == nil {
		t.Fatal("WriteLowAID must report the failure instead of panicking or succeeding")
	}
}
