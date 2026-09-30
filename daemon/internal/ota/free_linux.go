package ota

import (
	"path/filepath"
	"syscall"
)

// freeBytes is the free space where path lives, or -1 when unknown.
func freeBytes(path string) int64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(filepath.Dir(path), &st); err != nil {
		return -1
	}
	return int64(st.Bavail) * st.Bsize //nolint:gosec // G115: a filesystem's size fits
}
