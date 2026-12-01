package main

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

var getDiskFreeSpace = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")

var diskFree = func(path string) int64 {
	for p := filepath.Clean(path); ; p = filepath.Dir(p) {
		name, err := syscall.UTF16PtrFromString(p)
		if err != nil {
			return 0
		}
		var available uint64
		ok, _, _ := getDiskFreeSpace.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&available)), 0, 0)
		if ok != 0 {
			return int64(available)
		}
		if filepath.Dir(p) == p {
			return 0
		}
	}
}
