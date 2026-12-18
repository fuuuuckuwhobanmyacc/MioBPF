package subx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/httpc"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
)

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

		req, err := http.NewRequest(http.MethodGet, src, nil)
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
		client := httpc.New(httpc.Options{Timeout: 45 * time.Second, DirectResolver: newDirectHostResolver(p)})
		if route.proxyURL != "" {
			u, perr := httpc.ProxyURLFromString(route.proxyURL)
			if perr != nil {
				_ = tmp.Close()
				return nil, fetchErr(false, errs.CodeUsage, "invalid local proxy endpoint: %v", perr)
			}
			// Proxy mode must keep resolving targets at the core. Only the
			// direct transport bypasses FakeIP with a real-address dial.
			client = httpc.New(httpc.Options{Timeout: 45 * time.Second, ProxyURL: u})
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

	local := src
	if strings.HasPrefix(local, "file://") {
		local = strings.TrimPrefix(local, "file://")
	} else if strings.Contains(local, "://") {
		return nil, fetchErr(false, errs.CodeUsage, "unsupported subscription scheme")
	}
	st, err := os.Stat(local)
	if err != nil || st.IsDir() {
		return nil, fetchErr(false, errs.CodeNotFound, "local subscription file not found: %s", local)
	}
	if st.Size() > 40<<20 {
		return nil, fetchErr(false, errs.CodeFetch, "local subscription file too large")
	}
	data, err := os.ReadFile(local)
	if err != nil {
		return nil, fetchErr(false, errs.CodeFetch, "read local subscription: %v", err)
	}
	return &fetched{data: data, kind: "local"}, nil
}

func localMixedPort(p paths.Paths) (int, error) {
	merged, err := configx.LoadRuntimeMap(p)
	if err != nil {
		return 0, err
	}
	var port int
	switch v := merged["mixed-port"].(type) {
	case int:
		port = v
	case int64:
		port = int(v)
	case float64:
		port = int(v)
	case string:
		port, _ = strconv.Atoi(strings.TrimSpace(v))
	}
	if port < 1 || port > 65535 {
		return 0, errs.New("proxy_unavailable", "proxy update mode requires a valid mixed-port in runtime/config.yaml")
	}
	return port, nil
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
	default:
		return nil, "", errs.New(errs.CodeUsage, "invalid update_mode %q", mode)
	}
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
