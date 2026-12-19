package txn

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// replaceFile mimics the atomic write+rename used by corex: it installs a new
// inode, so a hard-link snapshot of the previous file stays intact.
func replaceFile(t *testing.T, path, content string) {
	t.Helper()
	tmp := path + ".new"
	mustWriteFile(t, tmp, content)
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
}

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

func TestDiskSnapshotRestoresFilesAndRemovesNewOnes(t *testing.T) {
	dir := t.TempDir()
	core := filepath.Join(dir, "mihomo")
	bak := filepath.Join(dir, "mihomo.bak")
	meta := filepath.Join(dir, "core-meta.json")
	mustWriteFile(t, core, "old-core")
	mustWriteFile(t, bak, "old-bak")

	snap, err := CaptureDisk(core, bak, meta)
	if err != nil {
		t.Fatal(err)
	}
	savedCore := snap.SavedPath(core)
	if savedCore == "" {
		t.Fatal("SavedPath returned empty for an existing file")
	}
	if got := filepath.Dir(savedCore); got != dir {
		t.Fatalf("snapshot copy dir = %q, want target dir %q", got, dir)
	}
	if got := snap.SavedPath(meta); got != "" {
		t.Fatalf("SavedPath for a missing file = %q, want empty", got)
	}

	replaceFile(t, core, "new-core")
	replaceFile(t, bak, "new-bak")
	replaceFile(t, meta, "new-meta")

	if err := snap.Restore(); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{core: "old-core", bak: "old-bak"} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Fatalf("%s = %q (err=%v), want %q", path, data, err, want)
		}
	}
	if _, err := os.Stat(meta); !os.IsNotExist(err) {
		t.Fatalf("file created after capture was not removed: %v", err)
	}
	if _, err := os.Stat(savedCore); !os.IsNotExist(err) {
		t.Fatalf("snapshot copy %s was not consumed by Restore", savedCore)
	}
	if err := snap.Restore(); err != nil {
		t.Fatalf("second Restore should be a no-op: %v", err)
	}
	_ = snap.Close()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".snap-") {
			t.Errorf("leftover snapshot file: %s", e.Name())
		}
	}
}

func TestDiskSnapshotCloseRemovesUnusedCopies(t *testing.T) {
	dir := t.TempDir()
	core := filepath.Join(dir, "mihomo")
	mustWriteFile(t, core, "keep-me")
	snap, err := CaptureDisk(core)
	if err != nil {
		t.Fatal(err)
	}
	saved := snap.SavedPath(core)
	if err := snap.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(saved); !os.IsNotExist(err) {
		t.Fatalf("Close left snapshot copy %s behind: %v", saved, err)
	}
	data, err := os.ReadFile(core)
	if err != nil || string(data) != "keep-me" {
		t.Fatalf("Close touched the original: data=%q err=%v", data, err)
	}
}

func TestDiskSnapshotFallsBackToStreamingCopy(t *testing.T) {
	oldLink := linkFile
	linkFile = func(_, _ string) error { return errors.New("simulated EXDEV from overlayfs") }
	defer func() { linkFile = oldLink }()

	dir := t.TempDir()
	core := filepath.Join(dir, "mihomo")
	mustWriteFile(t, core, "old-core")
	snap, err := CaptureDisk(core)
	if err != nil {
		t.Fatal(err)
	}
	saved := snap.SavedPath(core)
	if saved == "" {
		t.Fatal("copy fallback did not produce a snapshot")
	}
	// Overwrite the original in place. A hard link would change with it; the
	// streaming-copy fallback must hold an independent copy.
	mustWriteFile(t, core, "in-place-write")
	if data, err := os.ReadFile(saved); err != nil || string(data) != "old-core" {
		t.Fatalf("fallback snapshot = %q (err=%v), want independent old-core", data, err)
	}
	if err := snap.Restore(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(core); err != nil || string(data) != "old-core" {
		t.Fatalf("Restore after fallback = %q (err=%v), want old-core", data, err)
	}
	_ = snap.Close()
}
