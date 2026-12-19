// Package daemon implements the privileged MioBPF control socket.
package daemon

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

const (
	// ProtocolVersion is the frame protocol version implemented by this binary.
	ProtocolVersion = 1
	// MaxFrame bounds both request and response JSON bodies. ReadFrame checks
	// this before allocating the body buffer.
	MaxFrame = 8 << 20
	// MaxIDLen bounds the opaque request id echoed back in responses.
	MaxIDLen = 64
	// MaxConns bounds in-flight connections (including slow/idle readers).
	MaxConns = 32

	requestReadTimeout   = 5 * time.Second
	responseWriteTimeout = 15 * time.Second
	// errorWriteTimeout is used for immediate protocol-level error replies
	// (bad_frame/frame_too_large/...). A peer that never reads must not be able
	// to block the handler, so these replies get a short write deadline.
	errorWriteTimeout = time.Second
)

// Request is the JSON body of one daemon frame.
type Request struct {
	V      int             `json:"v"`
	ID     string          `json:"id,omitempty"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// ErrorBody is the machine-readable error object shared with the CLI envelope.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Response is the JSON body of one daemon reply.
type Response struct {
	V      int        `json:"v"`
	ID     string     `json:"id,omitempty"`
	OK     bool       `json:"ok"`
	Result any        `json:"result,omitempty"`
	Error  *ErrorBody `json:"error,omitempty"`
}

// FrameError is a protocol-level framing/validation failure.
type FrameError struct {
	Code    string
	Message string
}

func (e *FrameError) Error() string { return e.Message }

func newErrorResponse(id, code, message string) *Response {
	return &Response{
		V:  ProtocolVersion,
		ID: id,
		OK: false,
		Error: &ErrorBody{
			Code:    code,
			Message: message,
		},
	}
}

// ReadFrame reads one 4-byte big-endian length-prefixed JSON body. The length
// is validated against MaxFrame BEFORE any body buffer is allocated.
func ReadFrame(r io.Reader) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(header[:])
	if n == 0 {
		return nil, &FrameError{Code: "bad_frame", Message: "empty frame"}
	}
	if n > MaxFrame {
		return nil, &FrameError{
			Code:    "frame_too_large",
			Message: fmt.Sprintf("frame length %d exceeds %d bytes", n, MaxFrame),
		}
	}
	body := make([]byte, int(n))
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return body, nil
}

func writeRawFrame(w io.Writer, body []byte) error {
	if len(body) == 0 {
		return &FrameError{Code: "bad_frame", Message: "empty frame"}
	}
	if len(body) > MaxFrame {
		return &FrameError{Code: "response_too_large", Message: fmt.Sprintf("frame length %d exceeds %d bytes", len(body), MaxFrame)}
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(body)))
	if _, err := w.Write(header[:]); err != nil {
		return err
	}
	_, err := w.Write(body)
	return err
}

// WriteFrame encodes v as a JSON frame. It refuses responses larger than MaxFrame.
func WriteFrame(w io.Writer, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeRawFrame(w, body)
}

// writeResponse marshals and writes resp. If the encoded response exceeds
// MaxFrame it is replaced by a small response_too_large error frame.
func writeResponse(w io.Writer, resp *Response) error {
	if resp.V == 0 {
		resp.V = ProtocolVersion
	}
	body, err := json.Marshal(resp)
	if err != nil {
		fallback, _ := json.Marshal(newErrorResponse(resp.ID, "internal", "failed to encode response"))
		return writeRawFrame(w, fallback)
	}
	if len(body) > MaxFrame {
		fallback, _ := json.Marshal(newErrorResponse(resp.ID, "response_too_large", fmt.Sprintf("response length %d exceeds %d bytes", len(body), MaxFrame)))
		return writeRawFrame(w, fallback)
	}
	return writeRawFrame(w, body)
}
