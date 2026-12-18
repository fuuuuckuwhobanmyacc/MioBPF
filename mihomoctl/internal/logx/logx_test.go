package logx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriterRotatesAtHardCapAndKeepsThreeFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mihomo.log")
	w, err := NewWriter(path, 10, 3)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if n, err := w.Write([]byte("12345")); err != nil || n != 5 {
			t.Fatalf("write %d: n=%d err=%v", i, n, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("got %d files, want active + .1 + .2: %v", len(entries), entries)
	}
	for _, suffix := range []string{"", ".1", ".2"} {
		st, err := os.Stat(path + suffix)
		if err != nil {
			t.Fatalf("missing %s: %v", suffix, err)
		}
		if st.Size() > 10 {
			t.Fatalf("%s size %d exceeds hard cap", suffix, st.Size())
		}
	}
	st, _ := os.Stat(path)
	if st.Size() != 10 {
		t.Fatalf("active size=%d, want full 10-byte window", st.Size())
	}
}

func TestWriterTruncatesOversizedSingleWriteTail(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "service.log")
	w, err := NewWriter(path, 10, 3)
	if err != nil {
		t.Fatal(err)
	}
	n, err := w.Write([]byte("0123456789ABCDEF"))
	if err != nil || n != 16 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	_ = w.Close()
	b, _ := os.ReadFile(path)
	if string(b) != "6789ABCDEF" || len(b) > 10 {
		t.Fatalf("oversized write retained %q", b)
	}
}

func TestExistingOversizedFileIsRotatedBeforeNextWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mihomo.log")
	if err := os.WriteFile(path, []byte("0123456789ABCDEF"), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := NewWriter(path, 10, 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	b, _ := os.ReadFile(path)
	if string(b) != "x" {
		t.Fatalf("new active=%q", b)
	}
	old, _ := os.ReadFile(path + ".1")
	if len(old) > 10 {
		t.Fatalf("archived oversized file left beyond cap: %d", len(old))
	}
}
