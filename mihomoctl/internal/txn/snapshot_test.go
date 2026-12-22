package txn

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCaptureReadErrorDoesNotDeleteOnRestore(t *testing.T) {
	dir := t.TempDir()
	// A directory makes os.Stat succeed but os.ReadFile fail on every OS.
	unreadable := filepath.Join(dir, "not-a-file")
	if err := os.Mkdir(unreadable, 0o755); err != nil {
		t.Fatal(err)
	}
	snap := Capture(unreadable)
	if err := snap.Restore(); err == nil {
		t.Fatal("Restore succeeded for a poisoned snapshot; want an error")
	}
	st, err := os.Stat(unreadable)
	if err != nil || !st.IsDir() {
		t.Fatalf("Restore removed/changed an unreadable path: stat=%v err=%v", st, err)
	}
}
