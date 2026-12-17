//go:build windows

package proc

import (
	"syscall"
	"unsafe"
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess        = kernel32.NewProc("OpenProcess")
	procGetExitCodeProcess = kernel32.NewProc("GetExitCodeProcess")
	procTerminateProcess   = kernel32.NewProc("TerminateProcess")
	procCloseHandle        = kernel32.NewProc("CloseHandle")
)

const (
	processQueryLimitedInfo = 0x1000
	processTerminate        = 0x0001
	stillActive             = 259
	createNewProcessGroup   = 0x00000200
	detachedProcess         = 0x00000008
)

func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, _, _ := procOpenProcess.Call(processQueryLimitedInfo, 0, uintptr(uint32(pid)))
	if h == 0 {
		return false
	}
	defer procCloseHandle.Call(h)
	var code uint32
	r, _, _ := procGetExitCodeProcess.Call(h, uintptr(unsafe.Pointer(&code)))
	if r == 0 {
		return false
	}
	return code == stillActive
}

func Term(pid int) error {
	h, _, _ := procOpenProcess.Call(processTerminate, 0, uintptr(uint32(pid)))
	if h == 0 {
		return syscall.Errno(5)
	}
	defer procCloseHandle.Call(h)
	r, _, err := procTerminateProcess.Call(h, 1)
	if r == 0 {
		return err
	}
	return nil
}

func Kill(pid int) error { return Term(pid) }

func DetachAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: createNewProcessGroup | detachedProcess}
}
