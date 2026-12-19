package fsx

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTryAcquireLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auto.lock")
	l1, err := TryAcquireLock(path, time.Minute)
	if err != nil || l1 == nil {
		t.Fatalf("first TryAcquireLock: lock=%v err=%v", l1, err)
	}
	l2, err := TryAcquireLock(path, time.Minute)
	if err != nil || l2 != nil {
		t.Fatalf("second TryAcquireLock on live lock: lock=%v err=%v", l2, err)
	}
	l1.Release()

	l3, err := TryAcquireLock(path, time.Minute)
	if err != nil || l3 == nil {
		t.Fatalf("TryAcquireLock after release: lock=%v err=%v", l3, err)
	}
	old := time.Now().Add(-2 * time.Minute)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	l4, err := TryAcquireLock(path, time.Minute)
	if err != nil || l4 == nil {
		t.Fatalf("TryAcquireLock after stale: lock=%v err=%v", l4, err)
	}
	l4.Release()
}
