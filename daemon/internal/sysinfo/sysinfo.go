// Package sysinfo reads the device's health for telemetry from /proc, /sys
// and the file system. Every reader degrades to zero values on a machine
// that lacks the file (a laptop, a container), never to an error.
package sysinfo

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/nexiq/signage/protocol/devicewire"
)

// Reader reads from Root ("/" on a device; a fixture tree in tests).
type Reader struct {
	Root string

	mu             sync.Mutex
	lastIdle, last uint64
}

func (r *Reader) read(path string) string {
	b, err := os.ReadFile(filepath.Join(r.Root, path)) //nolint:gosec // G304: fixed system paths
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Uptime is the seconds since boot.
func (r *Reader) Uptime() int64 {
	f := strings.Fields(r.read("proc/uptime"))
	if len(f) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	return int64(v)
}

// Memory is the memory in use and in all, in MB.
func (r *Reader) Memory() (used, total int64) {
	var avail int64
	for _, line := range strings.Split(r.read("proc/meminfo"), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		kb, _ := strconv.ParseInt(f[1], 10, 64)
		switch f[0] {
		case "MemTotal:":
			total = kb / 1024
		case "MemAvailable:":
			avail = kb / 1024
		}
	}
	return max(total-avail, 0), total
}

// CPU is the percentage of CPU time busy since the last call (0 the first
// time).
func (r *Reader) CPU() float64 {
	f := strings.Fields(strings.SplitN(r.read("proc/stat"), "\n", 2)[0])
	if len(f) < 5 || f[0] != "cpu" {
		return 0
	}
	var total, idle uint64
	for i, v := range f[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		total += n
		if i == 3 || i == 4 { // idle, iowait
			idle += n
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	dt, di := total-r.last, idle-r.lastIdle
	first := r.last == 0
	r.last, r.lastIdle = total, idle
	if first || dt == 0 || di > dt {
		return 0
	}
	return float64(dt-di) * 100 / float64(dt)
}

// Temperature is the SoC temperature in °C (0 when unknown).
func (r *Reader) Temperature() float64 {
	v, err := strconv.ParseFloat(r.read("sys/class/thermal/thermal_zone0/temp"), 64)
	if err != nil {
		return 0
	}
	return v / 1000
}

// throttledBits is the Pi firmware's get_throttled word. The low nibble is
// what is happening now; the high bits only record that it happened.
func (r *Reader) throttledBits() (uint64, bool) {
	v, err := strconv.ParseUint(strings.TrimPrefix(r.read("sys/devices/platform/soc/soc:firmware/get_throttled"), "0x"), 16, 64)
	return v, err == nil
}

// Throttled reports whether the Raspberry Pi firmware is throttling now
// (under-voltage, frequency cap or thermal limit).
func (r *Reader) Throttled() bool {
	v, ok := r.throttledBits()
	return ok && v&0xf != 0
}

// UnderVoltage reports whether the supply is below the firmware's limit now.
// The sticky "it happened" bit is not enough: the warning has to go away
// once the voltage recovers.
func (r *Reader) UnderVoltage() bool {
	v, ok := r.throttledBits()
	return ok && v&0x1 != 0
}

// NTPSynced reports whether systemd-timesyncd has synchronized the clock.
func (r *Reader) NTPSynced() bool {
	_, err := os.Stat(filepath.Join(r.Root, "run/systemd/timesync/synchronized"))
	return err == nil
}

// Storage is the free and total space of the file system holding dir.
func Storage(dir string) *devicewire.StorageStatus {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return nil
	}
	bs := int64(st.Bsize) //nolint:unconvert // int64 on linux/amd64, int32 elsewhere
	return &devicewire.StorageStatus{
		FreeMB:  int64(st.Bavail) * bs >> 20, //nolint:gosec // G115: block counts fit
		TotalMB: int64(st.Blocks) * bs >> 20, //nolint:gosec // G115: as above
	}
}

// Metrics samples everything the metrics message carries.
func (r *Reader) Metrics() devicewire.Metrics {
	used, total := r.Memory()
	return devicewire.Metrics{
		CPUPct: r.CPU(), TempC: r.Temperature(), Throttled: r.Throttled(),
		MemUsedMB: used, MemTotalMB: total, UptimeS: r.Uptime(),
	}
}

// BootID is the kernel's id for this boot, which the cloud uses to tell a
// restart from a second unit presenting the same key.
func (r *Reader) BootID() string {
	return r.read("proc/sys/kernel/random/boot_id")
}

// HardwareDecoders are the video codecs this board decodes in hardware, from
// the V4L2 devices its kernel registered: "h264" (bcm2835-codec, Pi 3 to 4)
// and "hevc" (rpi-hevc-dec, Pi 4 and 5).
func (r *Reader) HardwareDecoders() []string {
	dirs, err := filepath.Glob(filepath.Join(r.Root, "sys/class/video4linux/video*"))
	if err != nil {
		return nil
	}
	var out []string
	add := func(c string) {
		for _, have := range out {
			if have == c {
				return
			}
		}
		out = append(out, c)
	}
	for _, d := range dirs {
		name := r.read(filepath.Join(strings.TrimPrefix(d, filepath.Clean(r.Root)), "name"))
		switch {
		case name == "bcm2835-codec-decode":
			add("h264")
		case strings.Contains(name, "hevc"):
			add("hevc")
		}
	}
	return out
}
