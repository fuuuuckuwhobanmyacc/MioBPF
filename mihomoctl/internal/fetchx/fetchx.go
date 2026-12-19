// Package fetchx shares HTTP fetch helpers between subscription and rule-set
// updates: local mixed-port discovery plus a direct-first auto transport that
// retries once through the local mixed-port proxy on transport failures.
package fetchx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/httpc"
	"mihomoctl/internal/paths"
)

const (
	DefaultDirectTimeout = 15 * time.Second
	DefaultProxyTimeout  = 45 * time.Second
)

// MixedPort resolves the local mixed-port from runtime/config.yaml.
func MixedPort(p paths.Paths) (int, error) {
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
		return 0, errs.New("proxy_unavailable", "requires a valid mixed-port in runtime/config.yaml")
	}
	return port, nil
}

// Options tunes a single auto fetch.
type Options struct {
	DirectTimeout time.Duration
	ProxyTimeout  time.Duration
	MaxBytes      int64
	UserAgent     string
	// DisableProxy limits the attempt to the direct transport only.
	DisableProxy bool
}

type fetchError struct {
	err       error
	retryable bool
}

func (e *fetchError) Error() string { return e.err.Error() }
func (e *fetchError) Unwrap() error { return e.err }

// GetAuto downloads rawurl directly first. Only transport failures (including
// timeouts and body read errors) are retried once through the local mixed-port
// proxy; HTTP status errors and oversized bodies are returned immediately.
func GetAuto(p paths.Paths, rawurl string, opts Options) ([]byte, string, error) {
	if opts.DirectTimeout <= 0 {
		opts.DirectTimeout = DefaultDirectTimeout
	}
	if opts.ProxyTimeout <= 0 {
		opts.ProxyTimeout = DefaultProxyTimeout
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = 64 << 20
	}
	if opts.UserAgent == "" {
		opts.UserAgent = "mihomoctl/1.0 (Clash.Meta)"
	}
	data, derr := getOnce(rawurl, nil, opts)
	if derr == nil {
		return data, "direct", nil
	}
	if opts.DisableProxy {
		return nil, "direct", derr
	}
	var fe *fetchError
	if !errors.As(derr, &fe) || !fe.retryable {
		return nil, "direct", derr
	}
	port, perr := MixedPort(p)
	if perr != nil {
		return nil, "direct", fmt.Errorf("direct fetch failed: %v; local mixed-port unavailable: %v", derr, perr)
	}
	data, ferr := getOnce(rawurl, httpc.ProxyURL(port), opts)
	if ferr != nil {
		return nil, "proxy", fmt.Errorf("direct fetch failed: %v; proxy retry through local mixed-port failed: %v", derr, ferr)
	}
	return data, "proxy", nil
}

func getOnce(rawurl string, proxyURL *url.URL, opts Options) ([]byte, error) {
	timeout := opts.DirectTimeout
	if proxyURL != nil {
		timeout = opts.ProxyTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
	if err != nil {
		return nil, &fetchError{err: errs.Wrap(errs.CodeUsage, err, "invalid URL"), retryable: false}
	}
	req.Header.Set("User-Agent", opts.UserAgent)
	client := httpc.New(httpc.Options{Timeout: timeout, ProxyURL: proxyURL})
	resp, err := client.Do(req)
	if err != nil {
		return nil, &fetchError{err: errs.Wrap(errs.CodeFetch, err, "download failed"), retryable: true}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &fetchError{err: errs.New(errs.CodeFetch, "server returned HTTP %d", resp.StatusCode), retryable: false}
	}
	buf, rerr := io.ReadAll(io.LimitReader(resp.Body, opts.MaxBytes+1))
	if rerr != nil {
		return nil, &fetchError{err: errs.Wrap(errs.CodeFetch, rerr, "read response body"), retryable: true}
	}
	if int64(len(buf)) > opts.MaxBytes {
		return nil, &fetchError{err: errs.New(errs.CodeFetch, "response exceeds %d bytes", opts.MaxBytes), retryable: false}
	}
	return buf, nil
}
