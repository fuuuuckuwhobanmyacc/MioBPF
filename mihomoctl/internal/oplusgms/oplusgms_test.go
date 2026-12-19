package oplusgms

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type fakeSystem struct {
	supported   bool
	uids        map[string]uint32
	keys        map[string][]uint32
	errPaths    map[string]error
	deleteCalls int
}

func (f *fakeSystem) Supported() bool { return f.supported }

func (f *fakeSystem) ResolveUID(pkg string) (uint32, bool) {
	uid, ok := f.uids[pkg]
	return uid, ok
}

func (f *fakeSystem) ListKeys(path string) ([]uint32, error) {
	if err := f.errPaths[path]; err != nil {
		return nil, err
	}
	return append([]uint32(nil), f.keys[path]...), nil
}

func (f *fakeSystem) DeleteKey(path string, uid uint32) (bool, error) {
	f.deleteCalls++
	if err := f.errPaths[path]; err != nil {
		return false, err
	}
	keys := f.keys[path]
	for i, k := range keys {
		if k == uid {
			f.keys[path] = append(keys[:i], keys[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func touchMap(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNoMapsIsNoOp(t *testing.T) {
	dir := t.TempDir()
	fs := &fakeSystem{
		supported: true,
		uids:      map[string]uint32{"com.google.android.gms": 10113},
		keys:      map[string][]uint32{},
	}
	cfg := Config{
		MapPaths: []string{
			filepath.Join(dir, "map_wlan"),
			filepath.Join(dir, "map_qcom"),
			filepath.Join(dir, "map_mtk"),
		},
		Sys: fs,
	}
	st := cfg.Status()
	if st.Applicable || len(st.Pins) != 0 || len(st.Maps) != 0 || len(st.Packages) != 0 {
		t.Fatalf("unexpected status on non-Oplus: %+v", st)
	}
	res := cfg.Clear()
	if res.Applicable || res.MapsChecked != 0 || len(res.Deleted) != 0 || len(res.Failed) != 0 {
		t.Fatalf("unexpected clear on non-Oplus: %+v", res)
	}
	if fs.deleteCalls != 0 {
		t.Fatalf("delete must not be called when no map is pinned, calls=%d", fs.deleteCalls)
	}
}

func TestStatusAndClearDeletesGoogleKeys(t *testing.T) {
	dir := t.TempDir()
	wlan := touchMap(t, dir, "map_wlan")
	qcom := touchMap(t, dir, "map_qcom")
	mtk := filepath.Join(dir, "map_mtk") // not pinned
	const (
		uidGMS       = 10113
		uidVending   = 10094
		uidGSF       = 10286
		uidUpdater   = 10097
		uidUnrelated = 10241
	)
	fs := &fakeSystem{
		supported: true,
		uids: map[string]uint32{
			"com.google.android.gms":           uidGMS,
			"com.android.vending":              uidVending,
			"com.google.android.gsf":           uidGSF,
			"com.google.android.configupdater": uidUpdater,
		},
		keys: map[string][]uint32{
			wlan: {uidGMS, uidVending, uidUnrelated},
			qcom: {uidGMS, uidGSF},
		},
		errPaths: map[string]error{},
	}
	cfg := Config{MapPaths: []string{wlan, qcom, mtk}, Sys: fs}

	st := cfg.Status()
	if !st.Applicable || len(st.Pins) != 2 {
		t.Fatalf("applicable=%v pins=%v", st.Applicable, st.Pins)
	}
	if len(st.Maps) != 3 {
		t.Fatalf("maps=%d", len(st.Maps))
	}
	if st.Maps[0].Count != 3 || len(st.Maps[0].Keys) != 3 || st.Maps[0].Error != "" {
		t.Fatalf("wlan status: %+v", st.Maps[0])
	}
	if st.Maps[1].Count != 2 {
		t.Fatalf("qcom status: %+v", st.Maps[1])
	}
	if st.Maps[2].Exists || st.Maps[2].Count != -1 {
		t.Fatalf("mtk should be absent: %+v", st.Maps[2])
	}
	if len(st.Packages) != 4 || !st.Packages[0].Present || st.Packages[0].UID != uidGMS {
		t.Fatalf("packages: %+v", st.Packages)
	}

	res := cfg.Clear()
	if !res.Applicable || res.MapsChecked != 2 {
		t.Fatalf("clear header: %+v", res)
	}
	if len(res.Failed) != 0 {
		t.Fatalf("failed: %+v", res.Failed)
	}
	if len(res.Deleted) != 4 {
		t.Fatalf("expected 4 deletions (gms+vending on wlan, gms+gsf on qcom), got %d: %+v", len(res.Deleted), res.Deleted)
	}
	if len(fs.keys[wlan]) != 1 || fs.keys[wlan][0] != uidUnrelated {
		t.Fatalf("unrelated key must stay: %v", fs.keys[wlan])
	}
	if len(fs.keys[qcom]) != 0 {
		t.Fatalf("qcom should be empty: %v", fs.keys[qcom])
	}

	// Second run is a no-op: all Google keys already gone.
	again := cfg.Clear()
	if len(again.Deleted) != 0 || len(again.Failed) != 0 {
		t.Fatalf("second clear must be empty: %+v", again)
	}
}

func TestClearSkipsMissingPackagesAndReportsErrors(t *testing.T) {
	dir := t.TempDir()
	wlan := touchMap(t, dir, "map_wlan")
	qcom := touchMap(t, dir, "map_qcom")
	fs := &fakeSystem{
		supported: true,
		uids: map[string]uint32{
			"com.google.android.gms": 10113,
		},
		keys: map[string][]uint32{
			wlan: {10113},
			qcom: {10113},
		},
		errPaths: map[string]error{wlan: errors.New("permission denied")},
	}
	cfg := Config{MapPaths: []string{wlan, qcom}, Sys: fs}

	res := cfg.Clear()
	if len(res.Failed) != 1 || res.Failed[0].Package != "com.google.android.gms" {
		t.Fatalf("failed: %+v", res.Failed)
	}
	if len(res.Deleted) != 1 || res.Deleted[0].Map != qcom {
		t.Fatalf("deleted: %+v", res.Deleted)
	}
	if len(res.Packages) != 4 || res.Packages[1].Present {
		t.Fatalf("packages: %+v", res.Packages)
	}
}

func TestUnsupportedPlatformOnlyReports(t *testing.T) {
	dir := t.TempDir()
	wlan := touchMap(t, dir, "map_wlan")
	fs := &fakeSystem{supported: false, uids: map[string]uint32{}, keys: map[string][]uint32{}}
	cfg := Config{MapPaths: []string{wlan}, Sys: fs}

	st := cfg.Status()
	if !st.Applicable || st.Supported || len(st.Maps) != 1 || st.Maps[0].Error == "" {
		t.Fatalf("status: %+v", st)
	}
	res := cfg.Clear()
	if !res.Applicable || len(res.Deleted) != 0 || res.Note == "" || fs.deleteCalls != 0 {
		t.Fatalf("clear: %+v calls=%d", res, fs.deleteCalls)
	}
}
