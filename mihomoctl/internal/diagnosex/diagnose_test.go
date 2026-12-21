package diagnosex

import (
	"os"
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

func TestBuildIncludesCustomRulesFile(t *testing.T) {
	root := t.TempDir()
	p := paths.Paths{
		ModuleDir:  root,
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
	}
	find := func(b *Bundle, label string) *FileDiag {
		for i := range b.Files {
			if b.Files[i].Label == label {
				return &b.Files[i]
			}
		}
		return nil
	}
	b := Build(p)
	fd := find(b, "config/custom-rules.json")
	if fd == nil {
		t.Fatal("bundle is missing config/custom-rules.json")
	}
	if fd.Status != "missing" {
		t.Fatalf("absent file status = %q, want missing", fd.Status)
	}

	if err := os.MkdirAll(p.ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.CustomRulesFile(), []byte(`{"schema":1,"rules":[{"id":"r_0001","enabled":true,"action":"PROXY","type":"DOMAIN-SUFFIX","value":"example.com"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	b = Build(p)
	fd = find(b, "config/custom-rules.json")
	if fd == nil || fd.Status != "ok" || !fd.Exists {
		t.Fatalf("present file = %#v", fd)
	}

	if err := os.WriteFile(p.CustomRulesFile(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	b = Build(p)
	fd = find(b, "config/custom-rules.json")
	if fd == nil || fd.Status != "corrupt" {
		t.Fatalf("corrupt file = %#v, want corrupt", fd)
	}
}
