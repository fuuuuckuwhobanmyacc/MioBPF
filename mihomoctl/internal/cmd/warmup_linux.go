//go:build linux

package cmd

import (
	"os"
	"os/exec"
	"syscall"

	"mihomoctl/internal/paths"
)

// spawnWarmup detaches a `__warmup` copy of this binary (new session, stdio
// to /dev/null) so the delay test outlives the CLI process without blocking
// start/restart. The caller may be the long-lived daemon, so the child is
// reaped in a goroutine instead of left as a zombie.
func spawnWarmup(p paths.Paths) {
	self, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(self, "__warmup")
	cmd.Env = append(os.Environ(),
		"MIHOMO_MODULE_DIR="+p.ModuleDir,
		"MIHOMO_DATA_DIR="+p.DataDir,
		"MIHOMO_RUNTIME_DIR="+p.RuntimeDir,
	)
	devnull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return
	}
	defer devnull.Close()
	cmd.Stdin = devnull
	cmd.Stdout = devnull
	cmd.Stderr = devnull
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return
	}
	go func() { _ = cmd.Wait() }()
}
