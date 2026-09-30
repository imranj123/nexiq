package sysinfo

import (
	"os"
	"path/filepath"
	"strings"
)

// Model is the board, as its device tree names it ("Raspberry Pi 3 Model B
// Plus Rev 1.3"); "" off a device-tree board.
func (r *Reader) Model() string { return ModelFrom(filepath.Join(r.Root, "proc/device-tree/model")) }

// ModelFrom reads a device-tree model file, which ends in a NUL.
func ModelFrom(file string) string {
	b, err := os.ReadFile(file) //nolint:gosec // G304: a fixed /proc path, or a test's
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.TrimRight(string(b), "\x00"))
}

// MAC is a network interface's hardware address; "" if it has none.
func (r *Reader) MAC(iface string) string {
	return MACFrom(filepath.Join(r.Root, "sys/class/net"), iface)
}

// MACFrom reads dir/iface/address; iface must be a plain name.
func MACFrom(dir, iface string) string {
	if iface == "" || iface != filepath.Base(iface) || strings.HasPrefix(iface, ".") {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(dir, iface, "address")) //nolint:gosec // G304: a plain interface name under /sys/class/net
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
