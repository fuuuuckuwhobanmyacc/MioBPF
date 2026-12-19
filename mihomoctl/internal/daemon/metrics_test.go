package daemon

import "testing"

func TestParseProcStatTicksHandlesCommWithSpacesAndParens(t *testing.T) {
	// fields after the last ')': state, ppid, ... utime is index 11, stime 12.
	stat := "123 (mihomo (smart) worker) S 1 2 3 4 5 6 7 8 9 10 11 12 13 14\n"
	got, ok := parseProcStatTicks(stat)
	if !ok || got != 23 {
		t.Fatalf("parseProcStatTicks = (%d,%v), want (23,true)", got, ok)
	}
	if _, ok := parseProcStatTicks("123 (no-state)\n"); ok {
		t.Fatal("short stat accepted")
	}
	if _, ok := parseProcStatTicks("123 (bad) S 1 2 3 4 5 6 7 8 9 10 x 12"); ok {
		t.Fatal("non-numeric utime accepted")
	}
	if _, ok := parseProcStatTicks("no closing paren"); ok {
		t.Fatal("stat without comm accepted")
	}
}

func TestParseVmRSSAndMemTotal(t *testing.T) {
	status := "Name:\tmihomo\nVmPeak:\t 200000 kB\nVmRSS:\t  12345 kB\nThreads:\t3\n"
	if got := parseVmRSSKB(status); got != 12345 {
		t.Fatalf("parseVmRSSKB = %d, want 12345", got)
	}
	if got := parseVmRSSKB("Name:\tx\n"); got != 0 {
		t.Fatalf("missing VmRSS = %d, want 0", got)
	}
	meminfo := "MemTotal:       11234567 kB\nMemFree:          123 kB\n"
	if got := parseMemTotalKB(meminfo); got != 11234567 {
		t.Fatalf("parseMemTotalKB = %d, want 11234567", got)
	}
	if got := parseMemTotalKB("MemFree: 1 kB\n"); got != 0 {
		t.Fatalf("missing MemTotal = %d, want 0", got)
	}
}

func TestHandleMetricsProcRejectsBadPid(t *testing.T) {
	s := NewServer(ServerOptions{})
	resp := s.handleRequest(&Request{V: ProtocolVersion, ID: "m", Method: "metrics.proc", Params: []byte(`{}`)})
	if resp.OK || resp.Error == nil || resp.Error.Code != "bad_params" {
		t.Fatalf("missing pid response = %#v, want bad_params", resp)
	}
	resp = s.handleRequest(&Request{V: ProtocolVersion, ID: "m", Method: "metrics.proc", Params: []byte(`{"pid":-1}`)})
	if resp.OK || resp.Error == nil || resp.Error.Code != "bad_params" {
		t.Fatalf("negative pid response = %#v, want bad_params", resp)
	}
}
