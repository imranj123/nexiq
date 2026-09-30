package agent

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/cloudtest"
	"github.com/nexiq/signage/daemon/internal/hal/fake"
	"github.com/nexiq/signage/daemon/internal/identity"
	"github.com/nexiq/signage/daemon/internal/slot"
	"github.com/nexiq/signage/protocol/devicewire"
)

// gateRig starts an agent booted from slot B, with the update state in
// otaDir; prepare may seed its data directory first.
func gateRig(t *testing.T, otaDir string, prepare func(dataDir string)) *rig {
	t.Helper()
	r := &rig{t: t, cloud: cloudtest.New(t), net: fake.NewNet("Venue"), power: &fake.Power{}, dir: t.TempDir()}
	var err error
	if r.id, err = identity.LoadOrCreate(r.dir); err != nil {
		t.Fatal(err)
	}
	if prepare != nil {
		prepare(r.dir)
	}
	return r.start(func(o *Options) {
		o.Slot, o.Updater, o.OTADir = "B", r.power, otaDir
		o.ConfirmAfter = 60 * time.Millisecond
	})
}

func confirms(r *rig) int {
	n := 0
	for _, a := range r.power.Actions() {
		if a == "confirm" {
			n++
		}
	}
	return n
}

func TestAnUpdatedSlotIsConfirmedOnceHealthy(t *testing.T) {
	ota := t.TempDir()
	if err := (slot.Store{Dir: ota}).SetTrial(slot.Trial{Slot: "B", Version: "1.5.0"}); err != nil {
		t.Fatal(err)
	}
	r := gateRig(t, ota, nil)
	s := r.cloud.Next()
	if s.Hello.Slot != "B" {
		t.Fatalf("hello slot = %q", s.Hello.Slot)
	}
	eventually(t, "the confirm", func() bool { return confirms(r) == 1 })
	time.Sleep(100 * time.Millisecond)
	if n := confirms(r); n != 1 {
		t.Fatalf("asked to confirm %d times", n)
	}
}

func TestAUnitThatPaintedBeforeMustPaintAgain(t *testing.T) {
	ota := t.TempDir()
	if err := (slot.Store{Dir: ota}).SetTrial(slot.Trial{Slot: "B", Version: "1.5.0"}); err != nil {
		t.Fatal(err)
	}
	r := gateRig(t, ota, func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "frame-seen"), []byte("1"), 0o600); err != nil {
			t.Fatal(err)
		}
	})
	r.cloud.Next()
	time.Sleep(300 * time.Millisecond)
	if confirms(r) != 0 {
		t.Fatal("confirmed without the player painting")
	}
	if code, _ := call(t, http.MethodPost, r.player.URL+"/v1/player/frame", "", ""); code != http.StatusNoContent {
		t.Fatalf("frame: %d", code)
	}
	eventually(t, "the confirm after the frame", func() bool { return confirms(r) == 1 })
}

func TestTheFirstFrameIsRemembered(t *testing.T) {
	r := newRig(t, "Venue", nil)
	if code, _ := call(t, http.MethodPost, r.player.URL+"/v1/player/frame", "", ""); code != http.StatusNoContent {
		t.Fatalf("frame: %d", code)
	}
	eventually(t, "frame-seen", func() bool {
		_, err := os.Stat(filepath.Join(r.dir, "frame-seen"))
		return err == nil
	})
}

func TestASlotNotOnTrialIsNotConfirmedByNexiqd(t *testing.T) {
	ota := t.TempDir()
	// Another slot's trial: the system settles that at boot.
	if err := (slot.Store{Dir: ota}).SetTrial(slot.Trial{Slot: "A"}); err != nil {
		t.Fatal(err)
	}
	r := gateRig(t, ota, nil)
	r.cloud.Next()
	time.Sleep(300 * time.Millisecond)
	if confirms(r) != 0 {
		t.Fatal("confirmed a slot that is not on trial")
	}
}

func TestHowAnUpdateEndedIsReportedOnce(t *testing.T) {
	ota := t.TempDir()
	res := slot.Result{Version: "1.5.0", Slot: "B", Outcome: slot.RolledBack, At: time.Date(2026, 9, 27, 9, 0, 0, 0, time.UTC)}
	if err := (slot.Store{Dir: ota}).SetResult(res); err != nil {
		t.Fatal(err)
	}
	r := gateRig(t, ota, nil)
	s := r.cloud.Next()
	var ev devicewire.Event
	s.Expect(devicewire.TypeEvent, &ev)
	if ev.Code != "ota.rolled_back" || ev.Level != "warn" || ev.Ctx["version"] != "1.5.0" || ev.Ctx["slot"] != "B" {
		t.Fatalf("event = %+v", ev)
	}
	stamp := res.At.Format(time.RFC3339Nano)
	eventually(t, "the report marker", func() bool {
		b, err := os.ReadFile(filepath.Join(r.dir, "ota-reported"))
		return err == nil && string(b) == stamp
	})
	// Reported: later ticks and sessions find the marker and stay quiet.
}
