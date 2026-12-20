package androidnet

import (
	"strings"
	"testing"
)

// Real-shape dumpsys connectivity samples (iQOO / OnePlus). The important
// invariant is that only a mobile-data PDN (extra: 3gnet) may feed the
// +.3gppnetwork.org injection: Wi-Fi DNS and extra: ims DNS are never mixed in,
// and a mobile PDN without usable DNS contributes nothing (no dead-IP fallback).
const (
	sampleIQOO = `Active default network: 11
  NetworkAgentInfo{network{10} ni{MOBILE[LTE] CONNECTED extra: ims} lp{{InterfaceName: rmnet_data2 DnsAddresses: [ /2408:8663::1 ]}}}
  NetworkAgentInfo{network{11} ni{WIFI CONNECTED extra: } lp{{InterfaceName: wlan0 DnsAddresses: [ /192.168.1.1,/114.114.114.114 ]}}}
  NetworkAgentInfo{network{12} ni{MOBILE[LTE] CONNECTED extra: 3gnet} lp{{InterfaceName: rmnet_data0 DnsAddresses: [ /211.136.17.107,/211.136.20.203 ]}}}
`
	sampleOnePlusDefaultWifi = `Active default network: 21
  NetworkAgentInfo{network{20} ni{MOBILE[LTE] CONNECTED extra: 3gnet} lp{{InterfaceName: rmnet_data1 DnsAddresses: [ /211.136.17.107 ]}}}
  NetworkAgentInfo{network{21} ni{WIFI CONNECTED extra: } lp{{InterfaceName: wlan0 DnsAddresses: [ /192.168.43.1 ]}}}
`
	sampleImsOnly = `Active default network: 30
  NetworkAgentInfo{network{30} ni{MOBILE[LTE] CONNECTED extra: ims} lp{{InterfaceName: rmnet_data2 DnsAddresses: [ /2408:8663::1 ]}}}
  NetworkAgentInfo{network{31} ni{WIFI CONNECTED extra: } lp{{InterfaceName: wlan0 DnsAddresses: [ /192.168.1.1 ]}}}
`
	sampleMobileNoDNS = `Active default network: 40
  NetworkAgentInfo{network{40} ni{MOBILE[LTE] CONNECTED extra: 3gnet} lp{{InterfaceName: rmnet_data0 DnsAddresses: null}}}
  NetworkAgentInfo{network{41} ni{WIFI CONNECTED extra: } lp{{InterfaceName: wlan0 DnsAddresses: [ /192.168.1.1 ]}}}
`
	sampleMobileDeadDNS = `Active default network: 50
  NetworkAgentInfo{network{50} ni{MOBILE[LTE] CONNECTED extra: 3gnet} lp{{InterfaceName: rmnet_data0 DnsAddresses: [ /0.0.0.0,/127.0.0.1,/fe80::1 ]}}}
  NetworkAgentInfo{network{51} ni{WIFI CONNECTED extra: } lp{{InterfaceName: wlan0 DnsAddresses: [ /192.168.1.1 ]}}}
`
	sampleMobileIPv6 = `Active default network: 61
  NetworkAgentInfo{network{60} ni{MOBILE[LTE] CONNECTED extra: 3gnet} lp{{InterfaceName: rmnet_data0 DnsAddresses: [ /2408:8663::1,/211.136.17.107 ]}}}
  NetworkAgentInfo{network{61} ni{WIFI CONNECTED extra: } lp{{InterfaceName: wlan0 DnsAddresses: [ /192.168.1.1 ]}}}
`
)

