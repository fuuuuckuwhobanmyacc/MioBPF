package subx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/fetchx"
	"mihomoctl/internal/httpc"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
)

const (
	// subscriptionProbeTimeout bounds connect / TLS handshake / response-header
	// phases only. A slow or black-holed host fails fast so auto can switch
	// transport. It does not limit body download of a large subscription.
	subscriptionProbeTimeout = 4 * time.Second
	// subscriptionFetchTimeout bounds the whole exchange (including body read)
	// so a 200 response whose body stalls mid-stream cannot hang forever.
	subscriptionFetchTimeout = 45 * time.Second
	// localSubMaxBytes caps a local subscription file (same limit as remote).
	localSubMaxBytes = 40 << 20
)

// localSubAllowedRoots is the fixed production allowlist for local
// subscription sources: only Android user-writable storage directories.
// Everything else — module data dirs, /data/local/tmp, /data/adb,
// /data/system, /data/data, /proc, /sys — is rejected. Deliberately not
// overridable (no environment variable, no config key) so a tampered config
// cannot widen the readable surface.
var localSubAllowedRoots = []string{"/sdcard/", "/storage/emulated/0/"}

// pathWithinRoots reports whether p lies strictly inside one of roots. Each
// root is normalized to a directory prefix ending in the separator, so the
// root directory itself and lookalike prefixes ("/sdcardX/...") never match.
func pathWithinRoots(p string, roots []string) bool {
	sep := string(filepath.Separator)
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

// validateLocalSubPath normalizes a local subscription source and enforces
// the allowlist (M3 fix). file:// sources are percent-decoded before
// normalization so %2e%2e cannot smuggle traversal past Clean (decoding
// happens exactly once: double-encoded input stays literal). The cleaned path
// must be inside an allowed root, and its symlink-resolved target must be
// inside the same roots, so a symlink cannot escape user storage. roots is
// injectable for tests; production always passes localSubAllowedRoots.
func validateLocalSubPath(src string, roots []string) (string, error) {
	s := strings.TrimSpace(src)
	if s == "" {
		return "", fetchErr(false, errs.CodeUsage, "empty local subscription path")
	}
	if strings.HasPrefix(s, "file://") {
		s = strings.TrimPrefix(s, "file://")
		decoded, derr := url.PathUnescape(s)
		if derr != nil {
			return "", fetchErr(false, errs.CodeUsage, "invalid file:// URL encoding in local subscription source")
		}
		s = decoded
	}
	if strings.Contains(s, "://") {
		return "", fetchErr(false, errs.CodeUsage, "unsupported subscription scheme")
	}
	if strings.ContainsRune(s, 0) {
		return "", fetchErr(false, errs.CodeUsage, "local subscription path contains a NUL byte")
	}
	clean := filepath.Clean(s)
	if !pathWithinRoots(clean, roots) {
		return "", fetchErr(false, "path_not_allowed",
			"本地订阅文件需放在用户存储目录内（允许目录：%s）；路径 %s 不在允许范围内",
			strings.Join(roots, ", "), clean)
	}
	resolved, rerr := filepath.EvalSymlinks(clean)
	if rerr != nil {
		return "", fetchErr(false, errs.CodeNotFound, "local subscription file not found: %s", clean)
	}
	if !pathWithinRoots(resolved, roots) {
		return "", fetchErr(false, "path_not_allowed",
			"本地订阅文件需放在用户存储目录内（允许目录：%s）；路径 %s 经符号链接解析后指向允许范围之外",
			strings.Join(roots, ", "), clean)
	}
	return clean, nil
}

type fetched struct {
	data         []byte
	headers      string
	profileTitle string
	disposition  string
	kind         string
}

// FetchError carries whether an update failure is eligible for auto's single
// proxy retry. HTTP status errors, oversized bodies and local validation errors
// are never retryable.
type FetchError struct {
	Err       *errs.Error
	Retryable bool
}

func (e *FetchError) Error() string { return e.Err.Error() }
func (e *FetchError) Unwrap() error { return e.Err }

func fetchErr(retryable bool, code, format string, args ...any) error {
	return &FetchError{Err: errs.New(code, format, args...), Retryable: retryable}
}

func isRetryableFetch(err error) bool {
	var fe *FetchError
	return errors.As(err, &fe) && fe.Retryable
}

func isHTML(data []byte) bool {
	s := strings.TrimSpace(string(data))
	s = strings.TrimPrefix(s, "\ufeff")
	if s == "" {
		return false
	}
	low := strings.ToLower(s[:min(len(s), 512)])
	return strings.HasPrefix(low, "<") || strings.Contains(low, "<html")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

type fetchRoute struct {
	proxyURL string
}

// fetchAttempt downloads (or reads) a subscription into a temporary file, then
// loads it. Custom headers are sent in-process over HTTP; they never appear in
// any command line.
func fetchAttempt(p paths.Paths, src string, headers map[string]string, route fetchRoute) (*fetched, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil, fetchErr(false, errs.CodeUsage, "empty source URL/path")
	}
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		if err := os.MkdirAll(p.RuntimeDir, 0o755); err != nil {
			return nil, err
		}
		tmp, err := os.CreateTemp(p.RuntimeDir, ".fetch-*.tmp")
		if err != nil {
			return nil, fetchErr(false, errs.CodeInternal, "create fetch temp file: %v", err)
		}
		tmpPath := tmp.Name()
		_ = os.Chmod(tmpPath, 0o600)
		defer os.Remove(tmpPath)

		ctx, cancel := context.WithTimeout(context.Background(), subscriptionFetchTimeout)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
		if err != nil {
			_ = tmp.Close()
			return nil, fetchErr(false, errs.CodeUsage, "invalid subscription URL: %v", err)
		}
		uaSet := false
		keys := make([]string, 0, len(headers))
		for k := range headers {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if strings.EqualFold(k, "user-agent") {
				uaSet = true
			}
			req.Header.Set(k, headers[k])
		}
		if !uaSet {
			req.Header.Set("User-Agent", DefaultUA)
		}
		client := httpc.New(httpc.Options{ProbeTimeout: subscriptionProbeTimeout, DirectResolver: newDirectHostResolver(p)})
		if route.proxyURL != "" {
			u, perr := httpc.ProxyURLFromString(route.proxyURL)
			if perr != nil {
				_ = tmp.Close()
				return nil, fetchErr(false, errs.CodeUsage, "invalid local proxy endpoint: %v", perr)
			}
			// Proxy mode must keep resolving targets at the core. Only the
			// direct transport bypasses FakeIP with a real-address dial.
			client = httpc.New(httpc.Options{ProbeTimeout: subscriptionProbeTimeout, ProxyURL: u})
		}
		resp, err := client.Do(req)
		if err != nil {
			_ = tmp.Close()
			// Any transport error produced by client.Do is a network, TLS or
			// timeout failure and is the only category eligible for auto retry.
			return nil, fetchErr(true, errs.CodeFetch, "download subscription failed: %v", err)
		}
		defer resp.Body.Close()
		profileTitle := resp.Header.Get("Profile-Title")
		disposition := resp.Header.Get("Content-Disposition")
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = tmp.Close()
			return nil, fetchErr(false, errs.CodeFetch, "subscription server returned HTTP %d", resp.StatusCode)
		}
		const maxSize = 40 << 20
		n, cerr := io.Copy(tmp, io.LimitReader(resp.Body, maxSize+1))
		if cerr != nil {
			_ = tmp.Close()
			return nil, fetchErr(true, errs.CodeFetch, "download subscription body failed: %v", cerr)
		}
		if n > maxSize {
			_ = tmp.Close()
			return nil, fetchErr(false, errs.CodeFetch, "subscription body exceeds %d bytes", maxSize)
		}
		if err := tmp.Close(); err != nil {
			return nil, fetchErr(false, errs.CodeInternal, "close fetch temp file: %v", err)
		}
		data, err := os.ReadFile(tmpPath)
		if err != nil {
			return nil, fetchErr(false, errs.CodeFetch, "read downloaded subscription: %v", err)
		}
		return &fetched{
			data:         data,
			headers:      resp.Header.Get("Subscription-Userinfo"),
			profileTitle: profileTitle,
			disposition:  disposition,
			kind:         "remote",
		}, nil
	}

	// M3 fix: local sources are allowlisted to user storage directories
	// before anything touches the filesystem.
	clean, verr := validateLocalSubPath(src, localSubAllowedRoots)
	if verr != nil {
		return nil, verr
	}
	f, err := os.Open(clean)
	if err != nil {
		return nil, fetchErr(false, errs.CodeNotFound, "local subscription file not found: %s", clean)
	}
	defer f.Close()
	// TOCTOU guard (post-open recheck): re-run the full validation against the
	// opened path. If the path was swapped (e.g. turned into a symlink pointing
	// outside user storage) between validation and open, the recheck rejects it
	// and the already-open fd is closed unread. Content is read from the fd,
	// never re-opened by path. Chosen over O_NOFOLLOW because O_NOFOLLOW is
	// Linux-only (would need build-tagged opens, diverging host from Android)
	// and only guards the final path component anyway; see the task report.
	if _, verr := validateLocalSubPath(clean, localSubAllowedRoots); verr != nil {
		return nil, verr
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, fetchErr(false, errs.CodeNotFound, "local subscription file not found: %s", clean)
	}
	if st.Size() > localSubMaxBytes {
		return nil, fetchErr(false, errs.CodeFetch, "local subscription file too large")
	}
	data, err := io.ReadAll(io.LimitReader(f, localSubMaxBytes+1))
	if err != nil {
		return nil, fetchErr(false, errs.CodeFetch, "read local subscription: %v", err)
	}
	if int64(len(data)) > localSubMaxBytes {
		return nil, fetchErr(false, errs.CodeFetch, "local subscription file too large")
	}
	return &fetched{data: data, kind: "local"}, nil
}

