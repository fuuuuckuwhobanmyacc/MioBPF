//go:build !linux

package cmd

import "mihomoctl/internal/paths"

// spawnWarmup is a no-op on non-Android hosts (unit tests).
func spawnWarmup(paths.Paths) {}
