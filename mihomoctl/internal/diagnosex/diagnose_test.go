package diagnosex

import (
	"path/filepath"
	"testing"

	"mihomoctl/internal/buildinfo"
	"mihomoctl/internal/paths"
)

func TestSelfCLIInfoReportsVersionAndHash(t *testing.T) {
	info := selfCLIInfo()
	if info.Version != buildinfo.Version {
		t.Fatalf("version = %q, want %q", info.Version, buildinfo.Version)
	}
	if info.SHA256 == "" {
		t.Fatal("sha256 is empty; running binary could not be hashed")
	}
	if len(info.SHA256) != 64 {
		t.Fatalf("sha256 = %q, want 64 hex chars", info.SHA256)
	}
	if info.Size <= 0 {
		t.Fatalf("size = %d, want positive", info.Size)
	}
}

func TestBuildIncludesCLIInfo(t *testing.T) {
	root := t.TempDir()
	p := paths.Paths{
		ModuleDir:  root,
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
	}
	b := Build(p)
	if b.CLI == nil {
		t.Fatal("bundle CLI section is nil")
	}
	if b.CLI.Version != buildinfo.Version {
		t.Fatalf("bundle CLI version = %q, want %q", b.CLI.Version, buildinfo.Version)
	}
	if b.CLI.SHA256 == "" {
		t.Fatal("bundle CLI sha256 is empty")
	}
}
