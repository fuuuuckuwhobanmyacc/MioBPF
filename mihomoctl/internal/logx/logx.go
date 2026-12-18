// Package logx provides bounded log files. A log file never grows beyond max
// bytes while it is written through Writer; at most keep generations exist.
package logx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	DefaultMaxBytes int64 = 4 << 20 // 4 MiB
	DefaultKeep           = 3       // active + .1 + .2
)

// Writer is an append-only rotating log writer. It is safe for concurrent use
// inside one process. mihomo.log has a dedicated logpipe process as its only
// writer; other logs are written by short-lived CLI processes.
type Writer struct {
	mu   sync.Mutex
	path string
	max  int64
	keep int
	f    *os.File
	size int64
}

func NewWriter(path string, max int64, keep int) (*Writer, error) {
	if max <= 0 {
		max = DefaultMaxBytes
	}
	if keep < 1 {
		keep = 1
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	w := &Writer{path: path, max: max, keep: keep, f: f, size: st.Size()}
	if w.size > max {
		// Recover a pre-existing oversized active file by reducing it to its
		// last max bytes. Never leave an oversized generation behind.
		_ = f.Close()
		w.f = nil
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil, rerr
		}
		if int64(len(data)) > max {
			data = data[int64(len(data))-max:]
		}
		if werr := os.WriteFile(path, data, 0o600); werr != nil {
			return nil, werr
		}
		f, oerr := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if oerr != nil {
			return nil, oerr
		}
		w.f = f
		w.size = int64(len(data))
	}
	return w, nil
}

func shiftSuffix(i int) string { return fmt.Sprintf(".%d", i) }

func (w *Writer) rotateLocked() error {
	if w.f != nil {
		_ = w.f.Close()
		w.f = nil
	}
	// Keep total files == keep: drop the oldest suffix, shift the rest down.
	if w.keep <= 1 {
		_ = os.Remove(w.path)
	} else {
		_ = os.Remove(w.path + shiftSuffix(w.keep-1))
		for i := w.keep - 2; i >= 1; i-- {
			_ = os.Rename(w.path+shiftSuffix(i), w.path+shiftSuffix(i+1))
		}
		_ = os.Rename(w.path, w.path+shiftSuffix(1))
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_ = os.Chmod(w.path, 0o600)
	w.f = f
	w.size = 0
	return nil
}

// Write records p, rotating before a write that would cross max. If a single
// write is larger than max, only its tail is retained so the active file never
// exceeds the limit. The returned count always reports len(p) on success.
func (w *Writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return 0, os.ErrClosed
	}
	originalLen := len(p)
	if originalLen == 0 {
		return 0, nil
	}
	if int64(len(p)) > w.max {
		p = p[int64(len(p))-w.max:]
	}
	if w.size > 0 && w.size+int64(len(p)) > w.max {
		if err := w.rotateLocked(); err != nil {
			return 0, err
		}
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	if err != nil {
		return 0, err
	}
	return originalLen, nil
}

func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return nil
	}
	err := w.f.Close()
	w.f = nil
	return err
}

// RotateFile performs a bounded one-shot rotation used by POSIX service.sh and
// by tests. keep counts the active file plus archived suffixes.
func RotateFile(path string, max int64, keep int) error {
	w, err := NewWriter(path, max, keep)
	if err != nil {
		return err
	}
	return w.Close()
}

// AppendLine writes one redacted event line to a rotating log. Callers must
// redact secrets before calling. It is intentionally small and synchronous so
// subscription failures can be diagnosed even when the core is stopped.
func AppendLine(path, line string, max int64, keep int) error {
	w, err := NewWriter(path, max, keep)
	if err != nil {
		return err
	}
	defer w.Close()
	if !strings.HasSuffix(line, "\n") {
		line += "\n"
	}
	_, err = w.Write([]byte(line))
	return err
}

// Event formats a timestamped diagnostic log line.
func Event(scope, format string, args ...any) string {
	return time.Now().Format(time.RFC3339) + " [" + scope + "] " + fmt.Sprintf(format, args...)
}
