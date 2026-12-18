package iface

import "testing"

func TestParseRouteDev(t *testing.T) {
	cases := map[string]string{
		"1.1.1.1 via 192.168.1.1 dev rmnet_data0 src 192.168.1.2 uid 0":    "rmnet_data0",
		"1.1.1.1 dev wlan0 table 1001 src 192.168.0.2":                     "wlan0",
		"1.1.1.1 via inet6 fe80::1 dev rmnet_data1 src 2408::1 metric 100": "rmnet_data1",
		"blackhole 1.1.1.1": "",
	}
	for in, want := range cases {
		if got := ParseRouteDev(in); got != want {
			t.Errorf("ParseRouteDev(%q)=%q want %q", in, got, want)
		}
	}
}

func TestModeOf(t *testing.T) {
	m := map[string]any{
		"listeners": []any{
			map[string]any{"type": "ebpf", "mode": "hybrid", "shared": map[string]any{"interface": []any{"ap0"}}},
		},
	}
	mode, shared, ok := ModeOf(m)
	if !ok || mode != "hybrid" || shared == nil {
		t.Fatalf("mode=%s ok=%v", mode, ok)
	}
	got := StringList(shared["interface"])
	if len(got) != 1 || got[0] != "ap0" {
		t.Fatalf("interfaces=%v", got)
	}
}

func TestProxyScopeMapping(t *testing.T) {
	cases := map[string]string{
		"local":   "local",
		"shared":  "shared",
		"hybrid":  "both",
		"both":    "both",
		"unknown": "local",
	}
	for in, want := range cases {
		if got := DataPathsOf(in); got != want {
			t.Errorf("DataPathsOf(%q)=%q want %q", in, got, want)
		}
	}
	rawCases := map[string]string{
		"local":  "local",
		"shared": "shared",
		"both":   "hybrid",
		"hybrid": "hybrid",
	}
	for in, want := range rawCases {
		got, err := RawMode(in)
		if err != nil || got != want {
			t.Errorf("RawMode(%q)=%q,%v want %q", in, got, err, want)
		}
	}
	if _, err := RawMode("bad"); err == nil {
		t.Fatal("RawMode(bad) should fail")
	}
}
