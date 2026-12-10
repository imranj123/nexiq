package recovery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/hal/fake"

	"github.com/nexiq/signage/daemon/internal/cloudtest"
	"github.com/nexiq/signage/daemon/internal/identity"
	"github.com/nexiq/signage/protocol/devicewire"
)

func TestARecoveryUnitReportsItselfAndRefusesWhatItCannotDo(t *testing.T) {
	cloud := cloudtest.New(t)
	id, err := identity.LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, Options{
			URL: cloud.URL(), AllowInsecure: true, Signer: id, BootID: "boot-1",
			Version: "1.2.3", Board: "rpi4_64", Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
			MinBackoff: 20 * time.Millisecond, MaxBackoff: 50 * time.Millisecond,
		})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	s := cloud.Next()
	if s.Hello.Slot != "recovery" || s.Hello.Versions.OS != "recovery" || s.Hello.DeviceID != id.ID() {
		t.Fatalf("hello = %+v", s.Hello)
	}
	var ev devicewire.Event
	s.Expect(devicewire.TypeEvent, &ev)
	if ev.Code != "recovery.entered" || ev.Level != "error" {
		t.Fatalf("event = %+v", ev)
	}

	s.Send(devicewire.TypeCommand, devicewire.Command{CommandID: "cmd_1", Name: "reboot", ExpiresAt: time.Now().Add(time.Minute)})
	var res devicewire.CommandResult
	s.Expect(devicewire.TypeCommandResult, &res)
	if res.CommandID != "cmd_1" || res.Status != devicewire.CommandUnsupported {
		t.Fatalf("command result = %+v", res)
	}

	s.Send(devicewire.TypeOtaOffer, devicewire.OtaOffer{
		OfferID: "ota_1", Version: "2.0.0", Channel: "stable", Compatible: "nexiq-signage-rpi4_64",
		Bundle: devicewire.Bundle{SHA256: "0000000000000000000000000000000000000000000000000000000000000000", Size: 1},
	})
	var st devicewire.OtaState
	s.Expect(devicewire.TypeOtaState, &st)
	if st.OfferID != "ota_1" || st.Phase != "failed" || st.ErrorCode != "unsupported" {
		t.Fatalf("ota state = %+v", st)
	}
}

func TestRecoveryResumesApprovedBundleAndReportsRepairProgress(t *testing.T) {
	cloud := cloudtest.New(t)
	body := []byte("the signed rescue bundle")
	sum := sha256.Sum256(body)
	sha := hex.EncodeToString(sum[:])
	offer := devicewire.OtaOffer{
		Recovery: true, OfferID: "rescue_1", Version: "2.0.0", Channel: "stable",
		Compatible: "nexiq-signage-rpi4_64", Mandatory: true, Bundle: devicewire.Bundle{SHA256: sha, Size: int64(len(body))},
	}
	cloud.SetBundle(offer.OfferID, body)
	cloud.SetRescueOffer(offer)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, sha+".raucb.part"), body[:7], 0o600); err != nil {
		t.Fatal(err)
	}
	id, _ := identity.LoadOrCreate(t.TempDir())
	updater := &fake.Power{Updates: true}
	rebooted := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, Options{
			URL: cloud.URL(), AllowInsecure: true, Signer: id, BootID: "recovery-boot",
			Board: "rpi4_64", Compatible: offer.Compatible, Dir: dir, Updater: updater, Version: "1.0.0",
			Reboot: func() error { rebooted <- struct{}{}; return nil }, Poll: 10 * time.Millisecond,
			Log: slog.New(slog.DiscardHandler),
		})
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	session := cloud.Next()
	if session.Hello.Compatible != offer.Compatible || !slices.Contains(session.Hello.Capabilities, "recovery") {
		t.Fatalf("hello lacks board/recovery support: %+v", session.Hello)
	}
	select {
	case <-rebooted:
	case <-time.After(5 * time.Second):
		t.Fatal("recovery never installed/rebooted")
	}
	if len(updater.Installs()) != 1 {
		t.Fatalf("installs = %v", updater.Installs())
	}
	phases := map[string]bool{}
	for !phases["reboot_pending"] {
		env := session.Next(devicewire.TypeEvent, devicewire.TypeOtaState)
		if env.Type == devicewire.TypeOtaState {
			var state devicewire.OtaState
			_ = env.Into(&state)
			phases[state.Phase] = true
		}
	}
	for _, phase := range []string{"downloading", "verifying", "installing", "reboot_pending"} {
		if !phases[phase] {
			t.Errorf("missing repair progress %q", phase)
		}
	}
}

type recoveryRunner struct {
	calls [][]string
	fail  bool
	reset string
}

func (r *recoveryRunner) Run(_ context.Context, name string, args ...string) error {
	r.calls = append(r.calls, append([]string{name}, args...))
	if name == "rauc" && r.fail {
		return errors.New("wrong signature")
	}
	if name == "fw_setenv" {
		b, err := os.ReadFile(args[1])
		r.reset = string(b)
		return err
	}
	return nil
}

func TestRecoveryRestoresCountersOnlyAfterVerifiedInstall(t *testing.T) {
	for _, fail := range []bool{true, false} {
		runner := &recoveryRunner{fail: fail}
		var phases []Phase
		u := SystemUpdater{
			Run: runner, RunDir: t.TempDir(),
			InstallBundle: func(ctx context.Context, bundle string, report func(int)) error {
				report(45)
				return runner.Run(ctx, "rauc", "install", bundle)
			},
			Report: func(p Phase, _ int) { phases = append(phases, p) },
		}
		err := u.Install(context.Background(), "bundle.raucb")
		if fail {
			if err == nil || len(runner.calls) != 1 {
				t.Fatalf("refused bundle changed counters: %v %v", runner.calls, err)
			}
		} else if err != nil || !strings.Contains(runner.reset, "BOOT_A_LEFT 3\nBOOT_B_LEFT 3\nNEXIQ_RECOVERY 0") {
			t.Fatalf("verified install did not restore counters: %q %v", runner.reset, err)
		}
		want := Complete
		if fail {
			want = Failed
		}
		if len(phases) != 3 || phases[0] != Installing || phases[1] != Installing || phases[2] != want {
			t.Fatalf("progress = %v, want installing then %s", phases, want)
		}
		if !fail && !errors.Is(u.Install(context.Background(), "another.raucb"), ErrInstallBusy) {
			t.Fatal("another recovery install could start before reboot")
		}
	}
}

func TestRecoveryProgressUsesOnlyIncreasingValidRAUCPercentages(t *testing.T) {
	log := "  0% Installing\n 20% Checking slots\nnoise\n 20% Already shown\n" +
		" 19% Old update\n 80% Writing slot\n150% Invalid\n100% Installing failed\n"
	var progress []int
	readProgress(strings.NewReader(log), func(percent int) { progress = append(progress, percent) })
	if !slices.Equal(progress, []int{20, 80, 100}) {
		t.Fatalf("progress = %v, want [20 80 100]", progress)
	}
}
