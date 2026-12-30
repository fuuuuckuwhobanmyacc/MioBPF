package subx

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"mihomoctl/internal/paths"
	"mihomoctl/internal/regionx"
)

func TestParseAndroidDNSServers(t *testing.T) {
	output := `  NetworkAgentInfo{network{100} ni{WIFI CONNECTED}
    lp{{InterfaceName: wlan0 LinkAddresses: [ 192.168.1.5/24 ]
    DnsAddresses: [ /192.168.1.1,/114.114.114.114 ] Domains: null MTU: 0 Servers: [ /10.0.0.1 ]}}
  NetworkAgentInfo{network{101} ni{CELLULAR CONNECTED}
    lp{{InterfaceName: rmnet_data1 LinkAddresses: [ 2408:8663:66a0:48d4::5/64 ]
    DnsAddresses: [ /2408:8663::1,/2408:8662::1 ] Domains: null MTU: 1400}}
  NetworkAgentInfo{network{102}
    DnsAddresses: [ /192.168.1.1,/bad,/0.0.0.0,/ff02::1 ] Domains: null}
  NetworkAgentInfo{network{103}
    DnsAddresses: null Domains: null}
`
	got := parseAndroidDNSServers([]byte(output))
	want := []netip.Addr{
		netip.MustParseAddr("192.168.1.1"),
		netip.MustParseAddr("114.114.114.114"),
		netip.MustParseAddr("2408:8663::1"),
		netip.MustParseAddr("2408:8662::1"),
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("servers = %v, want %v", got, want)
	}
}

func TestLookupWithSystemDNSServersPrefersPriorityAndDedupes(t *testing.T) {
	first := netip.MustParseAddr("192.0.2.53")
	second := netip.MustParseAddr("2001:db8::53")
	third := netip.MustParseAddr("192.0.2.54")
	var mu sync.Mutex
	var calls []string
	lookup := func(_ context.Context, host string, server netip.Addr) ([]netip.Addr, error) {
		if host != "sub.invalid" {
			t.Errorf("host = %q", host)
		}
		mu.Lock()
		calls = append(calls, server.String())
		mu.Unlock()
		switch server {
		case first:
			return nil, errors.New("unreachable")
		case second:
			return nil, nil // no address, but no error
		case third:
			return []netip.Addr{netip.MustParseAddr("203.0.113.9"), netip.MustParseAddr("203.0.113.9"), {}}, nil
		default:
			return nil, errors.New("unexpected server")
		}
	}
	ips, err := lookupWithSystemDNSServers(context.Background(), "sub.invalid", []netip.Addr{first, second, third}, lookup)
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	// All servers are queried concurrently; order of calls is not significant.
	sort.Strings(calls)
	wantCalls := []string{first.String(), second.String(), third.String()}
	sort.Strings(wantCalls)
	if fmt.Sprint(calls) != fmt.Sprint(wantCalls) {
		t.Fatalf("calls = %v, want all servers queried", calls)
	}
	if fmt.Sprint(ips) != fmt.Sprint([]netip.Addr{netip.MustParseAddr("203.0.113.9")}) {
		t.Fatalf("ips = %v", ips)
	}
}

