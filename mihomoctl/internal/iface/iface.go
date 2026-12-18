// Package iface detects downstream tethering interfaces without ever assuming
// wlan0 (which is normally the upstream Wi-Fi interface).
package iface

import (
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

var downstreamRe = regexp.MustCompile(`^(swlan[0-9]*|ap[0-9]+|wlan[1-9][0-9]*|rndis[0-9]*|ncm[0-9]*|usb[0-9]*|eth[0-9]*|br[0-9]+|softap[0-9]*|wigig[0-9]*|dxe[0-9]*)$`)

type Detection struct {
	Supported  bool     `json:"supported"`
	Upstream   string   `json:"upstream,omitempty"`
	Downstream []string `json:"downstream"`
	Method     string   `json:"method"`
	Warning    string   `json:"warning,omitempty"`
}

func UpstreamInterface() (string, error) {
	if runtime.GOOS != "linux" && runtime.GOOS != "android" {
		return "", fmt.Errorf("unsupported_platform")
	}
	out, err := exec.Command("ip", "route", "get", "1.1.1.1").Output()
	if err != nil {
		return "", err
	}
	return ParseRouteDev(string(out)), nil
}

func ParseRouteDev(out string) string {
	// `ip route get` prints: "1.1.1.1 via ... dev rmnet_data0 src ..."
	fields := strings.Fields(out)
	for i := 0; i+1 < len(fields); i++ {
		if fields[i] == "dev" {
			return fields[i+1]
		}
	}
	return ""
}

// Detect lists candidate downstream interfaces from the kernel interface table.
func Detect() Detection {
	d := Detection{Supported: false, Method: "unsupported", Downstream: []string{}}
	if runtime.GOOS != "linux" && runtime.GOOS != "android" {
		d.Warning = "interface detection is only available on Linux/Android"
		return d
	}
	d.Supported = true
	d.Method = "net-interfaces"
	if up, err := UpstreamInterface(); err == nil && up != "" {
		d.Upstream = up
	} else if err != nil {
		d.Method = "net-interfaces(no-route-query)"
		d.Warning = "could not determine default upstream interface via `ip route get`; candidate list excludes wlan0 by rule"
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		d.Warning = "net.Interfaces failed: " + err.Error()
		return d
	}
	seen := map[string]bool{}
	for _, it := range ifaces {
		name := it.Name
		if name == "lo" || name == d.Upstream {
			continue
		}
		if !downstreamRe.MatchString(name) {
			continue
		}
		if !seen[name] {
			seen[name] = true
			d.Downstream = append(d.Downstream, name)
		}
	}
	sort.Strings(d.Downstream)
	return d
}

// MergeInfo describes the effective shared-mode interface state.
type MergeInfo struct {
	Enabled       bool     `json:"enabled"`
	DataPaths     string   `json:"data_paths"` // local | shared | both
	State         string   `json:"state"`      // disabled | pending | active
	Declared      []string `json:"declared"`
	Detected      []string `json:"detected"`
	Effective     []string `json:"effective"`
	Upstream      string   `json:"upstream,omitempty"`
	DetectionNote string   `json:"detection_note,omitempty"`
}

// DataPathsOf converts the eBPF listener mode into the user-facing proxy scope.
func DataPathsOf(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "shared":
		return "shared"
	case "hybrid", "both":
		return "both"
	default:
		return "local"
	}
}

// RawMode converts a user-facing proxy scope into the eBPF listener mode.
func RawMode(dataPaths string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(dataPaths)) {
	case "local":
		return "local", nil
	case "shared":
		return "shared", nil
	case "both", "hybrid":
		return "hybrid", nil
	default:
		return "", fmt.Errorf("unsupported proxy scope %q (allowed: local, shared, both)", dataPaths)
	}
}

// ModeOf extracts the effective eBPF listener mode from merged config.
func ModeOf(merged map[string]any) (mode string, shared map[string]any, ok bool) {
	listeners, _ := merged["listeners"].([]any)
	for _, l := range listeners {
		lm, isMap := l.(map[string]any)
		if !isMap || fmt.Sprint(lm["type"]) != "ebpf" {
			continue
		}
		mode = "local"
		if m, exists := lm["mode"]; exists && m != nil {
			mode = fmt.Sprint(m)
		} else {
			if local, isMap := lm["local"].(map[string]any); isMap {
				if en, e := local["enable"].(bool); e && en {
					mode = "local"
				}
			}
			if sh, isMap := lm["shared"].(map[string]any); isMap {
				if en, e := sh["enable"].(bool); e && en {
					if mode == "local" {
						mode = "hybrid"
					} else {
						mode = "shared"
					}
				}
			}
		}
		sh, _ := lm["shared"].(map[string]any)
		return mode, sh, true
	}
	return "", nil, false
}

// StringList converts a YAML-decoded []any of scalars to []string.
func StringList(v any) []string {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, it := range x {
			s := strings.TrimSpace(fmt.Sprint(it))
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return append([]string(nil), x...)
	default:
		return nil
	}
}

// ApplyMerge injects effective shared interfaces into the merged config. It
// returns an error when shared mode is enabled but no interface is declared or
// detectable (mihomo rejects an empty shared.interface).
func ApplyMerge(merged map[string]any) (*MergeInfo, error) {
	mode, shared, ok := ModeOf(merged)
	if !ok {
		return &MergeInfo{Enabled: false, DataPaths: "local", State: "disabled"}, nil
	}
	info := &MergeInfo{Enabled: false, DataPaths: DataPathsOf(mode), State: "disabled", Declared: []string{}, Detected: []string{}, Effective: []string{}}
	if mode != "shared" && mode != "hybrid" {
		return info, nil
	}
	info.Enabled = true
	declared := StringList(shared["interface"])
	det := Detect()
	info.Declared = declared
	info.Detected = det.Downstream
	info.Upstream = det.Upstream
	info.DetectionNote = det.Warning
	eff := append([]string{}, declared...)
	seen := map[string]bool{}
	for _, n := range declared {
		seen[n] = true
	}
	for _, n := range det.Downstream {
		if !seen[n] {
			seen[n] = true
			eff = append(eff, n)
		}
	}
	if len(eff) == 0 {
		return info, fmt.Errorf("shared mode is enabled but shared.interface is empty and no downstream interface was detected")
	}
	if shared == nil {
		shared = map[string]any{}
	}
	shared["interface"] = toAnyList(eff)
	if len(det.Downstream) > 0 {
		info.State = "active"
	} else {
		info.State = "pending"
	}
	info.Effective = eff
	return info, nil
}

func toAnyList(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}
