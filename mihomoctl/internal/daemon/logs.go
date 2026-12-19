package daemon

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
)

const (
	logsDefaultLines = 400
	logsMaxLines     = 2000
	logsMaxBytes     = 1 << 20
)

type logsTailParams struct {
	Target string `json:"target"`
	Lines  *int   `json:"lines,omitempty"`
}

func handleLogsTail(req *Request) *Response {
	var p logsTailParams
	if len(req.Params) == 0 || json.Unmarshal(req.Params, &p) != nil {
		return newErrorResponse(req.ID, "bad_params", "logs.tail requires params.target")
	}
	lines := logsDefaultLines
	if p.Lines != nil {
		if *p.Lines < 1 || *p.Lines > logsMaxLines {
			return newErrorResponse(req.ID, "bad_params", "logs.tail lines must be in 1..2000")
		}
		lines = *p.Lines
	}
	pp := paths.Load()
	var path string
	switch p.Target {
	case "core":
		path = pp.CoreLog()
	case "service":
		path = pp.ServiceLog()
	default:
		return newErrorResponse(req.ID, "bad_params", "logs.tail target must be core or service")
	}
	return &Response{
		V:  ProtocolVersion,
		ID: req.ID,
		OK: true,
		Result: map[string]any{
			"text": fsx.TailFile(path, lines, logsMaxBytes),
		},
	}
}

// ---- file.read -----------------------------------------------------------

const maxFileReadBytes = 2 << 20

type fileReadParams struct {
	Path string `json:"path"`
}

// resolveAllowedReadPath returns the canonical path of a whitelisted file.
// Only module.prop and diagnose-*.json files directly inside the data logs
// directory are accepted. The requested path and its symlink-resolved target
// must both be inside the whitelist: any symlink escape or traversal outside
// is rejected.
func resolveAllowedReadPath(p paths.Paths, requested string) (string, bool) {
	if requested == "" || !filepath.IsAbs(requested) {
		return "", false
	}
	clean := filepath.Clean(requested)

	// Reject a symlink as the final path component; allowed files are regular
	// files created by the module itself.
	if st, err := os.Lstat(clean); err != nil || !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", false
	}

	if prop := filepath.Join(p.ModuleDir, "module.prop"); resolved == prop {
		return resolved, true
	}
	logsDir, err := filepath.EvalSymlinks(p.LogsDir())
	if err != nil {
		return "", false
	}
	if filepath.Dir(resolved) != logsDir {
		return "", false
	}
	base := filepath.Base(resolved)
	if !strings.HasPrefix(base, "diagnose-") || !strings.HasSuffix(base, ".json") {
		return "", false
	}
	// Make sure the original request was not a path through a symlink that
	// merely happens to resolve to an allowed file.
	if filepath.Dir(filepath.Clean(requested)) != filepath.Clean(p.LogsDir()) && filepath.Dir(filepath.Clean(requested)) != filepath.Clean(p.ModuleDir) {
		return "", false
	}
	return resolved, true
}

func handleFileRead(req *Request) *Response {
	var p fileReadParams
	if len(req.Params) == 0 || json.Unmarshal(req.Params, &p) != nil || p.Path == "" {
		return newErrorResponse(req.ID, "bad_params", "file.read requires params.path")
	}
	pp := paths.Load()
	resolved, ok := resolveAllowedReadPath(pp, p.Path)
	if !ok {
		return newErrorResponse(req.ID, "not_allowed", "file is not in the file.read whitelist")
	}
	f, err := os.Open(resolved)
	if err != nil {
		return newErrorResponse(req.ID, "not_found", "file is not readable")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return newErrorResponse(req.ID, "not_allowed", "file is not a regular file")
	}
	if st.Size() > maxFileReadBytes {
		return newErrorResponse(req.ID, "file_too_large", "file exceeds the 2 MiB read limit")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileReadBytes+1))
	if err != nil {
		return newErrorResponse(req.ID, "internal", "read file failed")
	}
	if len(data) > maxFileReadBytes {
		return newErrorResponse(req.ID, "file_too_large", "file exceeds the 2 MiB read limit")
	}
	return &Response{
		V:  ProtocolVersion,
		ID: req.ID,
		OK: true,
		Result: map[string]any{
			"text": string(data),
		},
	}
}
