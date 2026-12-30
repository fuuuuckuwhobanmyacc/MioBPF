package daemon

import (
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// startTestServer starts a Server on a filesystem Unix socket (works on Linux
// and Windows) and injects peerUID so host tests can choose the peer identity.
func startTestServer(t *testing.T, uid uint32) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	sock := filepath.Join(dir, "d.sock")
	missingList := filepath.Join(dir, "packages.list")
	s := NewServer(ServerOptions{Socket: sock, PackagesList: missingList})
	s.peerUID = func(*net.UnixConn) (uint32, error) { return uid, nil }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Serve returned %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Errorf("Serve did not stop")
		}
	})

	deadline := time.Now().Add(3 * time.Second)
	for {
		conn, err := net.DialTimeout("unix", sock, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return s, sock
		}
		if time.Now().After(deadline) {
			t.Fatalf("server socket did not become ready: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestServerMetaVersionAndReadOnlyExec(t *testing.T) {
	_, sock := startTestServer(t, 0)

	resp, err := callDaemon(sock, &Request{V: ProtocolVersion, ID: "m1", Method: "meta.version"}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.ID != "m1" || resp.Error != nil {
		t.Fatalf("meta.version response = %#v", resp)
	}
	result, _ := resp.Result.(map[string]any)
	if result["protocol"] != float64(ProtocolVersion) || result["version"] == "" {
		t.Fatalf("meta.version result = %#v", resp.Result)
	}

	params, _ := json.Marshal(execParams{Argv: []string{"version"}})
	resp, err = callDaemon(sock, &Request{V: ProtocolVersion, ID: "e1", Method: "exec", Params: params}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !resp.OK {
		t.Fatalf("exec version failed: %#v", resp)
	}
	em, _ := resp.Result.(map[string]any)
	if em["name"] != "mihomoctl" {
		t.Fatalf("exec version result = %#v", resp.Result)
	}

	// A command outside the allowlist must be rejected before Dispatch runs.
	params, _ = json.Marshal(execParams{Argv: []string{"daemon", "run"}})
	resp, err = callDaemon(sock, &Request{V: ProtocolVersion, ID: "e2", Method: "exec", Params: params}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if resp.OK || resp.Error == nil || resp.Error.Code != "not_allowed" {
		t.Fatalf("exec daemon run response = %#v", resp)
	}
}

func TestServerRejectsUnknownPeerUID(t *testing.T) {
	_, sock := startTestServer(t, 2000)
	_, err := callDaemon(sock, &Request{V: ProtocolVersion, ID: "x", Method: "meta.version"}, 2*time.Second)
	if err == nil {
		t.Fatal("unknown peer UID got a response; want connection closed")
	}
}

func TestServerOversizedLengthGetsShortErrorReply(t *testing.T) {
	_, sock := startTestServer(t, 0)
	conn, err := net.DialTimeout("unix", sock, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write(frameHeader(MaxFrame + 1)); err != nil {
		t.Fatal(err)
	}
	body, err := ReadFrame(conn)
	if err != nil {
		t.Fatalf("no frame_too_large reply: %v", err)
	}
	var resp Response
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.OK || resp.Error == nil || resp.Error.Code != "frame_too_large" {
		t.Fatalf("reply = %#v, want frame_too_large", resp)
	}
}

func TestServerCapsInFlightConnections(t *testing.T) {
	s, sock := startTestServer(t, 0)
	// The readiness probe from startTestServer may still be releasing its slot.
	waitFor(t, 30*time.Second, func() bool { return len(s.sem) == 0 }, "readiness probe slot was not released")
	conns := make([]net.Conn, 0, MaxConns)
	defer func() {
		for _, c := range conns {
			_ = c.Close()
		}
	}()
	for i := 0; i < MaxConns; i++ {
		c, err := net.DialTimeout("unix", sock, time.Second)
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
		conns = append(conns, c)
	}
	// Generous budget: on starved CI runners the accept loop may take
	// seconds to drain the backlog; the assertion is eventual fill.
	waitFor(t, 30*time.Second, func() bool { return len(s.sem) == MaxConns }, "in-flight connection slots did not fill")

	extra, err := net.DialTimeout("unix", sock, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer extra.Close()
	_ = extra.SetReadDeadline(time.Now().Add(30 * time.Second))
	buf := make([]byte, 1)
	if _, err := extra.Read(buf); err == nil {
		t.Fatal("connection above MaxConns was accepted instead of closed")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("extra connection was kept open (no close/timeout)")
	}

	for _, c := range conns {
		_ = c.Close()
	}
	conns = nil
	waitFor(t, 30*time.Second, func() bool { return len(s.sem) == 0 }, "slots were not released after EOF")
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool, message string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(message)
}

func TestServerMalformedRequestGetsProtocolErrors(t *testing.T) {
	_, sock := startTestServer(t, 0)

	// Unsupported protocol version.
	body, _ := json.Marshal(&Request{V: 99, ID: "v", Method: "meta.version"})
	if resp := rawCall(t, sock, body); resp.Error == nil || resp.Error.Code != "unsupported_version" {
		t.Fatalf("unsupported version response = %#v", resp)
	}
	// Non-JSON body.
	if resp := rawCall(t, sock, []byte("not-json")); resp.Error == nil || resp.Error.Code != "bad_json" {
		t.Fatalf("bad JSON response = %#v", resp)
	}
	// An exec method with a missing/empty argv is a bad-params error, not a panic.
	if resp := rawCall(t, sock, []byte(`{"v":1,"id":"b","method":"exec","params":{}}`)); resp.Error == nil || resp.Error.Code != "bad_params" {
		t.Fatalf("bad params response = %#v", resp)
	}
}

func rawCall(t *testing.T, sock string, body []byte) Response {
	t.Helper()
	conn, err := net.DialTimeout("unix", sock, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if err := writeRawFrame(conn, body); err != nil {
		t.Fatal(err)
	}
	reply, err := ReadFrame(conn)
	if err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(reply, &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestSocketPathOverrideIsJustAString(t *testing.T) {
	// Guard against accidentally treating an @abstract name as filesystem path.
	if !strings.HasPrefix(DefaultSocketAddress, "@") {
		t.Fatalf("DefaultSocketAddress = %q, want @miobpf_ctl", DefaultSocketAddress)
	}
}
