package androidnet

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSelectPolicyPrefersMobileDataWithoutWifiDNS(t *testing.T) {
	snap := ParseConnectivity([]byte(connectivityFixture))
	state, ok := SelectPolicy(snap)
	if !ok {
		t.Fatal("mobile data+IMS snapshot unexpectedly had no candidate")
	}
	if state.Source != "mobile-data" || state.NetworkID != 103 || state.Interface != "rmnet_data0" {
		t.Fatalf("selected wrong network: %+v", state)
	}
	for _, ns := range state.Nameservers {
		if strings.Contains(ns, "192.168") || strings.Contains(ns, "114.114.114.114") {
			t.Fatalf("Wi-Fi DNS leaked into the 3gpp policy: %v", state.Nameservers)
		}
		if !strings.Contains(ns, "#rmnet_data0") {
			t.Fatalf("non-default mobile data network must be interface-bound: %v", state.Nameservers)
		}
	}
	if len(state.Networks) != 1 || state.Networks[0].ID != 103 {
		t.Fatalf("state should record the selected network tuple: %+v", state)
	}
}

func TestSelectPolicyMobileDataDefaultIsNotBound(t *testing.T) {
	snap := ParseConnectivity([]byte(strings.Replace(connectivityFixture, "Active default network: 104", "Active default network: 103", 1)))
	state, ok := SelectPolicy(snap)
	if !ok || state.Source != "mobile-data" || state.NetworkID != 103 {
		t.Fatalf("state=%+v ok=%v", state, ok)
	}
	for _, ns := range state.Nameservers {
		if strings.Contains(ns, "#") {
			t.Fatalf("default mobile data DNS should not need interface binding: %v", state.Nameservers)
		}
	}
}

func TestSelectPolicyUsesIMSOnlyWithInterfaceBindingWhenNoMobileData(t *testing.T) {
	snap := ParseConnectivity([]byte(connectivityFixture))
	snap.Networks = []Network{snap.Networks[0], snap.Networks[2]}
	state, ok := SelectPolicy(snap)
	if !ok || state.Source != "ims" || state.NetworkID != 102 || state.Interface != "rmnet_data2" {
		t.Fatalf("state=%+v ok=%v", state, ok)
	}
	if len(state.Nameservers) != 2 {
		t.Fatalf("nameservers=%v", state.Nameservers)
	}
	for _, ns := range state.Nameservers {
		if !strings.HasPrefix(ns, "udp://[") || !strings.HasSuffix(ns, "]:53#rmnet_data2") {
			t.Fatalf("IMS DNS must be udp://<v6>:53#<ims-iface>: %v", state.Nameservers)
		}
		if strings.Contains(ns, "192.168") {
			t.Fatalf("Wi-Fi DNS leaked into IMS policy: %v", state.Nameservers)
		}
	}
}

func TestSelectPolicyRejectsWifiOnlyAndEmptyIMSInterface(t *testing.T) {
	wifiOnly := ParseConnectivity([]byte(connectivityFixture))
	wifiOnly.Networks = []Network{wifiOnly.Networks[2]}
	if _, ok := SelectPolicy(wifiOnly); ok {
		t.Fatal("Wi-Fi DNS must never become the 3gpp policy")
	}
	ims := ParseConnectivity([]byte(connectivityFixture)).Networks[0]
	ims.Interface = ""
	if _, ok := SelectPolicy(Snapshot{Networks: []Network{ims}}); ok {
		t.Fatal("IMS DNS without an interface must not be emitted unbound")
	}
}

func TestPolicyStateRoundTripAndSelectionEquality(t *testing.T) {
	state, _ := SelectPolicy(ParseConnectivity([]byte(connectivityFixture)))
	path := filepath.Join(t.TempDir(), "state.json")
	if err := SavePolicyState(path, state); err != nil {
		t.Fatal(err)
	}
	got, exists, err := LoadPolicyState(path)
	if err != nil || !exists {
		t.Fatalf("load err=%v exists=%v", err, exists)
	}
	if !got.SameSelection(state) || !got.Usable() {
		t.Fatalf("round trip changed state: got=%+v want=%+v", got, state)
	}
	if !got.SameSelection(state) {
		t.Fatal("same selection should be equal")
	}
	changed := state
	changed.Interface = "rmnet_data9"
	if state.SameSelection(changed) {
		t.Fatal("interface change must trigger a reload")
	}
	changed = state
	changed.Nameservers = append([]string{}, state.Nameservers...)
	changed.Nameservers[0] = strings.Replace(changed.Nameservers[0], "211.136.17.107", "211.136.17.108", 1)
	if state.SameSelection(changed) {
		t.Fatal("DNS change must trigger a reload")
	}
	if NameserverInterface(state.Nameservers[0]) != "rmnet_data0" {
		t.Fatalf("interface extraction failed: %v", state.Nameservers[0])
	}
}
