package subx

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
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

func TestLookupWithSystemDNSServersTriesNextAndDedupes(t *testing.T) {
	first := netip.MustParseAddr("192.0.2.53")
	second := netip.MustParseAddr("2001:db8::53")
	third := netip.MustParseAddr("192.0.2.54")
	var calls []netip.Addr
	lookup := func(_ context.Context, host string, server netip.Addr) ([]netip.Addr, error) {
		if host != "sub.invalid" {
			t.Fatalf("host = %q", host)
		}
		calls = append(calls, server)
		switch server {
		case first:
			return nil, errors.New("unreachable")
		case second:
			return nil, nil // no address, but no error: keep going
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
	if fmt.Sprint(calls) != fmt.Sprint([]netip.Addr{first, second, third}) {
		t.Fatalf("calls = %v", calls)
	}
	if fmt.Sprint(ips) != fmt.Sprint([]netip.Addr{netip.MustParseAddr("203.0.113.9")}) {
		t.Fatalf("ips = %v", ips)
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
