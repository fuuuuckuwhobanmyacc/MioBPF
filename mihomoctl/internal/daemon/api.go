package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/paths"
)

const (
	apiDefaultTimeout = 5 * time.Second
	apiMinTimeout     = 100 * time.Millisecond
	apiMaxTimeout     = 15 * time.Second
	apiMaxResponse    = 4 << 20
)

// apiBaseURL is the controller the daemon proxies to. Production always uses
// the fixed loopback endpoint 127.0.0.1:9090; tests may replace it with an
// httptest URL on 127.0.0.1.
var apiBaseURL = "http://127.0.0.1:9090"

var apiHTTPClient = &http.Client{Transport: &http.Transport{Proxy: nil}}

var errAPIResponseTooLarge = errors.New("controller response exceeds the 4 MiB limit")

type apiRequestParams struct {
	Method    string  `json:"method"`
	Path      string  `json:"path"`
	Body      *string `json:"body,omitempty"`
	TimeoutMS *int    `json:"timeout_ms,omitempty"`
}

func handleAPIRequest(req *Request) *Response {
	var p apiRequestParams
	if len(req.Params) == 0 || json.Unmarshal(req.Params, &p) != nil {
		return newErrorResponse(req.ID, "bad_params", "api.request requires params method and path")
	}
	if p.Method != http.MethodGet && p.Method != http.MethodPut {
		return newErrorResponse(req.ID, "bad_params", "api.request method must be GET or PUT")
	}
	if !strings.HasPrefix(p.Path, "/") || strings.ContainsAny(p.Path, " \t\r\n") {
		return newErrorResponse(req.ID, "bad_params", "api.request path must start with / and contain no whitespace")
	}
	base, err := url.Parse(apiBaseURL)
	if err != nil {
		return newErrorResponse(req.ID, "internal", "invalid controller base URL")
	}
	target, err := url.Parse(apiBaseURL + p.Path)
	if err != nil || target.Scheme != base.Scheme || target.Host != base.Host {
		return newErrorResponse(req.ID, "bad_params", "api.request path escapes the controller endpoint")
	}
	timeout := apiDefaultTimeout
	if p.TimeoutMS != nil {
		if *p.TimeoutMS < 100 || *p.TimeoutMS > 15000 {
			return newErrorResponse(req.ID, "bad_params", "api.request timeout_ms must be in 100..15000")
		}
		timeout = time.Duration(*p.TimeoutMS) * time.Millisecond
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	secret := controllerSecret()
	status, body, rerr := doAPIRequest(ctx, p.Method, target.String(), p.Body, secret)
	if rerr != nil {
		return apiErrorResponse(req.ID, rerr)
	}
	if status == http.StatusUnauthorized {
		// Force a fresh read of the configured secret, then retry exactly once.
		_, fresh := configx.ControllerFromDisk(paths.Load())
		if fresh != "" {
			status, body, rerr = doAPIRequest(ctx, p.Method, target.String(), p.Body, fresh)
			if rerr != nil {
				return apiErrorResponse(req.ID, rerr)
			}
		}
	}
	return &Response{
		V:  ProtocolVersion,
		ID: req.ID,
		OK: true,
		Result: map[string]any{
			"status": status,
			"body":   body,
		},
	}
}

func controllerSecret() string {
	_, secret := configx.ControllerFromDisk(paths.Load())
	return secret
}

func apiErrorResponse(id string, err error) *Response {
	if errors.Is(err, errAPIResponseTooLarge) {
		return newErrorResponse(id, "response_too_large", err.Error())
	}
	return newErrorResponse(id, "api_error", err.Error())
}

func doAPIRequest(ctx context.Context, method, target string, body *string, secret string) (int, string, error) {
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(*body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return 0, "", err
	}
	if secret != "" {
		httpReq.Header.Set("Authorization", "Bearer "+secret)
	}
	if body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	resp, err := apiHTTPClient.Do(httpReq)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, apiMaxResponse+1))
	if err != nil {
		return 0, "", err
	}
	if len(data) > apiMaxResponse {
		return 0, "", errAPIResponseTooLarge
	}
	return resp.StatusCode, string(data), nil
}
