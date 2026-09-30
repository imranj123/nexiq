package obs

import (
	"io/fs"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
)

// MemoryLimitRatio is the share of the container's memory limit given to the
// Go heap; the rest covers stacks, buffers and runtime overhead.
const MemoryLimitRatio = 0.9

// SetMemoryLimit sets the Go runtime's soft memory limit to MemoryLimitRatio
// of the container's memory limit, so the collector works harder as the heap
// nears it instead of the kernel killing the process. An explicit GOMEMLIMIT
// wins. It returns the limit in bytes, or 0 when none was set.
//
// GOMAXPROCS needs no such help: since Go 1.25 the runtime follows the
// container's CPU limit by itself.
func SetMemoryLimit() int64 {
	if os.Getenv("GOMEMLIMIT") != "" {
		return 0
	}
	limit, ok := containerMemoryLimit(os.DirFS("/"))
	if !ok {
		return 0
	}
	n := int64(float64(limit) * MemoryLimitRatio)
	debug.SetMemoryLimit(n)
	return n
}

// containerMemoryLimit reads the memory limit of this process's cgroup:
// memory.max under cgroup v2, memory.limit_in_bytes under v1.
func containerMemoryLimit(root fs.FS) (int64, bool) {
	if b, err := fs.ReadFile(root, "sys/fs/cgroup/memory.max"); err == nil {
		return parseLimit(string(b))
	}
	if b, err := fs.ReadFile(root, "sys/fs/cgroup/memory/memory.limit_in_bytes"); err == nil {
		return parseLimit(string(b))
	}
	return 0, false
}

// parseLimit reads a cgroup memory limit. v2 writes "max" for no limit; v1
// writes a number near 2^63, rounded down to a page.
func parseLimit(s string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n <= 0 || n >= 1<<62 {
		return 0, false
	}
	return n, true
}
