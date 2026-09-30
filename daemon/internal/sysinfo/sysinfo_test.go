package sysinfo

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, root, path, body string) {
	t.Helper()
	p := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReader(t *testing.T) {
	root := t.TempDir()
	write(t, root, "proc/uptime", "3600.52 7000.00\n")
	write(t, root, "proc/meminfo", "MemTotal:        3884000 kB\nMemFree:  100 kB\nMemAvailable:    2860000 kB\n")
	write(t, root, "proc/stat", "cpu  100 0 100 700 100 0 0 0 0 0\ncpu0 1 2 3\n")
	write(t, root, "sys/class/thermal/thermal_zone0/temp", "51234\n")
	write(t, root, "sys/devices/platform/soc/soc:firmware/get_throttled", "0x50005\n")
	write(t, root, "run/systemd/timesync/synchronized", "")
	write(t, root, "proc/sys/kernel/random/boot_id", "6b7f\n")
	r := &Reader{Root: root}
	if r.CPU() != 0 {
		t.Fatal("the first CPU sample has nothing to compare with")
	}
	write(t, root, "proc/stat", "cpu  200 0 200 800 100 0 0 0 0 0\n")
	m := r.Metrics()
	if m.CPUPct != 200.0/3 || m.UptimeS != 3600 || m.MemTotalMB != 3792 || m.MemUsedMB != 3792-2792 || m.TempC != 51.234 || !m.Throttled || !r.UnderVoltage() {
		t.Fatalf("metrics = %+v", m)
	}
	if !r.NTPSynced() || r.BootID() != "6b7f" {
		t.Fatal("ntp or boot id")
	}
	if s := Storage(root); s == nil || s.TotalMB <= 0 {
		t.Fatalf("storage = %+v", s)
	}
	if Storage(filepath.Join(root, "missing")) != nil {
		t.Fatal("storage of a missing dir")
	}

	empty := &Reader{Root: t.TempDir()}
	write(t, root, "sys/devices/platform/soc/soc:firmware/get_throttled", "0x50000\n")
	if r.UnderVoltage() || r.Throttled() {
		t.Fatal("a past under-voltage is not a low supply now")
	}
	if m := empty.Metrics(); m.UptimeS != 0 || m.MemTotalMB != 0 || m.TempC != 0 || m.Throttled || empty.UnderVoltage() || empty.NTPSynced() {
		t.Fatalf("an empty root = %+v", m)
	}
}

func TestHardwareDecoders(t *testing.T) {
	root := t.TempDir()
	for dev, name := range map[string]string{"video10": "bcm2835-codec-decode", "video11": "bcm2835-codec-encode", "video19": "rpi-hevc-dec"} {
		d := filepath.Join(root, "sys/class/video4linux", dev)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "name"), []byte(name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := (&Reader{Root: root}).HardwareDecoders()
	if len(got) != 2 || got[0] != "h264" || got[1] != "hevc" {
		t.Fatalf("decoders = %v", got)
	}
	if got := (&Reader{Root: t.TempDir()}).HardwareDecoders(); len(got) != 0 {
		t.Fatalf("no devices: %v", got)
	}
}
