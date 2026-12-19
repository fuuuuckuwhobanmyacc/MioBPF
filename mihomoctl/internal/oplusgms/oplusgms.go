// Package oplusgms clears the Oplus/ColorOS netd eBPF per-UID socket limit
// maps for Google apps (GMS / Play Store / GSF / ConfigUpdater).
//
// Gating is feature-based, not brand-based: the device is applicable only when
// one of the pinned maps exists under /sys/fs/bpf. On every other device the
// detection is a few os.Stat calls and nothing else happens.
package oplusgms

import (
	"errors"
	"os"
	"path/filepath"
)

// Packages whose UIDs Oplus netd may pin in the limit maps.
var Packages = []string{
	"com.google.android.gms",
	"com.android.vending",
	"com.google.android.gsf",
	"com.google.android.configupdater",
}

// Pinned map paths under /sys/fs/bpf.
const (
	MapWLAN = "/sys/fs/bpf/map_oplus-netd_app_wlan_socket_uid_limit_map"
	MapQCOM = "/sys/fs/bpf/map_oplus-netd_app_qcom_socket_uid_limit_map"
	MapMTK  = "/sys/fs/bpf/map_oplus-netd_app_mtk_socket_uid_limit_map"
)

// DefaultMapPaths are all candidate limit maps. Only the ones actually pinned
// on the device are touched; the MTK map is empty on Qualcomm phones.
var DefaultMapPaths = []string{MapWLAN, MapQCOM, MapMTK}

// ErrUnsupported is returned by the non-Linux backend.
var ErrUnsupported = errors.New("Oplus GMS BPF maps can only be accessed on Linux/Android")

// System abstracts OS-facing operations so the decision logic is testable on
// any host.
type System interface {
	// Supported reports whether pinned BPF maps are accessible on this OS.
	Supported() bool
	// ResolveUID returns the owning uid of a package's data dir.
	ResolveUID(pkg string) (uint32, bool)
	// ListKeys returns the current 4-byte (uint32) keys of a pinned map.
	ListKeys(mapPath string) ([]uint32, error)
	// DeleteKey removes uid from mapPath. deleted is false (and err nil) when
	// the key does not exist.
	DeleteKey(mapPath string, uid uint32) (deleted bool, err error)
}

// Config carries the candidate map paths and the OS backend.
type Config struct {
	MapPaths []string
	Sys      System
}

func DefaultConfig() Config {
	return Config{MapPaths: DefaultMapPaths, Sys: platformSystem{}}
}

type MapStatus struct {
	Path   string   `json:"path"`
	Name   string   `json:"name"`
	Exists bool     `json:"exists"`
	Count  int      `json:"count"` // -1 when the map could not be read
	Keys   []uint32 `json:"keys,omitempty"`
	Error  string   `json:"error,omitempty"`
}

type PackageStatus struct {
	Package string `json:"package"`
	Present bool   `json:"present"`
	UID     uint32 `json:"uid,omitempty"`
}

type Status struct {
	Applicable bool            `json:"applicable"`
	Supported  bool            `json:"supported"`
	Pins       []string        `json:"pins"`
	Maps       []MapStatus     `json:"maps"`
	Packages   []PackageStatus `json:"packages"`
	Note       string          `json:"note,omitempty"`
}

// PinPaths returns the subset of map paths that currently exist. This is the
// cheap os.Stat-only gate used by hot paths.
func PinPaths(mapPaths []string) []string {
	out := []string{}
	for _, p := range mapPaths {
		if _, err := os.Stat(p); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// Status reports which limit maps are pinned, their current keys, and the
// resolved UIDs of the Google packages. Never mutates anything.
func (c Config) Status() Status {
	st := Status{
		Supported: c.Sys.Supported(),
		Pins:      PinPaths(c.MapPaths),
		Maps:      []MapStatus{},
		Packages:  []PackageStatus{},
	}
	st.Applicable = len(st.Pins) > 0
	if !st.Applicable {
		st.Note = "no Oplus netd UID limit maps pinned on this device"
		return st
	}
	for _, p := range c.MapPaths {
		ms := MapStatus{Path: p, Name: filepath.Base(p), Count: -1}
		if _, err := os.Stat(p); err != nil {
			st.Maps = append(st.Maps, ms)
			continue
		}
		ms.Exists = true
		if !c.Sys.Supported() {
			ms.Error = ErrUnsupported.Error()
		} else if keys, err := c.Sys.ListKeys(p); err != nil {
			ms.Error = err.Error()
		} else {
			ms.Keys = keys
			ms.Count = len(keys)
		}
		st.Maps = append(st.Maps, ms)
	}
	for _, pkg := range Packages {
		ps := PackageStatus{Package: pkg}
		if uid, ok := c.Sys.ResolveUID(pkg); ok {
			ps.Present = true
			ps.UID = uid
		}
		st.Packages = append(st.Packages, ps)
	}
	return st
}

type DeletedEntry struct {
	Map     string `json:"map"`
	Package string `json:"package"`
	UID     uint32 `json:"uid"`
}

type Failure struct {
	Map     string `json:"map"`
	Package string `json:"package"`
	UID     uint32 `json:"uid"`
	Error   string `json:"error"`
}

type ClearResult struct {
	Applicable  bool            `json:"applicable"`
	Supported   bool            `json:"supported"`
	MapsChecked int             `json:"maps_checked"`
	Packages    []PackageStatus `json:"packages,omitempty"`
	Deleted     []DeletedEntry  `json:"deleted"`
	Failed      []Failure       `json:"failed,omitempty"`
	Note        string          `json:"note,omitempty"`
}

// Clear deletes the Google package UIDs from every pinned limit map. It is a
// strict no-op when no map is pinned. Missing keys are ignored; only real
// deletions or errors are reported.
func (c Config) Clear() ClearResult {
	res := ClearResult{Supported: c.Sys.Supported(), Deleted: []DeletedEntry{}}
	maps := PinPaths(c.MapPaths)
	if len(maps) == 0 {
		res.Note = "no Oplus netd UID limit maps pinned on this device"
		return res
	}
	res.Applicable = true
	res.MapsChecked = len(maps)
	if !c.Sys.Supported() {
		res.Note = ErrUnsupported.Error()
		return res
	}
	type target struct {
		pkg string
		uid uint32
	}
	targets := make([]target, 0, len(Packages))
	for _, pkg := range Packages {
		ps := PackageStatus{Package: pkg}
		if uid, ok := c.Sys.ResolveUID(pkg); ok {
			ps.Present = true
			ps.UID = uid
			targets = append(targets, target{pkg: pkg, uid: uid})
		}
		res.Packages = append(res.Packages, ps)
	}
	for _, mp := range maps {
		for _, t := range targets {
			deleted, err := c.Sys.DeleteKey(mp, t.uid)
			if err != nil {
				res.Failed = append(res.Failed, Failure{Map: mp, Package: t.pkg, UID: t.uid, Error: err.Error()})
				continue
			}
			if deleted {
				res.Deleted = append(res.Deleted, DeletedEntry{Map: mp, Package: t.pkg, UID: t.uid})
			}
		}
	}
	return res
}
