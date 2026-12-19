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

func TestSelectPolicyNeverFallsBackToIMSDNSWithoutMobileData(t *testing.T) {
	snap := ParseConnectivity([]byte(connectivityFixture))
	snap.Networks = []Network{snap.Networks[0], snap.Networks[2]}
	if state, ok := SelectPolicy(snap); ok {
		t.Fatalf("extra: ims DNS must not be selected after iQOO showed it is unreachable: %+v", state)
	}
}

func TestSelectPolicyRejectsWifiOnlyAndIDSOnly(t *testing.T) {
	wifiOnly := ParseConnectivity([]byte(connectivityFixture))
	wifiOnly.Networks = []Network{wifiOnly.Networks[2]}
	if _, ok := SelectPolicy(wifiOnly); ok {
		t.Fatal("Wi-Fi DNS must never become the 3gpp policy")
	}
	imsOnly := ParseConnectivity([]byte(connectivityFixture))
	imsOnly.Networks = []Network{imsOnly.Networks[0]}
	if _, ok := SelectPolicy(imsOnly); ok {
		t.Fatal("IMS-only DNS must not be emitted")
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
