package slot

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestPostInstallPutsTheRootfsSlotOnTrial(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "ota")}
	now := time.Date(2026, 9, 27, 10, 0, 0, 0, time.UTC)
	got, err := PostInstall(env(map[string]string{
		// The bootloader slot is installed too, and comes first.
		"RAUC_TARGET_SLOTS":    "1 3",
		"RAUC_SLOT_CLASS_1":    "bootloader",
		"RAUC_SLOT_CLASS_3":    "rootfs",
		"RAUC_SLOT_BOOTNAME_3": "B",
		"RAUC_MF_VERSION":      "1.4.0",
	}), s, now)
	if err != nil {
		t.Fatal(err)
	}
	want := Trial{Slot: "B", Version: "1.4.0", InstalledAt: now}
	if *got != want {
		t.Fatalf("trial = %+v, want %+v", *got, want)
	}
	read, err := s.Trial()
	if err != nil || read == nil || *read != want {
		t.Fatalf("stored trial = %+v, %v", read, err)
	}
}

func TestPostInstallOfABootOnlyBundleStartsNoTrial(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	_, err := PostInstall(env(map[string]string{
		"RAUC_TARGET_SLOTS": "1",
		"RAUC_SLOT_CLASS_1": "bootloader",
	}), s, time.Now())
	if !errors.Is(err, ErrNoRootfsTarget) {
		t.Fatalf("err = %v", err)
	}
	if tr, _ := s.Trial(); tr != nil {
		t.Fatalf("trial = %+v", tr)
	}
}

func TestPostInstallNeedsABootname(t *testing.T) {
	_, err := PostInstall(env(map[string]string{
		"RAUC_TARGET_SLOTS": "2",
		"RAUC_SLOT_CLASS_2": "rootfs",
	}), Store{Dir: t.TempDir()}, time.Now())
	if err == nil {
		t.Fatal("a rootfs target without a bootname was accepted")
	}
}

func TestStoreRoundTripsAndClears(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	if tr, err := s.Trial(); tr != nil || err != nil {
		t.Fatalf("empty store: %+v %v", tr, err)
	}
	if r, err := s.Result(); r != nil || err != nil {
		t.Fatalf("empty store: %+v %v", r, err)
	}
	if err := s.SetTrial(Trial{Slot: "A", Version: "2"}); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearTrial(); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearTrial(); err != nil {
		t.Fatalf("clearing twice: %v", err)
	}
	if tr, _ := s.Trial(); tr != nil {
		t.Fatalf("cleared trial = %+v", tr)
	}
	r := Result{Version: "2", Slot: "A", Outcome: Succeeded, At: time.Unix(10, 0).UTC()}
	if err := s.SetResult(r); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Result(); got == nil || *got != r {
		t.Fatalf("result = %+v", got)
	}
}

func TestACorruptStateFileIsAnError(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "trial.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (Store{Dir: dir}).Trial(); err == nil {
		t.Fatal("a corrupt trial read as no trial")
	}
}

func TestBooted(t *testing.T) {
	for cmdline, want := range map[string]string{
		"root=PARTUUID=0e5f1c2a-02 rootfstype=squashfs ro rauc.slot=A quiet": "A",
		"root=PARTUUID=0e5f1c2a-03 ro rauc.slot=B\n":                         "B",
		"console=ttyAMA0 rauc.external nexiq.recovery=1":                     Recovery,
		"root=/dev/vda console=ttyAMA0 rw":                                   "",
	} {
		if got := Booted(cmdline); got != want {
			t.Errorf("Booted(%q) = %q, want %q", cmdline, got, want)
		}
	}
}

func TestPostInstallReadsTheVersionFromTheBundle(t *testing.T) {
	// RAUC 1.15 gives system handlers no RAUC_MF_VERSION (only bundle hooks
	// get it), so on a Pi 3 the trial had version "" and nexiqd never matched
	// the confirmed update to its offer: it reported new_slot_not_booted.
	mount := t.TempDir()
	manifest := "[update]\ncompatible=nexiq-signage-rpi3_64\nversion=0.0.5\n\n[bundle]\nformat=verity\n\n[image.rootfs]\nfilename=rootfs.squashfs\n"
	if err := os.WriteFile(filepath.Join(mount, "manifest.raucm"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"RAUC_TARGET_SLOTS": "1", "RAUC_SLOT_CLASS_1": "rootfs", "RAUC_SLOT_BOOTNAME_1": "B",
		"RAUC_BUNDLE_MOUNT_POINT": mount,
	}
	s := Store{Dir: t.TempDir()}
	tr, err := PostInstall(func(k string) string { return env[k] }, s, time.Now())
	if err != nil || tr.Slot != "B" || tr.Version != "0.0.5" {
		t.Fatalf("trial %+v, %v", tr, err)
	}
	// RAUC_MF_VERSION, where a RAUC gives it, still wins.
	env["RAUC_MF_VERSION"] = "0.0.6"
	if tr, _ := PostInstall(func(k string) string { return env[k] }, s, time.Now()); tr.Version != "0.0.6" {
		t.Fatalf("with RAUC_MF_VERSION: %+v", tr)
	}
}