func localMixedPort(p paths.Paths) (int, error) {
	return fetchx.MixedPort(p)
}

func coreRunning(p paths.Paths) bool {
	running, _ := proc.IsRunning(p)
	return running
}

// fetchWithMode implements the three update transport policies. The returned
// usedMode is the actual channel of the last attempt (direct or proxy), which
// callers persist in last_update_mode.
func fetchWithMode(p paths.Paths, sub *Sub, override string, headers map[string]string) (*fetched, string, error) {
	mode := sub.UpdateMode
	if strings.TrimSpace(override) != "" {
		var err error
		mode, err = NormalizeUpdateMode(override)
		if err != nil {
			return nil, "", err
		}
	}
	if mode == "" {
		mode = UpdateModeAuto
	}
	if inferSourceType(sub.URL) != SourceRemote {
		f, err := fetchAttempt(p, sub.URL, headers, fetchRoute{})
		return f, UpdateModeDirect, err
	}
	direct := fetchRoute{}
	proxy := fetchRoute{}

	switch mode {
	case UpdateModeDirect:
		f, err := fetchAttempt(p, sub.URL, headers, direct)
		return f, UpdateModeDirect, err
	case UpdateModeProxy:
		if !coreRunning(p) {
			return nil, UpdateModeProxy, errs.New("core_not_running", "proxy update mode requires the core to be running; it was not started automatically")
		}
		port, err := localMixedPort(p)
		if err != nil {
			return nil, UpdateModeProxy, err
		}
		proxy.proxyURL = httpc.ProxyURL(port).String()
		f, ferr := fetchAttempt(p, sub.URL, headers, proxy)
		if ferr != nil {
			return nil, UpdateModeProxy, errs.New(errs.CodeFetch, "proxy update through local mixed-port failed (the current PROXY node may be unable to reach the subscription source; switch node/DIRECT or use auto/direct): %v", ferr)
		}
		return f, UpdateModeProxy, nil
	case UpdateModeAuto:
		return fetchAuto(p, sub, headers, direct, proxy)
	default:
		return nil, "", errs.New(errs.CodeUsage, "invalid update_mode %q", mode)
	}
}

