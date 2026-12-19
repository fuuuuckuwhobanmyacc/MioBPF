//go:build !linux

package cmd

import "mihomoctl/internal/paths"

// spawnRulesWatch is a no-op on non-Android hosts (unit tests); the scheduler
// only exists on the device where service.sh is shipped.
func spawnRulesWatch(paths.Paths) error { return nil }
