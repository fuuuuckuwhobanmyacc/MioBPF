// Package txn captures file snapshots so multi-file transactions can roll back
// cleanly when validation or a hot-reload call fails.
package txn

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"mihomoctl/internal/fsx"
)

type fileState struct {
	exists bool
	data   []byte
	mode   os.FileMode
}

// Snapshot is an in-memory snapshot for small files (config fragments,
// metadata, ...).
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
			if !os.IsNotExist(err) && !errors.Is(err, syscall.ENOTDIR) && s.failed == nil {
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
