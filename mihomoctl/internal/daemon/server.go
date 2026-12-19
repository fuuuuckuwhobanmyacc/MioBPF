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

// Server is the privileged UDS endpoint. In step 2a it only answers
// meta.version and read-only exec commands; no write RPC is exposed yet.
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
	if !readOnlyExecAllowed(p.Argv) {
		return newErrorResponse(req.ID, "not_allowed", "command is not in the read-only exec allowlist")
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

// readOnlyExecAllowed is the explicit step 2a argv allowlist. Only read-only
// command forms are accepted; every write form (and every write command) is
// rejected. It intentionally allows only the exact shapes the controller uses
// for read-only queries.
func readOnlyExecAllowed(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	switch argv[0] {
	case "status", "probe", "version", "mode", "autostart":
		return len(argv) == 1
	case "nodes":
		return len(argv) == 2 && argv[1] == "list"
	case "sub":
		if len(argv) < 2 {
			return false
		}
		switch argv[1] {
		case "list", "get", "current":
			return true
		}
		return false
	case "rules":
		return len(argv) == 2 && (argv[1] == "list" || argv[1] == "auto-update")
	case "core":
		return len(argv) == 2 && argv[1] == "status"
	case "apps":
		return len(argv) == 2 && argv[1] == "list"
	case "shared":
		return len(argv) == 2 && (argv[1] == "status" || argv[1] == "mode")
	}
	return false
}
