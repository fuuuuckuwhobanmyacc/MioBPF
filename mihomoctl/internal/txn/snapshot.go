// Package txn captures file snapshots so multi-file transactions can roll back
// cleanly when validation or a hot-reload call fails.
package txn

import (
	"os"
	"path/filepath"

	"mihomoctl/internal/fsx"
)

type fileState struct {
	exists bool
	data   []byte
	mode   os.FileMode
}

type Snapshot struct {
	order []string
	files map[string]fileState
}

// Capture records the current state of each path (missing files are recorded as absent).
func Capture(paths ...string) *Snapshot {
	s := &Snapshot{files: map[string]fileState{}}
	for _, p := range paths {
		if _, seen := s.files[p]; seen {
			continue
		}
		st, err := os.Stat(p)
		if err != nil {
			s.files[p] = fileState{exists: false}
			s.order = append(s.order, p)
			continue
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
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
