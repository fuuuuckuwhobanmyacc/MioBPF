package corex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyFileAtomicStreamsAndKeepsDstOnSourceFailure(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "new-core")
	dst := filepath.Join(dir, "mihomo.bak")
	if err := os.WriteFile(src, []byte("new-body"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old-body"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyFileAtomic(src, dst, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "new-body" {
		t.Fatalf("dst = %q (err=%v), want new-body", data, err)
	}
	// A missing/unreadable source must fail without truncating the destination.
	if err := copyFileAtomic(filepath.Join(dir, "missing"), dst, 0o755); err == nil {
		t.Fatal("copyFileAtomic from a missing source succeeded")
	}
	data, err = os.ReadFile(dst)
	if err != nil || string(data) != "new-body" {
		t.Fatalf("failed copy damaged dst: %q (err=%v)", data, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("leftover temp file after copy: %s", e.Name())
		}
	}
}

func TestVerifyELFArm64FileReadsOnlyTheHeader(t *testing.T) {
	dir := t.TempDir()
	short := filepath.Join(dir, "short")
	if err := os.WriteFile(short, []byte("not an elf"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyELFArm64File(short); err == nil || !strings.Contains(err.Error(), "too small") {
		t.Fatalf("short file error = %v, want too-small validation error", err)
	}
	if err := verifyELFArm64File(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing core accepted")
	}
}
