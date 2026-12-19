//go:build !linux

package oplusgms

type platformSystem struct{}

func (platformSystem) Supported() bool { return false }

func (platformSystem) ResolveUID(string) (uint32, bool) { return 0, false }

func (platformSystem) ListKeys(string) ([]uint32, error) { return nil, ErrUnsupported }

func (platformSystem) DeleteKey(string, uint32) (bool, error) { return false, ErrUnsupported }
