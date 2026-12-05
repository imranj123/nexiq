package slot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeRun struct {
	calls []string
	err   error
}

func (f *fakeRun) Run(_ context.Context, name string, args ...string) error {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	return f.err
}

var at = time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)

func system(t *testing.T, booted string) (System, *fakeRun) {
	t.Helper()
	r := &fakeRun{}
	dir := t.TempDir()
	flag := filepath.Join(dir, "confirm")
	return System{
		Store: Store{Dir: filepath.Join(dir, "ota")}, Run: r, Booted: booted,
		ConfirmFlag: flag, Now: func() time.Time { return at },
	}, r
}

func TestBootWithoutAnUpdateMarksTheSlotGood(t *testing.T) {
	s, r := system(t, "A")
	if err := s.Boot(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || r.calls[0] != "rauc status mark-good" {
		t.Fatalf("calls = %v", r.calls)
	}
}

func TestBootOfTheSlotOnTrialWaitsForItToConfirm(t *testing.T) {
	s, r := system(t, "B")
	if err := s.Store.SetTrial(Trial{Slot: "B", Version: "1.5.0"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Boot(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 0 {
		t.Fatalf("a slot on trial was marked good at boot: %v", r.calls)
	}
	if tr, _ := s.Store.Trial(); tr == nil {
		t.Fatal("the trial ended at boot")
	}
}

func TestBootAfterUBootGaveUpRecordsTheRollback(t *testing.T) {
	s, r := system(t, "A")
	if err := s.Store.SetTrial(Trial{Slot: "B", Version: "1.5.0"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Boot(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || r.calls[0] != "rauc status mark-good" {
		t.Fatalf("the old slot was not marked good: %v", r.calls)
	}
	res, _ := s.Store.Result()
	if res == nil || *res != (Result{Version: "1.5.0", Slot: "B", Outcome: RolledBack, At: at}) {
		t.Fatalf("result = %+v", res)
	}
	if tr, _ := s.Store.Trial(); tr != nil {
		t.Fatal("the trial survived the rollback")
	}
}

func TestBootOutsideTheSlotsDoesNothing(t *testing.T) {
	for _, booted := range []string{"", Recovery} {
		s, r := system(t, booted)
		if err := s.Boot(context.Background()); err != nil || len(r.calls) != 0 {
			t.Fatalf("%q: %v %v", booted, err, r.calls)
		}
	}
}

func TestConfirmEndsTheTrialAsSucceeded(t *testing.T) {
	s, r := system(t, "B")
	if err := s.Store.SetTrial(Trial{Slot: "B", Version: "1.5.0"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.ConfirmFlag, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || r.calls[0] != "rauc status mark-good" {
		t.Fatalf("calls = %v", r.calls)
	}
	res, _ := s.Store.Result()
	if res == nil || res.Outcome != Succeeded || res.Version != "1.5.0" || res.Slot != "B" {
		t.Fatalf("result = %+v", res)
	}
	if tr, _ := s.Store.Trial(); tr != nil {
		t.Fatal("trial not cleared")
	}
	if _, err := os.Stat(s.ConfirmFlag); !os.IsNotExist(err) {
		t.Fatal("the confirm flag was left behind")
	}
}

func TestConfirmThatFailsKeepsTheTrialAndTheFlag(t *testing.T) {
	s, r := system(t, "B")
	r.err = errors.New("rauc: no")
	if err := s.Store.SetTrial(Trial{Slot: "B", Version: "1.5.0"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.ConfirmFlag, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(context.Background()); err == nil {
		t.Fatal("a failed mark-good confirmed")
	}
	if tr, _ := s.Store.Trial(); tr == nil {
		t.Fatal("the trial ended although mark-good failed")
	}
	if _, err := os.Stat(s.ConfirmFlag); err != nil {
		t.Fatal("the flag went away, so the confirm is never retried")
	}
}

func TestTheFloorRisesOnlyAfterTheSlotIsGood(t *testing.T) {
	s, r := system(t, "B")
	var raised int
	s.RaiseFloor = func(context.Context) error {
		raised++
		if len(r.calls) != 1 || r.calls[0] != "rauc status mark-good" {
			t.Fatalf("the floor rose before the slot was marked good: %v", r.calls)
		}
		return errors.New("the chip is busy")
	}
	if err := s.Store.SetTrial(Trial{Slot: "B", Version: "1.5.0"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.ConfirmFlag, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatalf("a floor that couldn't rise undid the confirm: %v", err)
	}
	if raised != 1 {
		t.Fatalf("raised %d times", raised)
	}
	if res, _ := s.Store.Result(); res == nil || res.Outcome != Succeeded {
		t.Fatalf("result = %+v", res)
	}

	failing, fr := system(t, "B")
	fr.err = errors.New("rauc: no")
	failing.RaiseFloor = func(context.Context) error { t.Fatal("the floor rose although mark-good failed"); return nil }
	if err := failing.Confirm(context.Background()); err == nil {
		t.Fatal("a failed mark-good confirmed")
	}
}

func TestConfirmWithoutATrialJustMarksGood(t *testing.T) {
	s, r := system(t, "A")
	if err := s.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 {
		t.Fatalf("calls = %v", r.calls)
	}
	if res, _ := s.Store.Result(); res != nil {
		t.Fatalf("a result without an update: %+v", res)
	}
}

func TestConfirmLeavesAnotherSlotsTrialToBoot(t *testing.T) {
	s, r := system(t, "A")
	if err := s.Store.SetTrial(Trial{Slot: "B"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Confirm(context.Background()); err != nil || len(r.calls) != 0 {
		t.Fatalf("%v %v", err, r.calls)
	}
}

func TestDeadlineRebootsATrialThatDidNotConfirm(t *testing.T) {
	s, r := system(t, "B")
	if err := s.Store.SetTrial(Trial{Slot: "B"}); err != nil {
		t.Fatal(err)
	}
	if rebooted, err := s.Deadline(context.Background(), 14*time.Minute); err != nil || rebooted {
		t.Fatalf("rebooted early: %v %v", rebooted, err)
	}
	if rebooted, err := s.Deadline(context.Background(), 15*time.Minute); err != nil || !rebooted {
		t.Fatalf("did not reboot at the deadline: %v %v", rebooted, err)
	}
	if len(r.calls) != 1 || r.calls[0] != "systemctl reboot" {
		t.Fatalf("calls = %v", r.calls)
	}
}

func TestDeadlineLeavesSlotsInService(t *testing.T) {
	s, r := system(t, "A")
	if rebooted, _ := s.Deadline(context.Background(), time.Hour); rebooted || len(r.calls) != 0 {
		t.Fatal("rebooted a slot with no trial")
	}
	if err := s.Store.SetTrial(Trial{Slot: "B"}); err != nil {
		t.Fatal(err)
	}
	if rebooted, _ := s.Deadline(context.Background(), time.Hour); rebooted {
		t.Fatal("rebooted the old slot for another slot's trial")
	}
}

func TestDeadlineCanBeShortenedForTests(t *testing.T) {
	s, _ := system(t, "B")
	if s.Store.Deadline() != DefaultDeadline {
		t.Fatal("default")
	}
	if err := os.MkdirAll(s.Store.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for body, want := range map[string]time.Duration{"180\n": 3 * time.Minute, "5": DefaultDeadline, "soon": DefaultDeadline} {
		if err := os.WriteFile(filepath.Join(s.Store.Dir, "confirm-deadline"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := s.Store.Deadline(); got != want {
			t.Errorf("%q: %v, want %v", body, got, want)
		}
	}
}

func TestRecoveryPersistsFlagBeforeRebootAndStopsOnEnvironmentFailure(t *testing.T) {
	for _, failed := range []bool{false, true} {
		sys, run := system(t, "A")
		if failed {
			run.err = errors.New("environment write failed")
		}
		err := sys.BootRecovery(context.Background())
		if failed {
			if err == nil || len(run.calls) != 1 {
				t.Fatalf("rebooted without durable flag: %v %v", run.calls, err)
			}
		} else if err != nil || len(run.calls) != 2 || run.calls[0] != "fw_setenv NEXIQ_RECOVERY 1" || run.calls[1] != "systemctl reboot" {
			t.Fatalf("recovery sequence %v %v", run.calls, err)
		}
	}
}
