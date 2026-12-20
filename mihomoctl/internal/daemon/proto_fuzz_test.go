package daemon

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"testing"
)

func frameForFuzz(body []byte) []byte {
	out := make([]byte, 4, 4+len(body))
	binary.BigEndian.PutUint32(out, uint32(len(body)))
	return append(out, body...)
}

func FuzzReadFrame(f *testing.F) {
	validBody, _ := json.Marshal(map[string]any{"id": float64(1), "method": "status"})
	f.Add(frameForFuzz(validBody))
	f.Add([]byte{0xFF, 0xFF, 0xFF, 0xFF})       // length > MaxFrame
	f.Add([]byte{0x00, 0x00, 0x00, 0x0A, 0x7B}) // declared 10, only 1 body byte
	f.Add(frameForFuzz([]byte("{not json")))    // malformed JSON frame
	f.Add([]byte{})                             // empty
	f.Fuzz(func(t *testing.T, data []byte) {
		// ReadFrame must never panic on any byte sequence, must reject frames
		// whose declared length exceeds MaxFrame, and must not accept a
		// truncated body as a complete frame.
		body, err := ReadFrame(bytes.NewReader(data))
		if err == nil {
			if len(body) > MaxFrame {
				t.Fatalf("accepted body of %d bytes (> MaxFrame)", len(body))
			}
			if len(data) < 4 {
				t.Fatalf("accepted frame from %d bytes without a length header", len(data))
			}
			declared := int(binary.BigEndian.Uint32(data[:4]))
			if declared != len(body) {
				t.Fatalf("body length %d != declared %d", len(body), declared)
			}
		}
	})
}
