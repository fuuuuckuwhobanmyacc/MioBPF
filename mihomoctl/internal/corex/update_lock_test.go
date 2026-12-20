package corex

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
)

func coreTestPaths(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	t.Setenv("MIHOMO_DEV_ROOT", "")
	t.Setenv("MIHOMO_MODULE_DIR", filepath.Join(root, "module"))
	t.Setenv("MIHOMO_DATA_DIR", filepath.Join(root, "data"))
	t.Setenv("MIHOMO_RUNTIME_DIR", filepath.Join(root, "runtime"))
	t.Setenv("MIHOMO_CORE_BIN", "")
	p := paths.Load()
	if err := p.EnsureDataDirs(); err != nil {
		t.Fatalf("ensure dirs: %v", err)
	}
	// A current core binary and runtime config are required before Update runs.
	if err := os.MkdirAll(filepath.Dir(p.CoreBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.CoreBin, []byte("current-core"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.RuntimeConfig(), []byte("mode: rule\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestUpdateDoesNotHoldLockDuringDownload proves the network fetch happens
// outside the CLI lock: while a slow response is in flight, another command
// (TryAcquireLock) must be able to take the lock immediately.
func TestUpdateDoesNotHoldLockDuringDownload(t *testing.T) {
	p := coreTestPaths(t)
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
		_, _ = w.Write([]byte("not an elf"))
	}))
	defer srv.Close()

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = Update(p, UpdateOptions{Source: srv.URL, Timeout: 10 * time.Second})
	}()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("download never started")
	}

	// The lock must be free while the (slow) download is in flight.
	lock, err := fsx.TryAcquireLock(p.LockFile(), 0)
	if err != nil {
		close(release)
		t.Fatalf("CLI lock was held during download: %v", err)
	}
	lock.Release()

	close(release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Update did not finish after server released")
	}
}

// TestUpdateValidationFailureLeavesCoreIntact checks that a rejected download
// (bad ELF) does not touch the current core and leaves no temp files behind.
func TestUpdateValidationFailureLeavesCoreIntact(t *testing.T) {
	p := coreTestPaths(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not an elf"))
	}))
	defer srv.Close()

	before, _ := fsx.SHA256File(p.CoreBin)
	if _, err := Update(p, UpdateOptions{Source: srv.URL, Timeout: 5 * time.Second}); err == nil {
		t.Fatal("Update should reject a non-ELF download")
	}
	after, _ := fsx.SHA256File(p.CoreBin)
	if before != after {
		t.Fatalf("current core changed on validation failure: %s -> %s", before, after)
	}
	if _, err := os.Stat(p.CoreBak()); !os.IsNotExist(err) {
		t.Fatalf("backup should not be created on validation failure: %v", err)
	}
	matches, _ := filepath.Glob(filepath.Join(p.DataDir, "runtime", ".core-download-*.tmp"))
	if len(matches) != 0 {
		t.Fatalf("download temp files left behind: %v", matches)
	}
}
