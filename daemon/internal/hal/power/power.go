// Package power restarts and stops the device, confirms an updated slot and
// installs update bundles. The daemon runs without privileges: it asks by writing a flag file
// that a systemd path unit (nexiq-reboot.path, nexiq-poweroff.path,
// nexiq-confirm.path, nexiq-install.path) watches and acts on as root.
package power

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/nexiq/signage/daemon/internal/fsutil"
	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/daemon/internal/slot"
)

// Flags is hal.Power over flag files in Dir (/run/nexiq).
type Flags struct {
	Dir string
	// Poll is how often Install looks for the answer (1 s).
	Poll time.Duration
}

var (
	_ hal.Power   = Flags{}
	_ hal.Updater = Flags{}
)

// Reboot implements hal.Power.
func (f Flags) Reboot() error { return f.flag("reboot") }

// BootRecovery asks the root recovery service to set the boot flag and reboot.
func (f Flags) BootRecovery() error { return f.flag("boot-recovery") }

func (f Flags) BootFactoryReset() error { return f.flag("factory-reset") }

// Poweroff implements hal.Power.
func (f Flags) Poweroff() error { return f.flag("poweroff") }

// Confirm implements hal.Updater: nexiq-confirm.service marks the booted
// slot good (nexiqd system confirm).
func (f Flags) Confirm() error { return f.flag("confirm") }

// Install implements hal.Updater: it asks nexiq-install.service to install
// the bundle (nexiqd system install) and waits for its answer.
func (f Flags) Install(ctx context.Context, bundle string) error {
	idRaw := make([]byte, 8)
	_, _ = rand.Read(idRaw)
	req := slot.InstallRequest{ID: hex.EncodeToString(idRaw), Bundle: bundle}
	raw, err := json.Marshal(req)
	if err != nil {
		return err
	}
	status := filepath.Join(f.Dir, "install-status.json")
	_ = os.Remove(status)
	if err := fsutil.WriteFileAtomic(filepath.Join(f.Dir, "install"), raw, 0o600); err != nil {
		return err
	}
	poll := f.Poll
	if poll <= 0 {
		poll = time.Second
	}
	t := time.NewTicker(poll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
		b, err := os.ReadFile(status) //nolint:gosec // G304: a fixed name in the run directory
		if err != nil {
			continue
		}
		var st slot.InstallStatus
		if json.Unmarshal(b, &st) != nil || st.ID != req.ID {
			continue
		}
		switch st.State {
		case slot.InstallDone:
			return nil
		case slot.InstallFailed:
			return errors.New(st.Error)
		}
	}
}

func (f Flags) flag(name string) error {
	return fsutil.WriteFileAtomic(filepath.Join(f.Dir, name), []byte("1"), 0o600)
}
