package proc

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mihomoctl/internal/paths"
)

func restartTestPaths(t *testing.T) paths.Paths {
	t.Helper()
	root := t.TempDir()
	p := paths.Paths{
		ModuleDir:  filepath.Join(root, "module"),
		DataDir:    filepath.Join(root, "data"),
		RuntimeDir: filepath.Join(root, "runtime"),
	}
	if err := p.EnsureDataDirs(); err != nil {
		t.Fatalf("EnsureDataDirs: %v", err)
	}
	return p
}

func TestRestartIfNotStoppedHonorsStoppedMarker(t *testing.T) {
	p := restartTestPaths(t)
	if err := os.WriteFile(p.PidFile(), []byte("999999\n"), 0o600); err != nil {
		t.Fatalf("write pid: %v", err)
	}
	if err := os.WriteFile(p.StoppedMarker(), []byte("stopped\n"), 0o600); err != nil {
		t.Fatalf("write stopped marker: %v", err)
	}
	_, err := RestartIfNotStopped(p, StartOptions{Timeout: time.Second})
	if !errors.Is(err, ErrStoppedByUser) {
		t.Fatalf("err=%v, want ErrStoppedByUser", err)
	}
	if _, serr := os.Stat(p.StoppedMarker()); serr != nil {
		t.Fatalf("stopped marker must be preserved: %v", serr)
	}
}

func TestRestartIfNotStoppedRequiresRunningCore(t *testing.T) {
	p := restartTestPaths(t)
	if err := os.Remove(p.PidFile()); err != nil && !os.IsNotExist(err) {
		t.Fatalf("remove pid: %v", err)
	}
	_, err := RestartIfNotStopped(p, StartOptions{Timeout: time.Second})
	if !errors.Is(err, ErrStoppedByUser) {
		t.Fatalf("not running err=%v, want ErrStoppedByUser", err)
	}
	if _, serr := os.Stat(p.StoppedMarker()); !os.IsNotExist(serr) {
		t.Fatalf("guard must not write a stopped marker: %v", serr)
	}
}
