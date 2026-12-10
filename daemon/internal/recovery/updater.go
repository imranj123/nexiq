package recovery

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/nexiq/signage/daemon/internal/slot"
)

// SystemUpdater runs only in the root-owned recovery initramfs. RAUC remains
// the signature, compatibility, CRL and rollback-floor authority.
type SystemUpdater struct {
	Run           slot.Runner
	RunDir        string
	InstallBundle func(context.Context, string, func(int)) error
	Report        func(Phase, int)
}

type Phase string

const (
	Installing Phase = "installing"
	Failed     Phase = "failed"
	Complete   Phase = "complete"
)

// ErrInstallBusy is transient. A USB scan should retry the package later.
var ErrInstallBusy = errors.New("recovery installation in progress or awaiting reboot")

func (SystemUpdater) Confirm() error { return nil }

// InstallRAUC reports the percentage from RAUC's non-interactive CLI output.
// The exit status alone determines whether the bundle installed successfully.
func InstallRAUC(ctx context.Context, bundle string, report func(int)) error {
	cmd := exec.CommandContext(ctx, "rauc", "install", bundle) //nolint:gosec // G204: fixed command with a local bundle path
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	readProgress(stdout, report)
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("rauc install: %w: %s", err, strings.TrimSpace(diagnostics.String()))
	}
	return nil
}

func readProgress(r io.Reader, report func(int)) {
	last := 0
	lines := bufio.NewScanner(r)
	for lines.Scan() {
		field, _, found := strings.Cut(lines.Text(), "% ")
		if !found {
			continue
		}
		progress, err := strconv.Atoi(strings.TrimSpace(field))
		if err == nil && progress > last && progress <= 100 {
			last = progress
			report(progress)
		}
	}
	// A progress parsing error must not leave RAUC blocked on its stdout.
	if lines.Err() != nil {
		_, _ = io.Copy(io.Discard, r)
	}
}

func (u SystemUpdater) Install(ctx context.Context, bundle string) (err error) {
	if err := os.MkdirAll(u.RunDir, 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(u.RunDir, "recovery-install.lock"), os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // G304: root-owned runtime directory
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return ErrInstallBusy
		}
		return fmt.Errorf("lock recovery installer: %w", err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN) //nolint:errcheck // descriptor closure also releases the lock
	installed := filepath.Join(u.RunDir, "recovery-installed")
	if _, err := os.Stat(installed); err == nil {
		return ErrInstallBusy
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	report := u.Report
	if report == nil {
		report = func(Phase, int) {}
	} else {
		report(Installing, 0)
		defer func() {
			if err != nil {
				report(Failed, 0)
			} else {
				report(Complete, 100)
			}
		}()
	}
	if err := u.InstallBundle(ctx, bundle, func(percent int) { report(Installing, percent) }); err != nil {
		return err
	}
	// Preserve RAUC's BOOT_ORDER (the newly installed slot first), restore
	// attempts, and clear the one-shot manual recovery flag only on success.
	path := filepath.Join(u.RunDir, "recovery-reset.env")
	if err := os.WriteFile(path, []byte("BOOT_A_LEFT 3\nBOOT_B_LEFT 3\nNEXIQ_RECOVERY 0\nNEXIQ_FACTORY_RESET 0\n"), 0o600); err != nil {
		return err
	}
	defer os.Remove(path)
	if err := u.Run.Run(ctx, "fw_setenv", "-s", path); err != nil {
		return err
	}
	return os.WriteFile(installed, nil, 0o600)
}
