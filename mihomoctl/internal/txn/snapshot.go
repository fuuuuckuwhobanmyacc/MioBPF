// Package txn captures file snapshots so multi-file transactions can roll back
// cleanly when validation or a hot-reload call fails.
package txn

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"mihomoctl/internal/fsx"
)

type fileState struct {
	exists bool
	data   []byte
	mode   os.FileMode
}

// Snapshot is an in-memory snapshot for small files (config fragments,
// metadata, ...). Large binaries should use DiskSnapshot instead.
type Snapshot struct {
	order  []string
	files  map[string]fileState
	failed error
}

// Capture records the current state of each path (missing files are recorded as absent).
// If an existing file cannot be read, the snapshot is poisoned: Restore refuses
// to modify anything instead of treating the file as absent and deleting it.
func Capture(paths ...string) *Snapshot {
	s := &Snapshot{files: map[string]fileState{}}
	for _, p := range paths {
		if _, seen := s.files[p]; seen {
			continue
		}
		st, err := os.Stat(p)
		if err != nil {
			if !os.IsNotExist(err) && s.failed == nil {
				s.failed = fmt.Errorf("snapshot %s: %w", p, err)
			}
			s.files[p] = fileState{exists: false}
			s.order = append(s.order, p)
			continue
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			if s.failed == nil {
				s.failed = fmt.Errorf("snapshot %s: %w", p, rerr)
			}
			s.files[p] = fileState{exists: false}
		} else {
			s.files[p] = fileState{exists: true, data: data, mode: st.Mode().Perm()}
		}
		s.order = append(s.order, p)
	}
	return s
}

// Restore writes captured files back atomically and removes files that did not exist.
func (s *Snapshot) Restore() error {
	if s == nil {
		return nil
	}
	if s.failed != nil {
		return s.failed
	}
	var firstErr error
	for _, p := range s.order {
		st := s.files[p]
		if !st.exists {
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) && firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil && firstErr == nil {
			firstErr = err
			continue
		}
		if err := fsx.AtomicWriteFile(p, st.data, st.mode); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// diskEntry is one file tracked by DiskSnapshot.
type diskEntry struct {
	path   string
	backup string // snapshot copy; empty when the file was absent or already restored
	exists bool
	done   bool
}

// DiskSnapshot is a file-backed transaction snapshot that never holds file
// contents in memory. Existing files are preserved in the target's directory:
// a hard link is tried first (cheap on the same filesystem), otherwise the
// file is streamed to a temp file. Restore renames the copy back atomically.
//
// Hard links are only safe because callers replace files by writing a new
// inode and renaming it over the target (see corex.copyFileAtomic). In-place
// writes would also modify the snapshot copy.
type DiskSnapshot struct {
	entries []diskEntry
}

// linkFile is a variable so tests can simulate EXDEV/EPERM from overlay or
// bind-mounted module directories and exercise the streaming-copy fallback.
var linkFile = os.Link

// CaptureDisk snapshots paths without loading their contents into memory. A
// missing path is recorded as absent (Restore will remove it if created later).
// Any error leaves the originals untouched and cleans up partial snapshots.
func CaptureDisk(paths ...string) (*DiskSnapshot, error) {
	s := &DiskSnapshot{}
	seen := map[string]bool{}
	for _, p := range paths {
		if seen[p] {
			continue
		}
		seen[p] = true
		st, err := os.Stat(p)
		if err != nil {
			if os.IsNotExist(err) {
				s.entries = append(s.entries, diskEntry{path: p})
				continue
			}
			_ = s.Close()
			return nil, fmt.Errorf("snapshot %s: %w", p, err)
		}
		if !st.Mode().IsRegular() {
			_ = s.Close()
			return nil, fmt.Errorf("snapshot %s: not a regular file", p)
		}
		backup, cerr := snapshotFile(p, st.Mode().Perm())
		if cerr != nil {
			_ = s.Close()
			return nil, fmt.Errorf("snapshot %s: %w", p, cerr)
		}
		s.entries = append(s.entries, diskEntry{path: p, backup: backup, exists: true})
	}
	return s, nil
}

func snapshotFile(src string, mode os.FileMode) (string, error) {
	dir := filepath.Dir(src)
	pattern := "." + filepath.Base(src) + ".snap-*"
	// Reserve a unique name in the same directory, then link the source onto it.
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	if err := os.Remove(name); err != nil {
		return "", err
	}
	if err := linkFile(src, name); err == nil {
		return name, nil
	}
	// Hard links can fail on overlay/bind mounts (EXDEV, EPERM, ...): fall back
	// to a streaming copy in the same directory.
	return copyToTemp(src, dir, pattern, mode)
}

func copyToTemp(src, dir, pattern string, mode os.FileMode) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(name)
		}
	}()
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(name, mode); err != nil {
		return "", err
	}
	cleanup = false
	return name, nil
}

// SavedPath returns the on-disk snapshot copy for path, or "" when the file
// was absent at capture time, is unknown, or has already been restored.
func (s *DiskSnapshot) SavedPath(path string) string {
	if s == nil {
		return ""
	}
	for i := range s.entries {
		if s.entries[i].path == path && s.entries[i].exists {
			return s.entries[i].backup
		}
	}
	return ""
}

// Restore atomically renames every snapshot copy back over its target (or
// removes files that did not exist when captured). Entries already restored
// are skipped, so the call is idempotent.
func (s *DiskSnapshot) Restore() error {
	if s == nil {
		return nil
	}
	var firstErr error
	for i := range s.entries {
		e := &s.entries[i]
		if e.done {
			continue
		}
		if !e.exists {
			if err := os.Remove(e.path); err != nil && !os.IsNotExist(err) {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			e.done = true
			continue
		}
		if e.backup == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(e.path), 0o755); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := os.Rename(e.backup, e.path); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		e.backup = ""
		e.done = true
	}
	return firstErr
}

// Close removes snapshot copies that were not consumed by Restore. It is safe
// to call after a successful Restore.
func (s *DiskSnapshot) Close() error {
	if s == nil {
		return nil
	}
	var firstErr error
	for i := range s.entries {
		e := &s.entries[i]
		if e.backup == "" {
			continue
		}
		if err := os.Remove(e.backup); err != nil && !os.IsNotExist(err) {
			if firstErr == nil {
				firstErr = err
			}
		}
		e.backup = ""
	}
	return firstErr
}
