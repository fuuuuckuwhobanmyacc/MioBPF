//go:build linux

package oplusgms

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/cilium/ebpf"
)

type platformSystem struct{}

func (platformSystem) Supported() bool { return true }

func (platformSystem) ResolveUID(pkg string) (uint32, bool) {
	// /data/user_de is device-encrypted and readable before first unlock;
	// /data/data is the credential-encrypted fallback.
	for _, base := range []string{"/data/user_de/0", "/data/data"} {
		fi, err := os.Stat(filepath.Join(base, pkg))
		if err != nil || !fi.IsDir() {
			continue
		}
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			return st.Uid, true
		}
	}
	return 0, false
}

func openPinned(path string) (*ebpf.Map, error) {
	m, err := ebpf.LoadPinnedMap(path, &ebpf.LoadPinOptions{})
	if err != nil {
		return nil, fmt.Errorf("open pinned map %s: %w", filepath.Base(path), err)
	}
	return m, nil
}

func (platformSystem) ListKeys(path string) ([]uint32, error) {
	m, err := openPinned(path)
	if err != nil {
		return nil, err
	}
	defer m.Close()
	if m.KeySize() != 4 || m.ValueSize() != 4 {
		return nil, fmt.Errorf("unexpected map layout key=%dB value=%dB", m.KeySize(), m.ValueSize())
	}
	keys := []uint32{}
	it := m.Iterate()
	var k, v uint32
	for it.Next(&k, &v) {
		keys = append(keys, k)
	}
	if err := it.Err(); err != nil {
		return nil, fmt.Errorf("iterate %s: %w", filepath.Base(path), err)
	}
	return keys, nil
}

func (platformSystem) DeleteKey(path string, uid uint32) (bool, error) {
	m, err := openPinned(path)
	if err != nil {
		return false, err
	}
	defer m.Close()
	if m.KeySize() != 4 {
		return false, fmt.Errorf("unexpected key size %dB", m.KeySize())
	}
	// uint32 is marshalled little-endian on arm64/amd64, matching netd's key.
	err = m.Delete(uid)
	if errors.Is(err, ebpf.ErrKeyNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("delete %s uid=%d: %w", filepath.Base(path), uid, err)
	}
	return true, nil
}
