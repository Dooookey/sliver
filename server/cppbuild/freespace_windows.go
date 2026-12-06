//go:build windows

package cppbuild

import (
	"syscall"
	"unsafe"
)

// GetDiskFreeSpaceExW is not exported by the syscall package, so it is resolved from kernel32
// directly. Loading lazily keeps this file dependency-free: the project vendors its Go dependencies,
// and pulling in golang.org/x/sys for one call would be a new module for no gain.
var (
	kernel32            = syscall.NewLazyDLL("kernel32.dll")
	getDiskFreeSpaceExW = kernel32.NewProc("GetDiskFreeSpaceExW")
)

// freeBytes reports the free space on the volume containing dir.
func freeBytes(dir string) (int64, bool) {
	p, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return 0, false
	}
	var freeAvail, total, totalFree uint64
	r, _, _ := getDiskFreeSpaceExW.Call(
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&freeAvail)),
		uintptr(unsafe.Pointer(&total)),
		uintptr(unsafe.Pointer(&totalFree)),
	)
	if r == 0 {
		return 0, false
	}
	return int64(freeAvail), true
}