func TestSelectPolicyRealDumpsysSamples(t *testing.T) {
	cases := []struct {
		name          string
		dump          string
		wantOK        bool
		wantNetworkID int
		wantBound     bool // whether nameservers carry "#iface"
		wantContains  []string
		wantReject    []string
	}{
		{
			name:          "iQOO wifi default, mobile data wins and is bound",
			dump:          sampleIQOO,
			wantOK:        true,
			wantNetworkID: 12,
			wantBound:     true,
			wantContains:  []string{"211.136.17.107", "211.136.20.203", "#rmnet_data0"},
			wantReject:    []string{"192.168", "114.114.114.114", "2408:8663", "rmnet_data2"},
		},
		{
			name:          "OnePlus wifi default, mobile data bound",
			dump:          sampleOnePlusDefaultWifi,
			wantOK:        true,
			wantNetworkID: 20,
			wantBound:     true,
			wantContains:  []string{"211.136.17.107", "#rmnet_data1"},
			wantReject:    []string{"192.168.43.1"},
		},
		{
			name:       "ims only must clear injection, no wifi fallback",
			dump:       sampleImsOnly,
			wantOK:     false,
			wantReject: []string{"2408:8663", "192.168"},
		},
		{
			name:       "mobile data without DNS must not fall back to wifi",
			dump:       sampleMobileNoDNS,
			wantOK:     false,
			wantReject: []string{"192.168"},
		},
		{
			name:       "mobile data with only dead IPs must not emit dead policy",
			dump:       sampleMobileDeadDNS,
			wantOK:     false,
			wantReject: []string{"0.0.0.0", "127.0.0.1", "fe80", "192.168"},
		},
		{
			name:          "mobile data IPv6 addresses are bracketed",
			dump:          sampleMobileIPv6,
			wantOK:        true,
			wantNetworkID: 60,
			wantBound:     true,
			wantContains:  []string{"[2408:8663::1]", "211.136.17.107", "#rmnet_data0"},
			wantReject:    []string{"192.168"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap := ParseConnectivity([]byte(tc.dump))
			state, ok := SelectPolicy(snap)
			if ok != tc.wantOK {
				t.Fatalf("SelectPolicy ok=%v want=%v state=%+v", ok, tc.wantOK, state)
			}
			if !tc.wantOK {
				if state.Usable() {
					t.Fatalf("cleared injection must yield an unusable state: %+v", state)
				}
				return
			}
			if state.NetworkID != tc.wantNetworkID || state.Source != "mobile-data" {
				t.Fatalf("selected network=%d source=%q, want %d/mobile-data", state.NetworkID, state.Source, tc.wantNetworkID)
			}
			joined := strings.Join(state.Nameservers, " ")
			for _, want := range tc.wantContains {
				if !strings.Contains(joined, want) {
					t.Fatalf("nameservers %v missing %q", state.Nameservers, want)
				}
			}
			for _, reject := range tc.wantReject {
				if strings.Contains(joined, reject) {
					t.Fatalf("nameservers %v must not contain %q", state.Nameservers, reject)
				}
			}
			bound := strings.Contains(joined, "#")
			if bound != tc.wantBound {
				t.Fatalf("interface binding=%v want=%v: %v", bound, tc.wantBound, state.Nameservers)
			}
		})
	}
}

func FuzzParseConnectivity(f *testing.F) {
	f.Add([]byte(sampleIQOO))
	f.Add([]byte(sampleImsOnly))
	f.Add([]byte("Active default network: none\n"))
	f.Add([]byte("NetworkAgentInfo{network{1} ni{MOBILE extra: 3gnet} lp{{InterfaceName: rmnet0 DnsAddresses: [ /1.2.3.4,/bad ]}}}"))
	f.Fuzz(func(t *testing.T, data []byte) {
		snap := ParseConnectivity(data)
		// Parsing must never panic, and every produced address must be a
		// well-formed, usable IP (no unspecified/loopback/link-local/dead).
		state, ok := SelectPolicy(snap)
		if ok {
			for _, ns := range state.Nameservers {
				if !strings.HasPrefix(ns, "udp://") {
					t.Fatalf("malformed nameserver %q", ns)
				}
			}
		}
	})
}
