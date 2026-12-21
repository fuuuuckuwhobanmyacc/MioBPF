package androidnet

import (
	"fmt"
	"testing"
)

const connectivityFixture = `Active default network: 104
  NetworkAgentInfo{network{102}  handle{1}  ni{MOBILE[LTE] CONNECTED extra: ims} created=x lp{{InterfaceName: rmnet_data2 LinkAddresses: [ 2408:8563::5/64 ] DnsAddresses: [ /2408:8663::1,/2408:8662::1 ] PcscfAddresses: [ /2408:8142::5 ] Domains: null}}}
  NetworkAgentInfo{network{103}  handle{2}  ni{MOBILE[LTE] CONNECTED extra: 3gnet} created=x lp{{InterfaceName: rmnet_data0 LinkAddresses: [ 10.0.0.5/32 ] DnsAddresses: [ /211.136.17.107,/211.136.20.203 ] Domains: null}}}
  NetworkAgentInfo{network{104}  handle{3}  ni{WIFI CONNECTED extra: } created=x lp{{InterfaceName: wlan0 LinkAddresses: [ 192.168.1.5/24 ] DnsAddresses: [ /192.168.1.1,/114.114.114.114,/fe80::1%wlan0 ] Domains: null}}}
  NetworkAgentInfo{network{105}  handle{4}  ni{WIFI CONNECTED extra: } created=x lp{{InterfaceName: wlan1 DnsAddresses: [ /127.0.0.1,/::1,/0.0.0.0,/ff02::1,/bad ] Domains: null}}}
`

func TestParseConnectivityKeepsNetworkContextAndFiltersInvalidDNS(t *testing.T) {
	snap := ParseConnectivity([]byte(connectivityFixture))
	if snap.DefaultNetworkID != 104 {
		t.Fatalf("default network=%d", snap.DefaultNetworkID)
	}
	if len(snap.Networks) != 4 {
		t.Fatalf("networks=%d: %+v", len(snap.Networks), snap.Networks)
	}
	ims := snap.Networks[0]
	if ims.ID != 102 || ims.Transport != "mobile" || !ims.HasExtra("ims") || ims.Interface != "rmnet_data2" {
		t.Fatalf("ims network parsed incorrectly: %+v", ims)
	}
	if fmt.Sprint(ims.DNS) != fmt.Sprint([]string{"2408:8663::1", "2408:8662::1"}) {
		t.Fatalf("ims DNS=%v", ims.DNS)
	}
	data := snap.Networks[1]
	if data.ID != 103 || data.IsMobile() == false || data.HasExtra("ims") || data.Interface != "rmnet_data0" {
		t.Fatalf("mobile data network parsed incorrectly: %+v", data)
	}
	if len(data.DNS) != 2 || data.DNS[0] != "211.136.17.107" || data.DNS[1] != "211.136.20.203" {
		t.Fatalf("mobile data DNS=%v", data.DNS)
	}
	wifi := snap.Networks[2]
	if wifi.ID != 104 || wifi.IsMobile() || wifi.Transport != "wifi" || wifi.Interface != "wlan0" {
		t.Fatalf("wifi network parsed incorrectly: %+v", wifi)
	}
	if len(wifi.DNS) != 2 || wifi.DNS[0] != "192.168.1.1" || wifi.DNS[1] != "114.114.114.114" {
		t.Fatalf("wifi DNS should exclude link-local: %v", wifi.DNS)
	}
	bad := snap.Networks[3]
	if len(bad.DNS) != 0 {
		t.Fatalf("loopback/unspecified/multicast/bad DNS must be filtered: %v", bad.DNS)
	}
	// Default network is 104 (wlan0): its DNS must lead the flat list so a
	// slow IMS/mobile server cannot eat the whole resolution budget first.
	all := snap.AllDNSServers()
	wantAll := []string{"192.168.1.1", "114.114.114.114", "2408:8663::1", "2408:8662::1", "211.136.17.107", "211.136.20.203"}
	if fmt.Sprint(all) != fmt.Sprint(wantAll) {
		t.Fatalf("flat DNS union=%v, want default-network-first %v", all, wantAll)
	}
}

func TestAllDNSServersNoDefaultKeepsOriginalOrder(t *testing.T) {
	snap := ParseConnectivity([]byte(`Active default network: none
NetworkAgentInfo{network{7} ni{WIFI CONNECTED} lp{{InterfaceName: wlan0 DnsAddresses: [ /192.168.1.1 ]}}}
NetworkAgentInfo{network{8} ni{MOBILE CONNECTED} lp{{InterfaceName: rmnet_data0 DnsAddresses: [ /211.136.17.107 ]}}}
`))
	if snap.DefaultNetworkID != 0 {
		t.Fatalf("default network=%d, want 0", snap.DefaultNetworkID)
	}
	all := snap.AllDNSServers()
	want := []string{"192.168.1.1", "211.136.17.107"}
	if fmt.Sprint(all) != fmt.Sprint(want) {
		t.Fatalf("flat DNS union=%v, want original order %v", all, want)
	}
}

func TestParseConnectivityHandlesDisconnectedOrMissingNetworkBlocks(t *testing.T) {
	snap := ParseConnectivity([]byte(`Active default network: none
NetworkAgentInfo{network{7} ni{WIFI CONNECTED extra: } lp{{InterfaceName: wlan0 DnsAddresses: null}}}
`))
	if snap.DefaultNetworkID != 0 || len(snap.Networks) != 1 || len(snap.Networks[0].DNS) != 0 {
		t.Fatalf("snapshot=%+v", snap)
	}
}
