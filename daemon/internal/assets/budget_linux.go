package assets

import "syscall"

// DefaultBudget is what unpinned files may take when nothing else is set:
// 70% of the space the data partition had free at start, plus what the
// cache already holds (it counts as used).
func DefaultBudget(dir string) int64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0
	}
	free := int64(st.Bavail) * st.Bsize //nolint:gosec // G115: a filesystem's size fits
	return free*7/10 + usage(dir)
}
