package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"mihomoctl/internal/cmd"
)

// DefaultSocketAddress is the Linux abstract-namespace socket both sides use.
const DefaultSocketAddress = "@miobpf_ctl"

// ServerOptions configures a Server. Empty values select device defaults.
type ServerOptions struct {
	Socket       string
	PackagesList string
}

// Server is the privileged UDS endpoint. It answers meta.version and dispatches
// the whitelisted exec commands (read and write forms) plus api.request,
// logs.tail, file.read and metrics.proc; see handleRequest for the method set.
type Server struct {
	opt     ServerOptions
	auth    *PeerAuth
	sem     chan struct{}
	wg      sync.WaitGroup
	peerUID func(*net.UnixConn) (uint32, error)
}

func NewServer(opt ServerOptions) *Server {
	if strings.TrimSpace(opt.Socket) == "" {
		opt.Socket = DefaultSocketAddress
	}
	if strings.TrimSpace(opt.PackagesList) == "" {
		opt.PackagesList = DefaultPackagesListPath()
	}
	return &Server{
		opt:     opt,
		auth:    NewPeerAuth(opt.PackagesList),
		sem:     make(chan struct{}, MaxConns),
		peerUID: peerUID,
	}
}

// Serve listens on the Unix socket and serves until ctx is canceled or the
// listener fails. Each connection is handled in its own goroutine; at most
// MaxConns connections may be in flight, and excess connections are closed
// immediately without being read.
func (s *Server) Serve(ctx context.Context) error {
	ln, err := net.Listen("unix", s.opt.Socket)
	if err != nil {
		return err
	}
	defer ln.Close()

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			_ = ln.Close()
		case <-stop:
		}
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				s.wg.Wait()
				return nil
			}
			return err
		}
		select {
		case s.sem <- struct{}{}:
			s.wg.Add(1)
			go func(c net.Conn) {
				defer s.wg.Done()
				defer func() { <-s.sem }()
				s.handleConn(c)
			}(conn)
		default:
			// Too many in-flight connections: reject cheaply.
			_ = conn.Close()
		}
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return
	}
	// Authenticate before reading any request bytes. On failure just close:
	// do not reveal whether the UID was unknown or the list unreadable.
	uid, err := s.peerUID(uc)
	if err != nil || !s.auth.Allow(uid) {
		return
	}

	_ = uc.SetReadDeadline(time.Now().Add(requestReadTimeout))
	body, err := ReadFrame(uc)
	if err != nil {
		var fe *FrameError
		if errors.As(err, &fe) {
			// Immediate protocol error. Use a short write deadline so a peer
			// that never reads cannot pin the handler.
			_ = uc.SetWriteDeadline(time.Now().Add(errorWriteTimeout))
			_ = writeResponse(uc, newErrorResponse("", fe.Code, fe.Message))
		}
		return
	}
	var req Request
	if err := json.Unmarshal(body, &req); err != nil {
		s.replyError(uc, "", "bad_json", "request body is not valid JSON", errorWriteTimeout)
		return
	}
	if len(req.ID) > MaxIDLen {
		s.replyError(uc, "", "bad_params", "request id is too long", errorWriteTimeout)
		return
	}
	if req.V != ProtocolVersion {
		s.replyError(uc, req.ID, "unsupported_version", fmt.Sprintf("unsupported protocol version %d (want %d)", req.V, ProtocolVersion), responseWriteTimeout)
		return
	}
	resp := s.handleRequest(&req)
	_ = uc.SetWriteDeadline(time.Now().Add(responseWriteTimeout))
	_ = writeResponse(uc, resp)
}

func (s *Server) replyError(uc *net.UnixConn, id, code, message string, timeout time.Duration) {
	_ = uc.SetWriteDeadline(time.Now().Add(timeout))
	_ = writeResponse(uc, newErrorResponse(id, code, message))
}

func (s *Server) handleRequest(req *Request) *Response {
	switch req.Method {
	case "meta.version":
		return &Response{
			V:  ProtocolVersion,
			ID: req.ID,
			OK: true,
			Result: map[string]any{
				"protocol": ProtocolVersion,
				"version":  cmd.Version,
				"pid":      os.Getpid(),
			},
		}
	case "exec":
		return handleExec(req)
	case "api.request":
		return handleAPIRequest(req)
	case "logs.tail":
		return handleLogsTail(req)
	case "file.read":
		return handleFileRead(req)
	case "metrics.proc":
		return handleMetricsProc(req)
	default:
		return newErrorResponse(req.ID, "unsupported_method", fmt.Sprintf("unsupported method %q", req.Method))
	}
}

type execParams struct {
	Argv  []string `json:"argv"`
	Stdin *string  `json:"stdin,omitempty"`
}

func handleExec(req *Request) *Response {
	var p execParams
	if len(req.Params) == 0 || json.Unmarshal(req.Params, &p) != nil {
		return newErrorResponse(req.ID, "bad_params", "exec requires params.argv")
	}
	if len(p.Argv) == 0 {
		return newErrorResponse(req.ID, "bad_params", "exec requires a non-empty params.argv")
	}
	if !execAllowed(p.Argv) {
		return newErrorResponse(req.ID, "not_allowed", "command is not in the exec allowlist")
	}
	if usesHeadersStdin(p.Argv) && p.Stdin == nil {
		return newErrorResponse(req.ID, "bad_params", "--headers-stdin requires params.stdin")
	}
	if usesAppsApplyStdin(p.Argv) && p.Stdin == nil {
		return newErrorResponse(req.ID, "bad_params", "apps apply requires params.stdin")
	}
	if usesCustomRulesStdin(p.Argv) && p.Stdin == nil {
		return newErrorResponse(req.ID, "bad_params", "rules custom apply --stdin requires params.stdin")
	}
	var stdin io.Reader
	if p.Stdin != nil {
		stdin = strings.NewReader(*p.Stdin)
	}
	val, err := cmd.Dispatch(p.Argv, stdin)
	if err != nil {
		if payload, ok := cmd.PartialValue(err); ok {
			resp := newErrorResponse(req.ID, "partial_failure", "one or more items failed")
			resp.Result = payload
			return resp
		}
		code, msg, _ := cmd.ErrorInfo(err)
		return newErrorResponse(req.ID, code, msg)
	}
	return &Response{V: ProtocolVersion, ID: req.ID, OK: true, Result: val}
}

