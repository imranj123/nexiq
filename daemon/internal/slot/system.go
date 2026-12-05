package slot

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DefaultDeadline is how long a slot on trial has to confirm before the
// system reboots it, spending one of its boot attempts.
const DefaultDeadline = 15 * time.Minute

// deadlineFile overrides DefaultDeadline, in seconds: root-only (the state
// directory is), for tests and slow bring-up.
const deadlineFile = "confirm-deadline"

// Deadline returns how long a trial may run before a reboot.
func (s Store) Deadline() time.Duration {
	b, err := os.ReadFile(filepath.Join(s.Dir, deadlineFile)) //nolint:gosec // G304: a fixed name in the state directory
	if err != nil {
		return DefaultDeadline
	}
	secs, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || secs < 60 {
		return DefaultDeadline
	}
	return time.Duration(secs) * time.Second
}

// Runner runs a system command (rauc, systemctl). Tests fake it.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) error
}

// Exec is Runner on the real system.
type Exec struct{}

// Run implements Runner.
func (Exec) Run(ctx context.Context, name string, args ...string) error {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput() //nolint:gosec // G204: fixed commands (rauc, systemctl) from this package
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// System is the root side of the A/B health gate, run by the device's
// systemd units as nexiqd subcommands:
//
//	nexiq-ota-boot.service        Boot, early on every boot
//	nexiq-confirm.path/.service   Confirm, when nexiqd raises the confirm flag
//	nexiq-trial-deadline.timer    Deadline, every minute
//
// nexiqd itself runs without privileges and only ever asks.
type System struct {
	Store  Store
	Run    Runner
	Booted string // slot.Booted of this boot
	// ConfirmFlag is the file nexiqd writes to ask for Confirm
	// (/run/nexiq/confirm); Confirm removes it once done.
	ConfirmFlag string
	// RaiseFloor, when set, raises the rollback floor to this system's
	// security epoch once the slot is good (ADR 0027): the secure element's
	// counter, which never goes down. Nil on boards without one.
	RaiseFloor func(ctx context.Context) error
	Now        func() time.Time
	Log        *slog.Logger
}

func (s System) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s System) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

func (s System) markGood(ctx context.Context) error {
	return s.Run.Run(ctx, "rauc", "status", "mark-good")
}

// Boot settles the update state at boot:
//
//   - no update on trial: this slot booted, so it is good (U-Boot gets its
//     attempts back). A slot already in service never falls back because,
//     say, its display is unplugged: only a fresh install has to prove more.
//   - the slot on trial booted: it must now confirm (Confirm) before
//     Deadline; nothing is marked yet.
//   - another slot on trial, and this one booted: U-Boot gave up on it. That
//     is a rollback; it is recorded, and this slot, the old one, is good.
func (s System) Boot(ctx context.Context) error {
	if s.Booted == "" || s.Booted == Recovery {
		s.log().Info("not booted from an A/B slot; nothing to settle", "booted", s.Booted)
		return nil
	}
	t, err := s.Store.Trial()
	if err != nil {
		return err
	}
	switch {
	case t != nil && t.Slot == s.Booted:
		s.log().Info("the updated slot is on trial: it confirms once healthy", "slot", t.Slot, "version", t.Version)
		return nil
	case t != nil:
		s.log().Warn("the updated slot never confirmed: rolled back", "slot", t.Slot, "version", t.Version, "booted", s.Booted)
		if err := s.Store.SetResult(Result{Version: t.Version, Slot: t.Slot, Outcome: RolledBack, At: s.now().UTC()}); err != nil {
			return err
		}
		if err := s.Store.ClearTrial(); err != nil {
			return err
		}
	}
	return s.markGood(ctx)
}

// Confirm marks the booted slot good once nexiqd has seen it healthy, and
// records a trial it ends as succeeded.
func (s System) Confirm(ctx context.Context) error {
	if s.Booted == "" || s.Booted == Recovery {
		return s.clearFlag()
	}
	t, err := s.Store.Trial()
	if err != nil {
		return err
	}
	if t != nil && t.Slot != s.Booted {
		// Boot settles that one; nothing to confirm here.
		return s.clearFlag()
	}
	if err := s.markGood(ctx); err != nil {
		return err
	}
	if t != nil {
		s.log().Info("the updated slot confirmed", "slot", t.Slot, "version", t.Version)
		if err := s.Store.SetResult(Result{Version: t.Version, Slot: t.Slot, Outcome: Succeeded, At: s.now().UTC()}); err != nil {
			return err
		}
		if err := s.Store.ClearTrial(); err != nil {
			return err
		}
	}
	// Only now, with the slot proven, may the floor rise. A failure is
	// logged and tried again on the next confirm: it must never undo one.
	if s.RaiseFloor != nil {
		if err := s.RaiseFloor(ctx); err != nil {
			s.log().Warn("raising the rollback floor", "err", err)
		}
	}
	return s.clearFlag()
}

func (s System) clearFlag() error {
	if s.ConfirmFlag == "" {
		return nil
	}
	err := os.Remove(s.ConfirmFlag)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Deadline reboots a slot still on trial after the store's deadline (by
// uptime). The reboot spends one of its boot attempts; after the last,
// U-Boot boots the old slot and Boot records the rollback. It reports
// whether it rebooted.
func (s System) Deadline(ctx context.Context, uptime time.Duration) (bool, error) {
	if s.Booted == "" || s.Booted == Recovery {
		return false, nil
	}
	t, err := s.Store.Trial()
	if err != nil || t == nil || t.Slot != s.Booted {
		return false, err
	}
	limit := s.Store.Deadline()
	if uptime < limit {
		return false, nil
	}
	s.log().Warn("the updated slot did not confirm in time: rebooting", "slot", t.Slot, "version", t.Version, "after", limit)
	return true, s.Run.Run(ctx, "systemctl", "reboot")
}

// BootRecovery does not consume slot attempts or change their order. The flag
// is cleared only after a successful signed repair in the recovery installer.
func (s System) BootRecovery(ctx context.Context) error {
	if err := s.Run.Run(ctx, "fw_setenv", "NEXIQ_RECOVERY", "1"); err != nil {
		return err
	}
	return s.Run.Run(ctx, "systemctl", "reboot")
}

// BootFactoryReset records intent to ask on the physical console. Recovery
// still requires the operator to type the destructive confirmation.
func (s System) BootFactoryReset(ctx context.Context) error {
	if s.Booted != "A" && s.Booted != "B" {
		return errors.New("factory reset requires a normal boot")
	}
	trial, err := s.Store.Trial()
	if err != nil {
		return err
	}
	if trial != nil {
		return errors.New("finish confirming the update before resetting")
	}
	f, err := os.CreateTemp("", "nexiq-factory-reset-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString("NEXIQ_RECOVERY 1\nNEXIQ_FACTORY_RESET 1\n")
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := s.Run.Run(ctx, "fw_setenv", "-s", f.Name()); err != nil {
		return err
	}
	return s.Run.Run(ctx, "systemctl", "reboot")
}
