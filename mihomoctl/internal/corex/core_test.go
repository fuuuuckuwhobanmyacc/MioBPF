package corex

import (
	"os"
	"path/filepath"
	"testing"

	"mihomoctl/internal/fsx"
)

func TestPinnedCoreHashAndELFArm64(t *testing.T) {
	path := filepath.Join("..", "..", "..", "module", "bin", "mihomo")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("pinned core not present: %v", err)
	}
	if got := fsx.SHA256Bytes(data); got != PinnedSHA256 {
		t.Errorf("pinned core sha256 drift: got %s want %s", got, PinnedSHA256)
	}
	if err := VerifyELFArm64(data); err != nil {
		t.Errorf("pinned core rejected by ELF check: %v", err)
	}
	if err := VerifyELFArm64([]byte("not an elf")); err == nil {
		t.Error("text accepted as ELF")
	}
	bad := make([]byte, 64)
	copy(bad, data[:64])
	bad[18], bad[19] = 0x3e, 0x00 // x86-64
	if err := VerifyELFArm64(bad); err == nil {
		t.Error("x86-64 ELF accepted")
	}
}
