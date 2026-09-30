package slot

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type recRun struct {
	calls [][]string
	err   error
}

func (r *recRun) Run(_ context.Context, name string, args ...string) error {
	r.calls = append(r.calls, append([]string{name}, args...))
	return r.err
}

func installer(t *testing.T) (Installer, *recRun, string) {
	t.Helper()
	root := t.TempDir()
	bundles := filepath.Join(root, "ota")
	if err := os.MkdirAll(bundles, 0o700); err != nil {
		t.Fatal(err)
	}
	run := &recRun{}
	return Installer{Run: run, BundleDir: bundles, Request: filepath.Join(root, "install"), Status: filepath.Join(root, "status.json")}, run, bundles
}

func request(t *testing.T, i Installer, bundle string) {
	t.Helper()
	b, _ := json.Marshal(InstallRequest{ID: "req1", Bundle: bundle})
	if err := os.WriteFile(i.Request, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func status(t *testing.T, i Installer) InstallStatus {
	t.Helper()
	b, err := os.ReadFile(i.Status)
	if err != nil {
		t.Fatal(err)
	}
	var s InstallStatus
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestInstallerInstallsABundleFromItsDirectory(t *testing.T) {
	i, run, dir := installer(t)
	ctx := context.Background()
	if err := i.Install(ctx); err != nil || len(run.calls) != 0 {
		t.Fatalf("no request: %v %v", err, run.calls)
	}
	bundle := filepath.Join(dir, "abc.raucb")
	if err := os.WriteFile(bundle, []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}
	request(t, i, bundle)
	if err := i.Install(ctx); err != nil {
		t.Fatal(err)
	}
	if len(run.calls) != 1 || run.calls[0][0] != "rauc" || run.calls[0][1] != "install" {
		t.Fatalf("ran %v", run.calls)
	}
	if s := status(t, i); s.ID != "req1" || s.State != InstallDone {
		t.Fatalf("status %+v", s)
	}
	if _, err := os.Stat(i.Request); !os.IsNotExist(err) {
		t.Fatal("the request was kept")
	}
	// RAUC refusing it (a bad signature, an older version) is reported.
	request(t, i, bundle)
	run.err = errors.New("rauc install: exit 1: signature verification failed")
	if err := i.Install(ctx); err != nil {
		t.Fatal(err)
	}
	if s := status(t, i); s.State != InstallFailed || s.Error == "" {
		t.Fatalf("status %+v", s)
	}
}

func TestInstallerRefusesBundlesOutsideItsDirectory(t *testing.T) {
	i, run, dir := installer(t)
	outside := filepath.Join(t.TempDir(), "evil.raucb")
	if err := os.WriteFile(outside, []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.raucb")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{outside, link, filepath.Join(dir, "..", "evil.raucb"), filepath.Join(dir, "x.tar"), "relative.raucb"} {
		request(t, i, p)
		if err := i.Install(context.Background()); err != nil {
			t.Fatal(err)
		}
		if s := status(t, i); s.State != InstallFailed {
			t.Errorf("%s: %+v", p, s)
		}
	}
	if len(run.calls) != 0 {
		t.Fatalf("rauc ran for %v", run.calls)
	}
}

func TestAFailedInstallSaysWhyRAUCRefused(t *testing.T) {
	// On a Pi 3 every attempt reported only "Installing `…` failed": the last
	// line of RAUC's output, with nothing in the journal. This is RAUC 1.15's
	// real output from that Pi; the reason is the line before the last.
	i, run, dir := installer(t)
	var log strings.Builder
	i.Log = &log
	bundle := filepath.Join(dir, "abc.raucb")
	if err := os.WriteFile(bundle, []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}
	request(t, i, bundle)
	run.err = errors.New("rauc install " + bundle + ": exit status 1: " +
		"rauc-Message: 21:32:47.860: Using central status file /data/nexiq/rauc/central.raucs\n" +
		"rauc-Message: 21:32:47.961: Verified inline signature by 'CN = NEXIQ Development Bundle Signer, O = NEXIQ'\n" +
		"rauc-event-Message: 21:32:47.972: Installation 6779356c failed: Failed mounting bundle: Failed creating mount point: Failed creating mount path '/mnt/rauc/bundle': Read-only file system\n" +
		"(rauc:531): rauc-WARNING **: 21:32:47.972: Failed mounting bundle: Failed creating mount point: Failed creating mount path '/mnt/rauc/bundle': Read-only file system\n" +
		"Failed mounting bundle: Failed creating mount point: Failed creating mount path '/mnt/rauc/bundle': Read-only file system\n" +
		"Installing `" + bundle + "` failed")
	if err := i.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := status(t, i)
	want := "Failed mounting bundle: Failed creating mount point: Failed creating mount path '/mnt/rauc/bundle': Read-only file system"
	if s.State != InstallFailed || s.Error != want {
		t.Fatalf("status %+v", s)
	}
	if !strings.Contains(log.String(), "Verified inline signature") || !strings.Contains(log.String(), want) {
		t.Fatalf("the journal got %q", log.String())
	}

	// Older RAUC names it on a LastError line.
	request(t, i, bundle)
	run.err = errors.New("rauc install: exit status 1: installing\nLastError: Failed to check bundle: bad signature\nInstalling `x` failed")
	if err := i.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := status(t, i); s.Error != "Failed to check bundle: bad signature" {
		t.Fatalf("LastError: %+v", s)
	}
}
