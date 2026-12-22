package corex

import (
	"os"
	"path/filepath"
	"testing"

	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
)

func TestPinnedCoreHashAndELFMachine(t *testing.T) {
	path := filepath.Join("..", "..", "..", "module", "bin", "mihomo")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("pinned core not present: %v", err)
	}
	if got := fsx.SHA256Bytes(data); got != PinnedSHA256 {
		t.Errorf("pinned core sha256 drift: got %s want %s", got, PinnedSHA256)
	}
	if len(data) < 64 || string(data[:4]) != "\x7fELF" || data[4] != 2 || data[5] != 1 || data[18] != 0xB7 || data[19] != 0 {
		t.Fatal("pinned core is not a 64-bit little-endian AArch64 ELF")
	}
}

func TestStatusOfPinnedCommitAndIdentity(t *testing.T) {
	core, err := filepath.Abs(filepath.Join("..", "..", "..", "module", "bin", "mihomo"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(core); err != nil {
		t.Skipf("pinned core not present: %v", err)
	}
	root := t.TempDir()
	st := StatusOf(paths.Paths{
		ModuleDir:  filepath.Join(root, "module"),
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
		CoreBin:    core,
	})
	if st.PinnedCommit != PinnedCommit || st.PinnedVersion != PinnedVersion || st.PinnedSHA256 != PinnedSHA256 {
		t.Fatalf("pinned identity not exposed: %+v", st)
	}
	if !st.MatchesPin || st.SHA256 != PinnedSHA256 || st.Version == "" {
		t.Fatalf("status did not match pinned core: %+v", st)
	}
}
