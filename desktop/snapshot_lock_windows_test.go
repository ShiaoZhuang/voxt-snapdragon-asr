package main

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// The file was opened synchronously. Windows releases this lock when the
// snapshot cleanup closes f, including when a test process exits early.
func lockSnapshotFile(f *os.File) error {
	const lockExclusive = 2
	var overlapped syscall.Overlapped
	ok, _, err := syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx").Call(
		f.Fd(), lockExclusive, 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
	runtime.KeepAlive(f)
	if ok == 0 {
		return err
	}
	return nil
}