// fetchAuto implements auto transport: always try direct first, then fall back
// to the local proxy only on retryable transport failures (network / DNS / TLS
// / timeout under the 4s probe). Direct-first is deliberate: refreshing a
// subscription is commonly done exactly when the current proxy node is down,
// so the update must not depend on a possibly broken proxy chain. The 4s probe
// bounds a direct-blocked source, so the original "wait 15-30s" problem is
// already solved without remembering the last channel. last_update_mode is
// recorded for diagnostics only and never influences this choice. HTTP status
// errors and validation errors are never retried.
func fetchAuto(p paths.Paths, sub *Sub, headers map[string]string, direct, proxy fetchRoute) (*fetched, string, error) {
	f, derr := fetchAttempt(p, sub.URL, headers, direct)
	if derr == nil {
		return f, UpdateModeDirect, nil
	}
	if !isRetryableFetch(derr) || !coreRunning(p) {
		return nil, UpdateModeDirect, derr
	}
	port, perr := localMixedPort(p)
	if perr != nil {
		return nil, UpdateModeDirect, derr
	}
	proxy.proxyURL = httpc.ProxyURL(port).String()
	f2, ferr := fetchAttempt(p, sub.URL, headers, proxy)
	if ferr != nil {
		return nil, UpdateModeProxy, errs.New(errs.CodeFetch, "direct update failed: %v; proxy retry through local mixed-port failed (the current PROXY node may be unable to reach the subscription source; switch node/DIRECT or use direct): %v", derr, ferr)
	}
	return f2, UpdateModeProxy, nil
}

func ParseHeadersInput(content []byte) (map[string]string, error) {
	trimmed := strings.TrimSpace(string(content))
	if trimmed == "" {
		return nil, nil
	}
	out := map[string]string{}
	if strings.HasPrefix(trimmed, "{") {
		if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
			return nil, errs.New(errs.CodeUsage, "headers JSON is invalid: %v", err)
		}
	} else {
		for i, line := range strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			idx := strings.Index(line, ":")
			if idx <= 0 {
				return nil, errs.New(errs.CodeUsage, "invalid headers line %d: expected 'Name: Value'", i+1)
			}
			k := strings.TrimSpace(line[:idx])
			v := strings.TrimSpace(line[idx+1:])
			out[k] = v
		}
	}
	for k, v := range out {
		if strings.TrimSpace(k) == "" || strings.ContainsAny(k, "\r\n:") || strings.ContainsAny(v, "\r\n") {
			return nil, errs.New(errs.CodeUsage, "invalid custom header name or value")
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

var _ = fmt.Sprint
