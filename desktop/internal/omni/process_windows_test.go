package omni

import "syscall"

func gone(pid int) bool {
	handle, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return err == syscall.Errno(87) // ERROR_INVALID_PARAMETER for a PID that no longer exists
	}
	defer syscall.CloseHandle(handle)
	state, err := syscall.WaitForSingleObject(handle, 0)
	return err == nil && state == syscall.WAIT_OBJECT_0
}
