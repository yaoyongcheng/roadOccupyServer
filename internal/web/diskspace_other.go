//go:build !windows

package web

import "syscall"

// diskSpaceOf 非 Windows 平台走 statfs，字段换算为字节。
func diskSpaceOf(dir string) (total uint64, free uint64, ok bool) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); err != nil {
		return 0, 0, false
	}
	blockSize := uint64(stat.Bsize)
	return stat.Blocks * blockSize, stat.Bavail * blockSize, true
}