func usesHeadersStdin(argv []string) bool {
	for _, a := range argv {
		if a == "--headers-stdin" {
			return true
		}
	}
	return false
}

func usesAppsApplyStdin(argv []string) bool {
	return len(argv) >= 2 && argv[0] == "apps" && argv[1] == "apply"
}

func usesCustomRulesStdin(argv []string) bool {
	return (len(argv) == 4 && argv[0] == "rules" && argv[1] == "custom" && argv[2] == "apply" && argv[3] == "--stdin") ||
		(len(argv) == 3 && argv[0] == "groups" && argv[1] == "apply" && argv[2] == "--stdin")
}

func hasHeadersFileArg(argv []string) bool {
	for _, a := range argv {
		if a == "--headers-file" || strings.HasPrefix(a, "--headers-file=") {
			return true
		}
	}
	return false
}

func validModeArg(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "rule", "global", "direct":
		return true
	}
	return false
}

func validTimeoutArgs(argv []string) bool {
	if len(argv) == 1 {
		return true
	}
	if len(argv) != 3 || argv[1] != "--timeout" {
		return false
	}
	n := 0
	for _, c := range argv[2] {
		if c < '0' || c > '9' {
			return false
		}
		n = n*10 + int(c-'0')
		if n > 120 {
			return false
		}
	}
	return n >= 1
}

// execAllowed is the explicit argv allowlist. It accepts only the
// exact read-only and write command shapes the controller uses: read forms can
// run anytime, write forms rely on the existing per-command file locks and the
// daemon adds no outer global lock. Unknown argv shapes are denied by default.
func execAllowed(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	switch argv[0] {
	case "status", "probe", "version":
		return len(argv) == 1
	case "start", "restart":
		return validTimeoutArgs(argv)
	case "stop", "reload":
		return len(argv) == 1
	case "diagnose":
		return len(argv) == 1
	case "mode":
		return len(argv) == 1 || (len(argv) == 2 && validModeArg(argv[1]))
	case "autostart":
		return len(argv) == 1 || (len(argv) == 2 && (argv[1] == "on" || argv[1] == "off"))
	case "dns":
		if len(argv) == 2 && argv[1] == "ipv6" {
			return true
		}
		return len(argv) == 3 && argv[1] == "ipv6" &&
			(argv[2] == "on" || argv[2] == "off")
	case "nodes":
		if len(argv) == 2 && argv[1] == "list" {
			return true
		}
		return len(argv) == 4 && argv[1] == "preselect"
	case "sub":
		if len(argv) < 2 {
			return false
		}
		switch argv[1] {
		case "list", "get", "current":
			return true
		case "add", "edit", "update", "remove":
			// Header values must come from params.stdin, never from a file path
			// chosen by the RPC caller.
			return !hasHeadersFileArg(argv)
		}
		return false
	case "rules":
		switch {
		case len(argv) == 2 && argv[1] == "list":
			return true
		case len(argv) == 2 && argv[1] == "auto-update":
			return true
		case len(argv) == 3 && argv[1] == "auto-update" && (argv[2] == "on" || argv[2] == "off"):
			return true
		case len(argv) == 3 && argv[1] == "custom" && argv[2] == "list":
			return true
		case len(argv) == 4 && argv[1] == "custom" && argv[2] == "apply" && argv[3] == "--stdin":
			return true
		case len(argv) >= 3 && argv[1] == "update":
			return true
		}
		return false
	case "groups":
		return (len(argv) == 2 && argv[1] == "list") ||
			(len(argv) == 3 && argv[1] == "apply" && argv[2] == "--stdin")
	case "core":
		return len(argv) == 2 && argv[1] == "status"
	case "apps":
		if len(argv) == 2 && argv[1] == "list" {
			return true
		}
		if len(argv) >= 2 && argv[1] == "apply" {
			return true
		}
		return len(argv) >= 3 && (argv[1] == "set" || argv[1] == "remove")
	case "shared":
		if len(argv) == 2 && argv[1] == "status" {
			return true
		}
		if len(argv) == 2 && argv[1] == "mode" {
			return true
		}
		if len(argv) == 3 && argv[1] == "mode" {
			switch argv[2] {
			case "local", "shared", "both":
				return true
			}
		}
		return false
	case "delay":
		// ModuleRepository's node latency calls: delay group|proxy <name>
		// [--timeout <ms>]. No other delay flags are exposed.
		if len(argv) != 3 && len(argv) != 5 {
			return false
		}
		if argv[1] != "group" && argv[1] != "proxy" {
			return false
		}
		if len(argv) == 5 {
			if argv[3] != "--timeout" || !positiveDecimal(argv[4]) {
				return false
			}
		}
		return true
	}
	return false
}

func positiveDecimal(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != "" && strings.TrimLeft(s, "0") != ""
}
