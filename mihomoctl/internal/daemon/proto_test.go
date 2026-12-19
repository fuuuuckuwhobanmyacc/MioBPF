package daemon

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

func frameHeader(n uint32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], n)
	return b[:]
}

func TestReadFrameRejectsBadLengthsBeforeReadingBody(t *testing.T) {
	for _, tc := range []struct {
		name string
		n    uint32
		code string
	}{
		{"zero", 0, "bad_frame"},
		{"over max", MaxFrame + 1, "frame_too_large"},
		{"uint32 max", ^uint32(0), "frame_too_large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Only the 4-byte header is supplied. A rejected length must fail
			// immediately without waiting for (or allocating) the body.
			body, err := ReadFrame(bytes.NewReader(frameHeader(tc.n)))
			if body != nil {
				t.Fatalf("body = %d bytes, want nil", len(body))
			}
			var fe *FrameError
			if !errors.As(err, &fe) || fe.Code != tc.code {
				t.Fatalf("err = %#v, want FrameError %q", err, tc.code)
			}
		})
	}
}

func TestReadFrameTruncatedBodyIsNotAccepted(t *testing.T) {
	buf := append(frameHeader(10), []byte(`{"v":1}`)...)
	if _, err := ReadFrame(bytes.NewReader(buf)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v, want io.ErrUnexpectedEOF", err)
	}
}

func TestFrameRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	req := &Request{V: 1, ID: "abc", Method: "exec", Params: json.RawMessage(`{"argv":["status"]}`)}
	if err := WriteFrame(&buf, req); err != nil {
		t.Fatal(err)
	}
	raw, err := ReadFrame(&buf)
	if err != nil {
		t.Fatal(err)
	}
	var got Request
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.V != 1 || got.ID != "abc" || got.Method != "exec" || string(got.Params) != `{"argv":["status"]}` {
		t.Fatalf("round trip = %#v", got)
	}
}

func TestWriteFrameRefusesOversizedBody(t *testing.T) {
	err := WriteFrame(io.Discard, strings.Repeat("x", MaxFrame+10))
	var fe *FrameError
	if !errors.As(err, &fe) || fe.Code != "response_too_large" {
		t.Fatalf("err = %v, want FrameError response_too_large", err)
	}
}

func TestWriteResponseFallsBackToSmallErrorFrame(t *testing.T) {
	var buf bytes.Buffer
	resp := &Response{V: ProtocolVersion, ID: "big", OK: true, Result: strings.Repeat("x", MaxFrame+10)}
	if err := writeResponse(&buf, resp); err != nil {
		t.Fatal(err)
	}
	if buf.Len() > MaxFrame+4 {
		t.Fatalf("fallback frame still too large: %d", buf.Len())
	}
	body, err := ReadFrame(&buf)
	if err != nil {
		t.Fatal(err)
	}
	var got Response
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got.OK || got.Error == nil || got.Error.Code != "response_too_large" || got.ID != "big" {
		t.Fatalf("fallback response = %#v", got)
	}
}