func TestLookupWithSystemDNSServersPrefersLowerPrioritySuccess(t *testing.T) {
	// Both servers succeed with different answers; the earlier (default
	// network) server must win even if the later one answers first.
	first := netip.MustParseAddr("192.0.2.53")
	second := netip.MustParseAddr("192.0.2.54")
	lookup := func(_ context.Context, _ string, server netip.Addr) ([]netip.Addr, error) {
		if server == first {
			return []netip.Addr{netip.MustParseAddr("203.0.113.1")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("203.0.113.2")}, nil
	}
	ips, err := lookupWithSystemDNSServers(context.Background(), "sub.invalid", []netip.Addr{first, second}, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(ips) != fmt.Sprint([]netip.Addr{netip.MustParseAddr("203.0.113.1")}) {
		t.Fatalf("ips = %v, want first server's answer", ips)
	}
}

// TestLookupWithSystemDNSServersCancelsSlowFallbacks verifies that once the
// default-network result wins, the remaining slow servers are cancelled
// immediately instead of being waited out to their full timeout.
func TestLookupWithSystemDNSServersCancelsSlowFallbacks(t *testing.T) {
	first := netip.MustParseAddr("192.0.2.53")
	slow := netip.MustParseAddr("192.0.2.54")
	slowCanceled := make(chan struct{}, 1)
	lookup := func(ctx context.Context, _ string, server netip.Addr) ([]netip.Addr, error) {
		if server == first {
			return []netip.Addr{netip.MustParseAddr("203.0.113.5")}, nil
		}
		<-ctx.Done()
		slowCanceled <- struct{}{}
		return nil, ctx.Err()
	}
	start := time.Now()
	ips, err := lookupWithSystemDNSServers(context.Background(), "sub.invalid", []netip.Addr{first, slow}, lookup)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(ips) != fmt.Sprint([]netip.Addr{netip.MustParseAddr("203.0.113.5")}) {
		t.Fatalf("ips = %v", ips)
	}
	if elapsed > 600*time.Millisecond {
		t.Fatalf("lookup took %v; slow fallback was not cancelled promptly", elapsed)
	}
	select {
	case <-slowCanceled:
		// slow lookup was cancelled — good
	case <-time.After(200 * time.Millisecond):
		t.Fatal("slow lookup was not cancelled")
	}
}

func TestLookupWithSystemDNSServersReportsEveryFailure(t *testing.T) {
	servers := []netip.Addr{netip.MustParseAddr("192.0.2.53"), netip.MustParseAddr("192.0.2.54")}
	lookup := func(_ context.Context, _ string, server netip.Addr) ([]netip.Addr, error) {
		return nil, errors.New("timeout " + server.String())
	}
	_, err := lookupWithSystemDNSServers(context.Background(), "sub.invalid", servers, lookup)
	if err == nil || !strings.Contains(err.Error(), "192.0.2.53") || !strings.Contains(err.Error(), "192.0.2.54") {
		t.Fatalf("error = %v, want both server failures", err)
	}
}

// TestLookupWithSystemDNSServersSlowFirstDoesNotStarve verifies the structural
// fix: a first server that hangs until its own timeout must not consume the
// parent budget and starve a later, healthy fallback.
func TestLookupWithSystemDNSServersSlowFirstDoesNotStarve(t *testing.T) {
	slow := netip.MustParseAddr("192.0.2.53")
	fast := netip.MustParseAddr("192.0.2.54")
	lookup := func(ctx context.Context, _ string, server netip.Addr) ([]netip.Addr, error) {
		if server == slow {
			<-ctx.Done() // simulate a server that never answers until timeout
			return nil, ctx.Err()
		}
		return []netip.Addr{netip.MustParseAddr("203.0.113.10")}, nil
	}
	// Parent budget 4s (same as subscriptionProbeTimeout); slow server must
	// be bounded by the per-attempt timeout, leaving the fallback usable.
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	start := time.Now()
	ips, err := lookupWithSystemDNSServers(ctx, "sub.invalid", []netip.Addr{slow, fast}, lookup)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(ips) != fmt.Sprint([]netip.Addr{netip.MustParseAddr("203.0.113.10")}) {
		t.Fatalf("ips = %v, want fast server's answer", ips)
	}
	// The result must come back well before the parent 4s deadline.
	if elapsed > 2500*time.Millisecond {
		t.Fatalf("lookup took %v; slow server starved the fallback", elapsed)
	}
}

// TestLookupAndroidSystemAddrsPublicDNSFallback covers the case where the
// network-provided DNS list is empty (e.g. dumpsys failed) and only the public
// bootstrap servers can answer.
func TestLookupAndroidSystemAddrsPublicDNSFallback(t *testing.T) {
	cnFallback := publicFallbackDNSServers(paths.Paths{DataDir: t.TempDir()})
	var queried []string
	var mu sync.Mutex
	lookup := func(_ context.Context, _ string, server netip.Addr) ([]netip.Addr, error) {
		mu.Lock()
		queried = append(queried, server.String())
		mu.Unlock()
		// Only the two public bootstrap servers answer.
		if server == cnFallback[0] {
			return []netip.Addr{netip.MustParseAddr("203.0.113.20")}, nil
		}
		return nil, errors.New("unreachable")
	}
	ips, err := lookupAndroidSystemAddrs(context.Background(), "sub.invalid", nil, cnFallback, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(ips) != fmt.Sprint([]netip.Addr{netip.MustParseAddr("203.0.113.20")}) {
		t.Fatalf("ips = %v, want public DNS fallback answer", ips)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(queried) != len(cnFallback) {
		t.Fatalf("queried = %v, want both public DNS servers", queried)
	}
}

func TestLookupAndroidSystemAddrsDedupesPublicServer(t *testing.T) {
	cnFallback := publicFallbackDNSServers(paths.Paths{DataDir: t.TempDir()})
	// If the network already advertises a public bootstrap server it must not
	// be queried twice.
	var mu sync.Mutex
	count := 0
	lookup := func(_ context.Context, _ string, server netip.Addr) ([]netip.Addr, error) {
		mu.Lock()
		count++
		mu.Unlock()
		return []netip.Addr{netip.MustParseAddr("203.0.113.30")}, nil
	}
	servers := []netip.Addr{cnFallback[0], netip.MustParseAddr("192.0.2.53")}
	ips, err := lookupAndroidSystemAddrs(context.Background(), "sub.invalid", servers, cnFallback, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if len(ips) != 1 {
		t.Fatalf("ips = %v", ips)
	}
	mu.Lock()
	defer mu.Unlock()
	want := len(servers) + len(cnFallback) - 1 // one duplicate
	if count != want {
		t.Fatalf("queried %d servers, want %d (deduped)", count, want)
	}
}

func TestPublicFallbackDNSServersFollowsRegion(t *testing.T) {
	p := paths.Paths{DataDir: t.TempDir()}
	if got := fmt.Sprint(publicFallbackDNSServers(p)); got != "[223.5.5.5 119.29.29.29]" {
		t.Fatalf("no region fallback = %s, want cn defaults", got)
	}
	if err := regionx.SaveRegion(p, "ru"); err != nil {
		t.Fatalf("SaveRegion: %v", err)
	}
	if got := fmt.Sprint(publicFallbackDNSServers(p)); got != "[1.1.1.1 8.8.8.8]" {
		t.Fatalf("ru fallback = %s, want overseas bootstrap", got)
	}
}
