// Package slot holds the appliance's A/B update state: which slot the
// bootloader booted, whether that slot is still on trial after an install,
// and how the last update ended.
//
// The state lives in files under /data/nexiq/ota, written by root (RAUC's
// post-install handler and the boot and confirm services, which all run
// nexiqd subcommands) and read by nexiqd itself, which reports it to the
// cloud. The bootloader's own state (BOOT_ORDER, BOOT_<slot>_LEFT) stays with
// U-Boot and RAUC; see os/buildroot/board/nexiq/common/boot.cmd.
package slot

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nexiq/signage/daemon/internal/fsutil"
)

// DefaultDir is where the update state lives on the appliance.
const DefaultDir = "/data/nexiq/ota"

// Recovery is the name the booted "slot" has when the bootloader ran out of
// slots and started the recovery system.
const Recovery = "recovery"

// Outcomes of an update.
const (
	Succeeded  = "succeeded"
	RolledBack = "rolled_back"
)

// Trial is a freshly installed slot that has not yet proven itself: until it
// is confirmed, a failed boot counts against it and U-Boot falls back.
type Trial struct {
	Slot        string    `json:"slot"`
	Version     string    `json:"version"`
	InstalledAt time.Time `json:"installed_at"`
}

// Result is how the last update ended.
type Result struct {
	Version string    `json:"version"`
	Slot    string    `json:"slot"`
	Outcome string    `json:"outcome"`
	At      time.Time `json:"at"`
}

// Store reads and writes the state files in Dir.
type Store struct{ Dir string }

const (
	trialFile  = "trial.json"
	resultFile = "result.json"
)

// Trial returns the slot on trial, or nil when there is none.
func (s Store) Trial() (*Trial, error) {
	var t Trial
	ok, err := s.read(trialFile, &t)
	if !ok {
		return nil, err
	}
	return &t, nil
}

// SetTrial records a slot as on trial.
func (s Store) SetTrial(t Trial) error { return s.write(trialFile, t) }

// ClearTrial ends a trial.
func (s Store) ClearTrial() error {
	err := os.Remove(filepath.Join(s.Dir, trialFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Result returns how the last update ended, or nil before any.
func (s Store) Result() (*Result, error) {
	var r Result
	ok, err := s.read(resultFile, &r)
	if !ok {
		return nil, err
	}
	return &r, nil
}

// SetResult records how an update ended.
func (s Store) SetResult(r Result) error { return s.write(resultFile, r) }

// read decodes name into v. ok is false when the file doesn't exist; a file
// that exists but can't be read or decoded is an error, never "no state".
func (s Store) read(name string, v any) (ok bool, err error) {
	b, err := os.ReadFile(filepath.Join(s.Dir, name)) //nolint:gosec // G304: a fixed file name in the configured state directory
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return false, fmt.Errorf("slot: %s: %w", name, err)
	}
	return true, nil
}

func (s Store) write(name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	// Root writes the state and nexiqd, which is not root, reads it: the
	// directory is world-readable, as tmpfiles creates it on the unit.
	if err := os.MkdirAll(s.Dir, 0o755); err != nil { //nolint:gosec // G301: see above
		return err
	}
	return fsutil.WriteFileAtomic(filepath.Join(s.Dir, name), b, 0o644)
}

// Booted reads the slot the bootloader booted from the kernel command line:
// rauc.slot=A or B from boot.cmd, or Recovery when the recovery system runs
// (nexiq.recovery=1). It is "" when neither is there (a development board
// booted some other way).
func Booted(cmdline string) string {
	slot := ""
	for _, f := range strings.Fields(cmdline) {
		switch {
		case f == "nexiq.recovery=1":
			return Recovery
		case strings.HasPrefix(f, "rauc.slot="):
			slot = strings.TrimPrefix(f, "rauc.slot=")
		}
	}
	return slot
}

// BootedFromProc reads Booted from /proc/cmdline.
func BootedFromProc() string {
	b, err := os.ReadFile("/proc/cmdline")
	if err != nil {
		return ""
	}
	return Booted(string(b))
}

// ErrNoRootfsTarget means an install wrote no root filesystem slot (a
// bundle with only a boot image): nothing is on trial.
var ErrNoRootfsTarget = errors.New("slot: the install targeted no rootfs slot")

// PostInstall records the rootfs slot RAUC just installed as on trial, from
// the environment RAUC gives its post-install handler (RAUC_TARGET_SLOTS,
// RAUC_SLOT_CLASS_<n>, RAUC_SLOT_BOOTNAME_<n>) and the bundle's version.
func PostInstall(getenv func(string) string, s Store, now time.Time) (*Trial, error) {
	for _, n := range strings.Fields(getenv("RAUC_TARGET_SLOTS")) {
		if getenv("RAUC_SLOT_CLASS_"+n) != "rootfs" {
			continue
		}
		name := getenv("RAUC_SLOT_BOOTNAME_" + n)
		if name == "" {
			return nil, fmt.Errorf("slot: rootfs target %s has no bootname", n)
		}
		t := Trial{Slot: name, Version: bundleVersion(getenv), InstalledAt: now.UTC()}
		if err := s.SetTrial(t); err != nil {
			return nil, err
		}
		return &t, nil
	}
	return nil, ErrNoRootfsTarget
}

// bundleVersion is the installed bundle's version: RAUC_MF_VERSION where RAUC
// gives it, else the [update] version in the bundle's manifest. RAUC 1.15 sets
// RAUC_MF_VERSION for bundle hooks only; a system handler gets the bundle's
// mount point (RAUC_BUNDLE_MOUNT_POINT) instead.
func bundleVersion(getenv func(string) string) string {
	if v := getenv("RAUC_MF_VERSION"); v != "" {
		return v
	}
	mount := getenv("RAUC_BUNDLE_MOUNT_POINT")
	if mount == "" {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(mount, "manifest.raucm")) //nolint:gosec // G304: the mount point RAUC hands its root handler
	if err != nil {
		return ""
	}
	section := ""
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && section == "[update]" && strings.TrimSpace(k) == "version" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
