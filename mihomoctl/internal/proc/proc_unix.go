//go:build !windows

package proc

import "syscall"

func Alive(pid int) bool {
	if pid <= 0 {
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
