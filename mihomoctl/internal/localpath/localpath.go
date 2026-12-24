// Package localpath centralizes allowlist enforcement for local file update
// sources shared by subscription imports (subx) and rule-set refreshes
// (rulesx): one implementation of the M3/#011 hardening so the two surfaces
// cannot drift apart.
//
// Local sources (bare paths and file:// URLs) are restricted to Android
// user-writable storage directories. The list is fixed at compile time and
// deliberately not overridable — no environment variable, no config key —
// so a tampered config cannot widen the readable surface. Validation is pure
// path math plus symlink resolution; content is only ever read through the
// validated open fd (see OpenAndRead).
package localpath

import (
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"mihomoctl/internal/errs"
)

// AllowedRoots is the fixed production allowlist for local file sources:
// only Android user-writable storage directories. Everything else — module
// data dirs, /data/local/tmp, /data/adb, /data/system, /data/data, /proc,
// /sys — is rejected. On Android /sdcard is a symlink resolving into
// /storage/emulated/0, so both roots cover the same user storage layout.
var AllowedRoots = []string{"/sdcard/", "/storage/emulated/0/"}

// Kind classifies why a local source was rejected.
type Kind string

const (
	// Validation-phase kinds (before or while opening).
	KindEmpty    Kind = "empty"    // source is blank
	KindEncoding Kind = "encoding" // file:// percent-decoding failed
	KindScheme   Kind = "scheme"   // residual or unsupported scheme
	KindNUL      Kind = "nul"      // NUL byte inside the path
	KindOutside  Kind = "outside"  // cleaned path lies outside the allowed roots
	KindSymlink  Kind = "symlink"  // symlink-resolved target lies outside the roots
	KindMissing  Kind = "missing"  // path cannot be resolved (does not exist)
	// Read-phase kinds (after os.Open succeeded).
	KindOpen       Kind = "open"        // re-opening the path failed
	KindNotRegular Kind = "not_regular" // opened file is not a regular file
	KindTooLarge   Kind = "too_large"   // content exceeds the byte cap
	KindRead       Kind = "read"        // I/O error while reading the fd
)

// Code maps the rejection kind to the machine-readable error code callers
// should surface: usage for malformed input, path_not_allowed for allowlist
// violations, not_found for unresolvable/non-regular paths, fetch_failed for
// size and I/O failures.
func (k Kind) Code() string {
	switch k {
	case KindOutside, KindSymlink:
		return "path_not_allowed"
	case KindMissing, KindOpen, KindNotRegular:
		return errs.CodeNotFound
	case KindTooLarge, KindRead:
		return errs.CodeFetch
	default:
		return errs.CodeUsage
	}
}

// Reject carries the classification of a rejected local source. Path holds
// the normalized (cleaned) path involved and is empty for kinds that fail
// before normalization (Empty/Encoding/Scheme/NUL). Err carries the
// underlying open/read error when one exists. Callers format their own
// user-facing messages from Kind, so each surface keeps its own wording.
type Reject struct {
	Kind Kind
	Path string
	Err  error
}

// WithinRoots reports whether p lies strictly inside one of roots. p and each
// root are normalized with filepath.Clean, and each root is further normalized
// to a directory prefix ending in the separator, so the root directory itself
// and lookalike prefixes ("/sdcardX/...") never match. Cleaning p inside the
// function keeps the prefix check platform-consistent (Windows separators)
// regardless of whether the caller already cleaned.
func WithinRoots(p string, roots []string) bool {
	sep := string(filepath.Separator)
	p = filepath.Clean(p)
	for _, root := range roots {
		r := filepath.Clean(root)
		if !strings.HasSuffix(r, sep) {
			r += sep
		}
		if strings.HasPrefix(p, r) {
			return true
		}
	}
	return false
}

// Validate normalizes a local source path and enforces the allowlist. It is
// the single shared validation implementation used by both update surfaces:
//
//   - file:// sources are percent-decoded exactly once before normalization,
//     so %2e%2e cannot smuggle traversal past Clean (double-encoded input
//     stays a literal, never-decoded-again filename).
//   - the cleaned path must lie inside one of roots; this check happens
//     before any filesystem access beyond symlink resolution.
//   - filepath.EvalSymlinks resolves the path and the resolved target is
//     re-checked against the same roots, so a symlink cannot escape user
//     storage.
//
// roots is injectable for tests; production callers always pass
// AllowedRoots. A nil *Reject means "allowed"; the returned string is the
// cleaned path.
func Validate(src string, roots []string) (string, *Reject) {
	s := strings.TrimSpace(src)
	if s == "" {
		return "", &Reject{Kind: KindEmpty}
	}
	if strings.HasPrefix(s, "file://") {
		s = strings.TrimPrefix(s, "file://")
		decoded, derr := url.PathUnescape(s)
		if derr != nil {
			return "", &Reject{Kind: KindEncoding}
		}
		s = decoded
	}
	if strings.Contains(s, "://") {
		return "", &Reject{Kind: KindScheme}
	}
	if strings.ContainsRune(s, 0) {
		return "", &Reject{Kind: KindNUL}
	}
	clean := filepath.Clean(s)
	if !WithinRoots(clean, roots) {
		return "", &Reject{Kind: KindOutside, Path: clean}
	}
	resolved, rerr := filepath.EvalSymlinks(clean)
	if rerr != nil {
		return "", &Reject{Kind: KindMissing, Path: clean}
	}
	if !WithinRoots(resolved, roots) {
		return "", &Reject{Kind: KindSymlink, Path: clean}
	}
	return clean, nil
}

// OpenAndRead validates a local source, opens it once, re-validates after
// open (TOCTOU guard), and reads the content from the open fd only — never
// re-opened by path — capped at maxBytes. This is the single shared read
// implementation: the post-open recheck runs the same Validate, so a path
// swapped between validation and open (e.g. into a symlink pointing outside
// the allowed roots) is rejected and the already-open fd is closed unread.
// The post-open-recheck approach is chosen over syscall.O_NOFOLLOW because
// O_NOFOLLOW is Linux-only (would need build-tagged opens, diverging host
// from Android) and only guards the final path component anyway.
//
// roots and maxBytes are injectable for tests; production callers always
// pass AllowedRoots and their own fixed cap. Every failure is returned as a
// classified *Reject; callers map Kind to their error type and wording.
func OpenAndRead(src string, roots []string, maxBytes int64) ([]byte, *Reject) {
	clean, rej := Validate(src, roots)
	if rej != nil {
		return nil, rej
	}
	f, err := os.Open(clean)
	if err != nil {
		return nil, &Reject{Kind: KindOpen, Path: clean, Err: err}
	}
	defer f.Close()
	// TOCTOU guard: re-run the full validation against the opened path. If it
	// was swapped in the validation→open window, the recheck rejects and the
	// fd is closed unread; content below comes from the fd (the file as of
	// open time), not from a path re-open.
	if _, rej := Validate(clean, roots); rej != nil {
		return nil, rej
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, &Reject{Kind: KindNotRegular, Path: clean, Err: err}
	}
	if st.Size() > maxBytes {
		return nil, &Reject{Kind: KindTooLarge, Path: clean}
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, &Reject{Kind: KindRead, Path: clean, Err: err}
	}
	if int64(len(data)) > maxBytes {
		return nil, &Reject{Kind: KindTooLarge, Path: clean}
	}
	return data, nil
}
