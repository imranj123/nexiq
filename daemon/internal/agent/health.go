package agent

import (
	"os"
	"path/filepath"
	"time"

	"github.com/nexiq/signage/daemon/internal/fsutil"
	"github.com/nexiq/signage/daemon/internal/slot"
	"github.com/nexiq/signage/protocol/devicewire"
)

// The A/B health gate (os/rauc/README.md). After an update the new slot is
// on trial: the system reboots it after a deadline (spending one of its boot
// attempts, so U-Boot eventually falls back) unless nexiqd first asks it to
// confirm. nexiqd asks once the screen is healthy:
//
//   - nexiqd itself has been running for ConfirmAfter;
//   - the player painted, if this unit has ever painted before (a unit that
//     never had a display attached is not rolled back for lacking one);
//   - the cloud is reachable, or the player API is serving (an offline
//     venue is not a reason to roll back).
//
// A boot that isn't on trial is settled by the system at boot
// (nexiq-ota-boot.service); the gate has nothing to do then.

// frameSeenFile records that this unit has painted a frame at least once.
const frameSeenFile = "frame-seen"

// reportedFile holds the last update result already reported to the cloud.
const reportedFile = "ota-reported"

type gate struct {
	trial     *slot.Trial // the booted slot's trial; nil when not on trial
	needFrame bool
	started   time.Time
	asked     bool
}

// openGate reads whether the booted slot is on trial.
func (a *Agent) openGate() {
	_, err := os.Stat(filepath.Join(a.o.DataDir, frameSeenFile))
	a.gate.needFrame = err == nil
	if a.o.Updater == nil || a.o.OTADir == "" || a.o.Slot == "" || a.o.Slot == slot.Recovery {
		return
	}
	t, err := slot.Store{Dir: a.o.OTADir}.Trial()
	if err != nil {
		a.log.Error("read the update trial", "err", err)
		return
	}
	if t != nil && t.Slot == a.o.Slot {
		a.gate.trial = t
		a.log.Info("this slot is on trial after an update: confirming once healthy", "slot", t.Slot, "version", t.Version)
	}
}

// checkGate asks the system to confirm the slot on trial once the screen is
// healthy. Called on every housekeeping tick.
func (a *Agent) checkGate(now time.Time) {
	a.mu.Lock()
	g := a.gate
	framed := !g.needFrame || !a.firstFrame.IsZero()
	a.mu.Unlock()
	if g.trial == nil || g.asked || now.Sub(g.started) < a.o.ConfirmAfter || !framed {
		return
	}
	if !a.link.Online() && !a.playerServing.Load() {
		return
	}
	if err := a.o.Updater.Confirm(); err != nil {
		a.log.Error("ask to confirm the updated slot", "err", err)
		return
	}
	a.mu.Lock()
	a.gate.asked = true
	a.mu.Unlock()
	a.log.Info("the updated slot is healthy: asked to confirm it", "slot", g.trial.Slot, "version", g.trial.Version)
}

// rememberFrame records that this unit paints, so a later update must too.
func (a *Agent) rememberFrame() {
	p := filepath.Join(a.o.DataDir, frameSeenFile)
	if _, err := os.Stat(p); err == nil {
		return
	}
	if err := fsutil.WriteFileAtomic(p, []byte("1"), 0o600); err != nil {
		a.log.Warn("record the first frame", "err", err)
	}
}

// reportUpdate tells the cloud how the last update ended, once.
func (a *Agent) reportUpdate() {
	if a.o.OTADir == "" || !a.link.Online() {
		return
	}
	res, err := slot.Store{Dir: a.o.OTADir}.Result()
	if err != nil || res == nil {
		return
	}
	stamp := res.At.UTC().Format(time.RFC3339Nano)
	marker := filepath.Join(a.o.DataDir, reportedFile)
	if b, err := os.ReadFile(marker); err == nil && string(b) == stamp { //nolint:gosec // G304: a fixed name in the data directory
		return
	}
	level, code := "info", "ota.confirmed"
	if res.Outcome == slot.RolledBack {
		level, code = "warn", "ota.rolled_back"
	}
	ev := devicewire.Event{Level: level, Code: code, Ctx: map[string]any{
		"version": res.Version, "slot": res.Slot, "at": stamp,
	}}
	if err := a.link.Send(devicewire.TypeEvent, ev); err != nil {
		return // the next tick tries again
	}
	if err := fsutil.WriteFileAtomic(marker, []byte(stamp), 0o600); err != nil {
		a.log.Warn("record the reported update", "err", err)
	}
	a.log.Info("reported the update", "outcome", res.Outcome, "version", res.Version)
}
