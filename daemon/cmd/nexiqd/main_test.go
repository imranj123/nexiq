package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nexiq/signage/protocol/devicewire"
)

func TestIdentityCommand(t *testing.T) {
	t.Setenv("NEXIQ_DATA", t.TempDir())
	var out, errs bytes.Buffer
	if code := cli([]string{"identity", "--json"}, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	var got struct{ DeviceID, PublicKey string }
	if err := json.Unmarshal(out.Bytes(), &struct {
		DeviceID  *string `json:"device_id"`
		PublicKey *string `json:"public_key"`
	}{&got.DeviceID, &got.PublicKey}); err != nil {
		t.Fatal(err)
	}
	if !devicewire.ValidDeviceID(got.DeviceID) || got.PublicKey == "" {
		t.Fatalf("identity = %+v", got)
	}
	out.Reset()
	if cli([]string{"identity"}, &out, &errs) != 0 || !strings.Contains(out.String(), got.DeviceID) {
		t.Fatalf("the same key should print the same id: %s", out.String())
	}
	out.Reset()
	if cli([]string{"version"}, &out, &errs) != 0 || strings.TrimSpace(out.String()) != version {
		t.Fatal("version")
	}
	if cli([]string{"bogus"}, &out, &errs) != 2 {
		t.Fatal("usage")
	}
}

func TestRunNeedsACloud(t *testing.T) {
	t.Setenv("NEXIQ_CLOUD_URL", "")
	t.Setenv("NEXIQ_LOG_LEVEL", "nonsense")
	var out, errs bytes.Buffer
	if code := cli(nil, &out, &errs); code != 1 || !strings.Contains(errs.String(), "NEXIQ_CLOUD_URL") {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
}

func TestOSRelease(t *testing.T) {
	p := filepath.Join(t.TempDir(), "os-release")
	body := "NAME=\"NEXIQ OS\"\n# comment\nVERSION_ID=\"1.4.0\"\nNEXIQ_BOARD=rpi4_64\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	got := osRelease(p)
	if got["VERSION_ID"] != "1.4.0" || got["NEXIQ_BOARD"] != "rpi4_64" || got["NAME"] != "NEXIQ OS" {
		t.Fatalf("os-release = %v", got)
	}
	if len(osRelease(filepath.Join(t.TempDir(), "missing"))) != 0 {
		t.Fatal("missing file")
	}
}

func TestTheFloorIsRaisedOnlyWithASecureElementAndAnEpoch(t *testing.T) {
	if floorRaiser("software", "3") != nil || floorRaiser("", "3") != nil {
		t.Fatal("a board without the chip raises nothing")
	}
	if floorRaiser("secure-element", "") != nil {
		t.Fatal("an image without an epoch raises nothing")
	}
	if floorRaiser("secure-element", "3") == nil {
		t.Fatal("a board with the chip raises its floor")
	}
}

func TestRaucPostInstallPutsTheSlotOnTrial(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NEXIQ_OTA_DIR", dir)
	t.Setenv("RAUC_TARGET_SLOTS", "2")
	t.Setenv("RAUC_SLOT_CLASS_2", "rootfs")
	t.Setenv("RAUC_SLOT_BOOTNAME_2", "B")
	t.Setenv("RAUC_MF_VERSION", "1.5.0")
	var out, errs bytes.Buffer
	if code := cli([]string{"rauc", "post-install"}, &out, &errs); code != 0 {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	b, err := os.ReadFile(filepath.Join(dir, "trial.json"))
	if err != nil || !strings.Contains(string(b), `"slot":"B"`) || !strings.Contains(string(b), `"version":"1.5.0"`) {
		t.Fatalf("trial.json = %s, %v", b, err)
	}

	// A bundle with only the boot region puts nothing on trial.
	t.Setenv("NEXIQ_OTA_DIR", t.TempDir())
	t.Setenv("RAUC_SLOT_CLASS_2", "bootloader")
	if code := cli([]string{"rauc", "post-install"}, &out, &errs); code != 0 {
		t.Fatalf("boot-only: exit %d", code)
	}

	// Unwritable state fails the install rather than skipping the trial.
	t.Setenv("RAUC_SLOT_CLASS_2", "rootfs")
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NEXIQ_OTA_DIR", filepath.Join(blocker, "ota"))
	if code := cli([]string{"rauc", "post-install"}, &out, &errs); code != 1 {
		t.Fatalf("unwritable: exit %d", code)
	}
	if cli([]string{"rauc", "bogus"}, &out, &errs) != 2 {
		t.Fatal("rauc usage")
	}
}

func TestSystemCommands(t *testing.T) {
	// The test host did not boot from an A/B slot (no rauc.slot= on its
	// command line), so every step is a no-op that succeeds.
	t.Setenv("NEXIQ_OTA_DIR", t.TempDir())
	t.Setenv("NEXIQ_RUN_DIR", t.TempDir())
	var out, errs bytes.Buffer
	for _, step := range []string{"boot", "confirm", "deadline"} {
		if code := cli([]string{"system", step}, &out, &errs); code != 0 {
			t.Fatalf("system %s: exit %d: %s", step, code, errs.String())
		}
	}
	if cli([]string{"system"}, &out, &errs) != 2 || cli([]string{"system", "bogus"}, &out, &errs) != 2 {
		t.Fatal("system usage")
	}
}

func TestRecoveryNeedsACloud(t *testing.T) {
	t.Setenv("NEXIQ_CLOUD_URL", "")
	var out, errs bytes.Buffer
	if code := cli([]string{"recovery"}, &out, &errs); code != 1 || !strings.Contains(errs.String(), "NEXIQ_CLOUD_URL") {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
}

func TestRaucCompatible(t *testing.T) {
	p := filepath.Join(t.TempDir(), "system.conf")
	conf := "[system]\ncompatible=nexiq-signage-rpi4_64\nbootloader=uboot\n\n[keyring]\npath=/etc/rauc/keyring.pem\ncompatible=wrong\n"
	if err := os.WriteFile(p, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := raucCompatible(p); got != "nexiq-signage-rpi4_64" {
		t.Fatalf("compatible %q", got)
	}
	if got := raucCompatible(filepath.Join(t.TempDir(), "none")); got != "" {
		t.Fatalf("no RAUC: %q", got)
	}
}
