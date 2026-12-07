//go:build windows

package web

import (
	"syscall"
	"unsafe"
)

// diskSpaceOf 读取指定路径所在卷的总容量与剩余容量（Windows 走 GetDiskFreeSpaceExW）。
func diskSpaceOf(dir string) (total uint64, free uint64, ok bool) {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	proc := kernel32.NewProc("GetDiskFreeSpaceExW")
	pointer, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0, false
	}
	var freeToCaller, totalBytes, totalFree uint64
	result, _, _ := proc.Call(
		uintptr(unsafe.Pointer(pointer)),
		uintptr(unsafe.Pointer(&freeToCaller)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFree)),
	)
	if result == 0 {
		return 0, 0, false
	}
	return totalBytes, totalFree, true
}
