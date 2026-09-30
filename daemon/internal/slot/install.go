package slot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nexiq/signage/daemon/internal/fsutil"
)

// InstallRequest is what nexiqd writes to ask for an install: the bundle,
// by path, under its own data directory.
type InstallRequest struct {
	ID     string `json:"id"`
	Bundle string `json:"bundle"`
}

// InstallStatus is how an install is going, as nexiq-install.service
// writes it for nexiqd to read.
type InstallStatus struct {
	ID    string `json:"id"`
	State string `json:"state"` // installing, done, failed
	Error string `json:"error,omitempty"`
}

// Install states.
const (
	InstallRunning = "installing"
	InstallDone    = "done"
	InstallFailed  = "failed"
)

// Installer is the root side of an install, run by nexiq-install.service
// (nexiqd system install) when nexiqd raises the request file. It checks
// the bundle is a regular file inside BundleDir, which only nexiqd writes,
// and has RAUC install it; RAUC checks the signature against the keyring,
// the compatible and the minimum version itself.
type Installer struct {
	Run       Runner
	BundleDir string // /data/nexiq/daemon/ota
	Request   string // /run/nexiq/install
	Status    string // /run/nexiq/install-status.json
	// Log gets RAUC's whole output when an install fails: the unit's stderr,
	// so the journal has it (os.Stderr when nil).
	Log io.Writer
}

// Install carries out the pending request, if any.
func (i Installer) Install(ctx context.Context) error {
	b, err := os.ReadFile(i.Request)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var req InstallRequest
	if err := json.Unmarshal(b, &req); err != nil {
		_ = os.Remove(i.Request)
		return fmt.Errorf("slot: install request: %w", err)
	}
	_ = os.Remove(i.Request)
	bundle, err := i.check(req.Bundle)
	if err != nil {
		return i.report(InstallStatus{ID: req.ID, State: InstallFailed, Error: err.Error()})
	}
	if err := i.report(InstallStatus{ID: req.ID, State: InstallRunning}); err != nil {
		return err
	}
	if err := i.Run.Run(ctx, "rauc", "install", bundle); err != nil {
		log := i.Log
		if log == nil {
			log = os.Stderr
		}
		_, _ = fmt.Fprintf(log, "slot: install failed: %v\n", err)
		return i.report(InstallStatus{ID: req.ID, State: InstallFailed, Error: why(err.Error())})
	}
	return i.report(InstallStatus{ID: req.ID, State: InstallDone})
}

// check resolves a requested bundle to a regular file inside BundleDir.
func (i Installer) check(path string) (string, error) {
	dir, err := filepath.EvalSymlinks(i.BundleDir)
	if err != nil {
		return "", fmt.Errorf("the bundle directory: %w", err)
	}
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) || filepath.Dir(clean) != filepath.Clean(i.BundleDir) || !strings.HasSuffix(clean, ".raucb") {
		return "", errors.New("the bundle must be a .raucb in nexiqd's ota directory")
	}
	st, err := os.Lstat(clean)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("the bundle is not a regular file")
	}
	return filepath.Join(dir, filepath.Base(clean)), nil
}

func (i Installer) report(s InstallStatus) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	// nexiqd, not root, reads it.
	return fsutil.WriteFileAtomic(i.Status, b, 0o644)
}

// why is RAUC's reason for a failed install. Older versions print it on a
// LastError line; 1.15 prints it alone, just before the final "Installing
// `…` failed", after its timestamped log lines.
func why(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for _, line := range lines {
		if r, ok := strings.CutPrefix(strings.TrimSpace(line), "LastError: "); ok && r != "" {
			return lastLine(r)
		}
	}
	for j := len(lines) - 1; j >= 0; j-- {
		line := strings.TrimSpace(lines[j])
		switch {
		case line == "",
			strings.HasPrefix(line, "Installing `") && strings.HasSuffix(line, "failed"),
			strings.HasPrefix(line, "rauc-"), strings.HasPrefix(line, "(rauc:"):
			continue
		}
		return lastLine(line)
	}
	return lastLine(out)
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		s = s[i+1:]
	}
	if len(s) > 300 {
		s = s[len(s)-300:]
	}
	return s
}
