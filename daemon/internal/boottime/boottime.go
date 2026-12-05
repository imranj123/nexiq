// Package boottime says where a boot's time went, from power-on to the
// first frame of content: systemd's own monotonic timestamps (the kernel,
// userspace, nexiqd and the shell's start) and the marks the shell writes
// in its runtime directory (its first frame, its first frame of content).
// What happens before the kernel (the Pi's firmware and U-Boot) is not on
// any clock the system can read: time it with a stopwatch
// (os/tests/hardware-checklist.md).
package boottime

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Report is a boot's stages; zero when a stage wasn't reached or recorded.
type Report struct {
	// Kernel is the kernel start to systemd (and the initramfs, if any).
	Kernel time.Duration `json:"kernel_ms"`
	// ToShell is systemd's start to the shell's.
	ToShell time.Duration `json:"to_shell_ms"`
	// FirstFrame is the shell's start to its first frame on the panel.
	FirstFrame time.Duration `json:"first_frame_ms"`
	// ToContent is the first frame to the first frame of content.
	ToContent time.Duration `json:"to_content_ms"`
	// NexiqdReady is the kernel start to nexiqd being up.
	NexiqdReady time.Duration `json:"nexiqd_ready_ms"`
	// Total is the kernel start to the first frame of content.
	Total time.Duration `json:"total_ms"`
}

// Show reads systemd properties (systemctl show -p A,B unit), as KEY=value lines.
type Show func(unit string, props ...string) (string, error)

// Collect builds the report from systemd and the shell's marks in dir.
func Collect(show Show, dir string) (Report, error) {
	manager, err := props(show, "", "UserspaceTimestampMonotonic")
	if err != nil {
		return Report{}, err
	}
	shell, err := props(show, "nexiq-shell.service", "ExecMainStartTimestampMonotonic")
	if err != nil {
		return Report{}, err
	}
	nexiqd, err := props(show, "nexiqd.service", "ActiveEnterTimestampMonotonic")
	if err != nil {
		return Report{}, err
	}
	userspace := manager["UserspaceTimestampMonotonic"]
	shellStart := shell["ExecMainStartTimestampMonotonic"]
	frame := mark(dir, "first-frame")
	content := mark(dir, "first-content")
	r := Report{
		Kernel:      us(userspace),
		ToShell:     between(userspace, shellStart),
		FirstFrame:  between(shellStart, frame),
		ToContent:   between(frame, content),
		NexiqdReady: us(nexiqd["ActiveEnterTimestampMonotonic"]),
		Total:       us(content),
	}
	return r, nil
}

func props(show Show, unit string, names ...string) (map[string]uint64, error) {
	out, err := show(unit, names...)
	if err != nil {
		return nil, err
	}
	values := map[string]uint64{}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		if n, err := strconv.ParseUint(strings.TrimSpace(v), 10, 64); err == nil {
			values[k] = n
		}
	}
	return values, nil
}

func mark(dir, name string) uint64 {
	b, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // G304: fixed names in the shell's runtime directory
	if err != nil {
		return 0
	}
	n, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// us is microseconds as a duration; anything past a year is not a boot.
func us(v uint64) time.Duration {
	if v > uint64(365*24*time.Hour/time.Microsecond) {
		return 0
	}
	return time.Duration(v) * time.Microsecond //nolint:gosec // G115: bounded to a year above
}

// between is to−from, or zero when either is missing or out of order.
func between(from, to uint64) time.Duration {
	if from == 0 || to == 0 || to < from {
		return 0
	}
	return us(to - from)
}

// Text is the report for a person, against a budget for the whole boot
// (the stopwatch adds what comes before the kernel).
func (r Report) Text(budget time.Duration) string {
	var b strings.Builder
	row := func(name string, d time.Duration) {
		if d == 0 {
			fmt.Fprintf(&b, "%-34s %s\n", name, "—")
			return
		}
		fmt.Fprintf(&b, "%-34s %6.2f s\n", name, d.Seconds())
	}
	fmt.Fprintf(&b, "%-34s %s\n", "firmware and U-Boot", "not on a clock: use a stopwatch")
	row("kernel (and initramfs)", r.Kernel)
	row("systemd to the shell", r.ToShell)
	row("the shell to its first frame", r.FirstFrame)
	row("first frame to content", r.ToContent)
	row("kernel start to nexiqd up", r.NexiqdReady)
	row("kernel start to content", r.Total)
	switch {
	case r.Total == 0:
		b.WriteString("\nNo content shown yet this boot (unclaimed, set up, or still starting).\n")
	case r.Total <= budget:
		fmt.Fprintf(&b, "\nWithin the %.0f s budget from the kernel; add the stopwatch's time before it.\n", budget.Seconds())
	default:
		fmt.Fprintf(&b, "\nOver the %.0f s budget by %.2f s, before counting firmware and U-Boot.\n",
			budget.Seconds(), (r.Total - budget).Seconds())
	}
	return b.String()
}
