//go:build !windows

package proc

import (
	"os"
	"strconv"
	"syscall"
)

func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	// kill(pid, 0) succeeds for zombies too. The daemon reaps its children
	// properly, but keep this check as a safety net for any unreaped child: a
	// zombie must never make stop wait 5s for SIGTERM and then 2s after SIGKILL.
	if data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil && statIsZombie(data) {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func Term(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }
func Kill(pid int) error { return syscall.Kill(pid, syscall.SIGKILL) }

func DetachAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
