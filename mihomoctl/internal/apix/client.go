// Package apix is a minimal client for the mihomo external controller API.
package apix

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mihomoctl/internal/errs"
	"mihomoctl/internal/redact"
)

type Client struct {
	Base   string
	Secret string
	HTTP   *http.Client
}

func normalizeBase(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		addr = "127.0.0.1:9090"
	}
	if !strings.Contains(addr, "://") {
		addr = "http://" + addr
	}
	u, err := url.Parse(addr)
	if err == nil {
		host := u.Host
		if h, p, serr := net.SplitHostPort(host); serr == nil {
			if h == "" || h == "0.0.0.0" || h == "::" || h == "[::]" {
				host = net.JoinHostPort("127.0.0.1", p)
			}
		}
		u.Host = host
		u.Path = ""
		u.RawQuery = ""
		addr = strings.TrimRight(u.String(), "/")
	}
	return addr
}

func New(addr, secret string) *Client {
	return &Client{
		Base:   normalizeBase(addr),
		Secret: secret,
		HTTP:   &http.Client{Timeout: 12 * time.Second},
	}
}

func esc(name string) string { return url.PathEscape(name) }

// Do performs a controller request. It returns status and raw body.
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, body any) (int, []byte, error) {
	u := c.Base + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, errs.Wrap(errs.CodeInternal, err, "encode request")
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return 0, nil, errs.Wrap(errs.CodeUsage, err, "build request")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, errs.Wrap(errs.CodeAPI, err, "controller request %s %s failed", method, path)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := redact.String(strings.TrimSpace(string(data)))
		if len(msg) > 400 {
			msg = msg[:400]
		}
		return resp.StatusCode, data, errs.New(errs.CodeAPI, "controller returned %d for %s %s: %s", resp.StatusCode, method, path, msg)
	}
	return resp.StatusCode, data, nil
}

func (c *Client) GetJSON(ctx context.Context, path string, query url.Values, out any) error {
	_, data, err := c.Do(ctx, http.MethodGet, path, query, nil)
	if err != nil {
		return err
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return errs.Wrap(errs.CodeCorrupt, err, "decode controller response")
		}
	}
	return nil
}

func (c *Client) Version(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	err := c.GetJSON(ctx, "/version", nil, &out)
	return out, err
}

func (c *Client) EbpfSummary(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	err := c.GetJSON(ctx, "/ebpf/summary", nil, &out)
	return out, err
}

// EbpfDiagnostics requests the detailed eBPF inspection payload. It returns
// the HTTP status even on an error so callers can distinguish 429 (inspection
// already in progress) from an unreachable controller. The summary endpoint is
// intentionally left for the lightweight status/Dashboard path.
func (c *Client) EbpfDiagnostics(ctx context.Context) (int, map[string]any, error) {
	status, data, err := c.Do(ctx, http.MethodGet, "/ebpf", nil, nil)
	if err != nil {
		return status, nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return status, nil, errs.Wrap(errs.CodeCorrupt, err, "decode controller response")
	}
	if out == nil {
		return status, nil, errs.New(errs.CodeCorrupt, "decode controller response: empty JSON object")
	}
	return status, out, nil
}

func (c *Client) DelayProxy(ctx context.Context, name, testURL string, timeoutMs int) (map[string]any, error) {
	q := url.Values{"url": {testURL}, "timeout": {fmt.Sprint(timeoutMs)}}
	var out map[string]any
	err := c.GetJSON(ctx, "/proxies/"+esc(name)+"/delay", q, &out)
	return out, err
}

func (c *Client) DelayProviderProxy(ctx context.Context, provider, name, testURL string, timeoutMs int) (map[string]any, error) {
	q := url.Values{"url": {testURL}, "timeout": {fmt.Sprint(timeoutMs)}}
	var out map[string]any
	err := c.GetJSON(ctx, "/providers/proxies/"+esc(provider)+"/"+esc(name)+"/healthcheck", q, &out)
	return out, err
}

func (c *Client) DelayGroup(ctx context.Context, group, testURL string, timeoutMs int) (map[string]any, error) {
	q := url.Values{"url": {testURL}, "timeout": {fmt.Sprint(timeoutMs)}}
	var out map[string]any
	err := c.GetJSON(ctx, "/group/"+esc(group)+"/delay", q, &out)
	return out, err
}

func (c *Client) SmartWeights(ctx context.Context, group string) (map[string]any, error) {
	var out map[string]any
	err := c.GetJSON(ctx, "/group/"+esc(group)+"/weights", nil, &out)
	return out, err
}

func (c *Client) SmartFlush(ctx context.Context) error {
	_, _, err := c.Do(ctx, http.MethodPost, "/cache/smart/flush", nil, nil)
	return err
}

func (c *Client) UpdateProxyProvider(ctx context.Context, name string) error {
	_, _, err := c.Do(ctx, http.MethodPut, "/providers/proxies/"+esc(name), nil, nil)
	return err
}

func (c *Client) UpdateRuleProvider(ctx context.Context, name string) error {
	_, _, err := c.Do(ctx, http.MethodPut, "/providers/rules/"+esc(name), nil, nil)
	return err
}

func (c *Client) ReloadConfig(ctx context.Context, configPath string, force bool) error {
	q := url.Values{}
	if force {
		q.Set("force", "true")
	}
	_, _, err := c.Do(ctx, http.MethodPut, "/configs", q, map[string]string{"path": configPath})
	return err
}
