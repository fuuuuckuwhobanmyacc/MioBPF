//go:build linux

package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"mihomoctl/internal/paths"
)

// spawnRulesWatch starts the lightweight rules scheduler detached from the
// current CLI process (new session, stdio to /dev/null). service.sh enforces a
// single instance via an atomic mkdir lock and exits on its own once the core
// stops, so start/restart can call this unconditionally after success.
func spawnRulesWatch(p paths.Paths) error {
	script := filepath.Join(p.ModuleDir, "service.sh")
	if _, err := os.Stat(script); err != nil {
		return err
	}
	shell := "/system/bin/sh"
	if _, err := os.Stat(shell); err != nil {
		shell = "sh"
	}
	cmd := exec.Command(shell, script, "--rules-watch")
	cmd.Env = append(os.Environ(),
		"MIHOMO_MODULE_DIR="+p.ModuleDir,
		"MIHOMO_DATA_DIR="+p.DataDir,
		"MIHOMO_RUNTIME_DIR="+p.RuntimeDir,
	)
	devnull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer devnull.Close()
	cmd.Stdin = devnull
	cmd.Stdout = devnull
	cmd.Stderr = devnull
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	// The caller may be the long-lived daemon. Reap the watcher when it exits
	// (core stop makes the script exit) instead of leaving a zombie child.
	go func() { _ = cmd.Wait() }()
	return nil
}
