package sysinfo

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheBoardModelAndMACAreRead(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "model")
	// The device tree ends it with a NUL.
	if err := os.WriteFile(model, []byte("Raspberry Pi 3 Model B Plus Rev 1.3\x00"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ModelFrom(model); got != "Raspberry Pi 3 Model B Plus Rev 1.3" {
		t.Fatalf("model %q", got)
	}
	if got := ModelFrom(filepath.Join(dir, "missing")); got != "" {
		t.Fatalf("no device tree: %q", got)
	}
	net := filepath.Join(dir, "net", "wlan0")
	if err := os.MkdirAll(net, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(net, "address"), []byte("b8:27:eb:23:1c:74\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := MACFrom(filepath.Join(dir, "net"), "wlan0"); got != "b8:27:eb:23:1c:74" {
		t.Fatalf("mac %q", got)
	}
	if got := MACFrom(filepath.Join(dir, "net"), "../../etc"); got != "" {
		t.Fatalf("an interface name that isn't one: %q", got)
	}
}
