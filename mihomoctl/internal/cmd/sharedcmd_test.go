package cmd

import (
	"reflect"
	"strings"
	"testing"

	"mihomoctl/internal/yamlutil"
)

func TestSharedModeFromFragment(t *testing.T) {
	cases := map[string]string{
		"listeners:\n  - type: ebpf\n    mode: hybrid\n":                                                "hybrid",
		"listeners:\n  - type: ebpf\n    mode: shared\n":                                                "shared",
		"listeners:\n  - type: ebpf\n    mode: local\n":                                                 "local",
		"listeners:\n  - type: ebpf\n    local:\n      enable: true\n    shared:\n      enable: true\n": "hybrid",
		"listeners:\n  - type: ebpf\n    shared:\n      enabled: true\n":                                "shared",
	}
	for in, want := range cases {
		got, err := sharedModeFromFragment([]byte(in))
		if err != nil || got != want {
			t.Errorf("sharedModeFromFragment(%q)=%q,%v want %q", in, got, err, want)
		}
	}
	if _, err := sharedModeFromFragment([]byte("listeners: []\n")); err == nil {
		t.Fatal("missing ebpf listener should fail")
	}
}

func TestEnsureSharedDefaults(t *testing.T) {
	doc, err := yamlutil.Parse([]byte("listeners:\n  - type: ebpf\n    mode: hybrid\n"))
	if err != nil {
		t.Fatal(err)
	}
	root, err := yamlutil.Root(doc)
	if err != nil {
		t.Fatal(err)
	}
	listener := yamlutil.FindListener(root, "ebpf")
	if listener == nil {
		t.Fatal("listener not found")
	}
	ensureSharedDefaults(listener)
	out, err := yamlutil.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{"shared:", "packet_rewrite", "hijack", "swlan0", "ap0", "rndis0"} {
		if !strings.Contains(s, want) {
			t.Fatalf("marshal output missing %q:\n%s", want, s)
		}
	}
}

func TestSharedSyncDelta(t *testing.T) {
	cases := []struct {
		name             string
		declared         []string
		runtime          []string
		detected         []string
		wantAdded        []string
		wantMissingInRun []string
	}{
		{"new hotspot iface", []string{"swlan0", "ap0"}, []string{"swlan0", "ap0"}, []string{"ap0", "wlan2"}, []string{"wlan2"}, []string{"wlan2"}},
		{"declared but absent from runtime", []string{"ap0", "wlan2"}, []string{"ap0"}, []string{"wlan2"}, []string{}, []string{"wlan2"}},
		{"already reconciled", []string{"ap0", "wlan2"}, []string{"ap0", "wlan2"}, []string{"wlan2"}, []string{}, []string{}},
		{"no downstream detected", []string{"ap0"}, []string{"ap0"}, []string{}, []string{}, []string{}},
		{"duplicate detection once", []string{"ap0"}, []string{"ap0"}, []string{"wlan2", "wlan2"}, []string{"wlan2"}, []string{"wlan2"}},
	}
	for _, c := range cases {
		added, missing := sharedSyncDelta(c.declared, c.runtime, c.detected)
		if !reflect.DeepEqual(added, c.wantAdded) || !reflect.DeepEqual(missing, c.wantMissingInRun) {
			t.Errorf("%s: sharedSyncDelta=%v,%v want %v,%v", c.name, added, missing, c.wantAdded, c.wantMissingInRun)
		}
	}
}
