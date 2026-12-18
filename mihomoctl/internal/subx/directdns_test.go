package subx

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"mihomoctl/internal/apix"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
)

type coreDNSAnswer struct {
	Status int              `json:"Status"`
	Answer []apix.DNSRecord `json:"Answer"`
}

func setRunningCoreWithController(t *testing.T, p paths.Paths, srv *httptest.Server, secret string) {
	t.Helper()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf("external-controller: %s\nsecret: %s\nmixed-port: 7890\n", u.Host, secret)
	if err := os.WriteFile(p.RuntimeConfig(), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := proc.WritePID(p, os.Getpid()); err != nil {
		t.Fatal(err)
	}
}

func TestDirectDNSUsesSystemResolverWhenCoreStopped(t *testing.T) {
	p := testPaths(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, err := newDirectHostResolver(p)(ctx, "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if len(ips) == 0 {
		t.Fatal("system lookup returned no addresses")
	}
	for _, ip := range ips {
		if !ip.IsLoopback() {
			t.Fatalf("localhost resolved to non-loopback %s", ip)
		}
	}
}

func TestDirectDNSUsesCoreAPIAndReturnsRealAddresses(t *testing.T) {
	p := testPaths(t)
	const secret = "test-secret"
	var mu sync.Mutex
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/dns/query" || r.Method != http.MethodGet {
			t.Errorf("unexpected API request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+secret {
			t.Errorf("Authorization = %q", got)
		}
		name, qtype := r.URL.Query().Get("name"), r.URL.Query().Get("type")
		mu.Lock()
		calls = append(calls, name+" "+qtype)
		mu.Unlock()
		if name != "sub.invalid" {
			t.Errorf("query name = %q", name)
		}
		w.Header().Set("Content-Type", "application/json")
		var out coreDNSAnswer
		out.Status = 0
		switch qtype {
		case "A":
			out.Answer = []apix.DNSRecord{
				{Name: "sub.invalid.", Type: 5, TTL: 60, Data: "edge.invalid."},
				{Name: "edge.invalid.", Type: 1, TTL: 30, Data: "203.0.113.10"},
				{Name: "edge.invalid.", Type: 1, TTL: 30, Data: "203.0.113.11"},
			}
		case "AAAA":
			out.Answer = []apix.DNSRecord{
				{Name: "sub.invalid.", Type: 5, TTL: 60, Data: "edge.invalid."},
				{Name: "edge.invalid.", Type: 28, TTL: 30, Data: "2001:db8::10"},
			}
		default:
			t.Errorf("query type = %q", qtype)
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	setRunningCoreWithController(t, p, srv, secret)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, err := newDirectHostResolver(p)(ctx, "sub.invalid")
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Addr{
		netip.MustParseAddr("203.0.113.10"),
		netip.MustParseAddr("203.0.113.11"),
		netip.MustParseAddr("2001:db8::10"),
	}
	if fmt.Sprint(ips) != fmt.Sprint(want) {
		t.Fatalf("addresses = %v, want %v", ips, want)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 2 {
		t.Fatalf("API calls = %v, want one A and one AAAA", calls)
	}
}

func TestCoreDNSFollowsCNAMEWithHopLimit(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, qtype := r.URL.Query().Get("name"), r.URL.Query().Get("type")
		mu.Lock()
		seen = append(seen, name+" "+qtype)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		out := coreDNSAnswer{}
		switch name {
		case "alias.invalid":
			out.Answer = []apix.DNSRecord{{Type: 5, Data: "edge.invalid."}}
		case "edge.invalid":
			if qtype == "A" {
				out.Answer = []apix.DNSRecord{{Type: 1, Data: "203.0.113.20"}}
			} else {
				out.Answer = []apix.DNSRecord{{Type: 28, Data: "2001:db8::20"}}
			}
		default:
			t.Errorf("unexpected name %q", name)
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	client := apix.New(srv.URL, "")
	ips, err := lookupCoreDNSFamily(context.Background(), client, "alias.invalid", "A", dnsTypeA)
	if err != nil {
		t.Fatal(err)
	}
	if len(ips) != 1 || ips[0] != netip.MustParseAddr("203.0.113.20") {
		t.Fatalf("addresses = %v", ips)
	}
	mu.Lock()
	got := append([]string(nil), seen...)
	mu.Unlock()
	if fmt.Sprint(got) != fmt.Sprint([]string{"alias.invalid A", "edge.invalid A"}) {
		t.Fatalf("followed queries = %v", got)
	}
	if _, err := lookupCoreDNSFamily(context.Background(), client, "alias.invalid", "AAAA", dnsTypeAAAA); err != nil {
		t.Fatalf("AAAA CNAME chain: %v", err)
	}

	loop := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		target := "b.invalid."
		if r.URL.Query().Get("name") == "b.invalid" {
			target = "a.invalid."
		}
		_ = json.NewEncoder(w).Encode(coreDNSAnswer{Answer: []apix.DNSRecord{{Type: 5, Data: target}}})
	}))
	defer loop.Close()
	_, err = lookupCoreDNSFamily(context.Background(), apix.New(loop.URL, ""), "a.invalid", "A", dnsTypeA)
	if err == nil || !strings.Contains(err.Error(), "CNAME loop") {
		t.Fatalf("CNAME loop error = %v", err)
	}
}

func TestCoreDNSFailureDoesNotSilentlyUseSystemDNS(t *testing.T) {
	p := testPaths(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Status":2}`))
	}))
	defer srv.Close()
	setRunningCoreWithController(t, p, srv, "")

	// localhost would succeed through the system resolver. A live core whose
	// resolver returned SERVFAIL must surface the error instead of falling
	// back and possibly receiving FakeIP.
	_, err := newDirectHostResolver(p)(context.Background(), "localhost")
	if err == nil || !strings.Contains(err.Error(), "DNS status 2") {
		t.Fatalf("error = %v, want surfaced DNS status 2", err)
	}
}

func TestCoreDNSFailureAfterStopFallsBackToSystem(t *testing.T) {
	p := testPaths(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = os.Remove(p.PidFile())
		http.Error(w, "core stopping", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	setRunningCoreWithController(t, p, srv, "")

	ips, err := newDirectHostResolver(p)(context.Background(), "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if len(ips) == 0 {
		t.Fatal("system fallback returned no addresses")
	}
	for _, ip := range ips {
		if !ip.IsLoopback() {
			t.Fatalf("system fallback returned %s", ip)
		}
	}
}
