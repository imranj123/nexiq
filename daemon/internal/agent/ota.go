package agent

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/nexiq/signage/daemon/internal/fsutil"
	"github.com/nexiq/signage/daemon/internal/ota"
	"github.com/nexiq/signage/daemon/internal/playerapi"
	"github.com/nexiq/signage/daemon/internal/slot"
	"github.com/nexiq/signage/protocol/devicewire"
)

// otaFile is where the update in progress is kept for the player
// (state.ota on its API).
const otaFile = "ota.json"

// openOTA sets up the update agent (internal/ota) and the setup API's
// sideload routes.
func (a *Agent) openOTA(bootID string) error {
	var results *slot.Store
	if a.o.Updater != nil && a.o.OTADir != "" {
		results = &slot.Store{Dir: a.o.OTADir}
	}
	m, err := ota.New(ota.Options{
		Dir: filepath.Join(a.o.DataDir, "ota"), HTTP: a.o.BundleHTTP, Updater: a.o.Updater,
		Compatible: a.o.Compatible, OSVersion: a.o.OSVersion, BootID: bootID, Slot: a.o.Slot, Results: results,
		Source: func() (string, string) {
			if !a.link.Online() {
				return "", ""
			}
			return a.link.BaseURL(), a.link.Token()
		},
		Send:    func(st devicewire.OtaState) error { return a.link.Send(devicewire.TypeOtaState, st) },
		Publish: a.publishOTA,
		Reboot: func() error {
			a.powerAction("reboot")
			return nil
		},
		Location: a.location,
		Retry:    a.o.Retry,
		Log:      a.o.Log.With("component", "ota"),
	})
	if err != nil {
		return err
	}
	a.ota = m
	up := &ota.Uploads{M: m}
	for _, r := range up.Routes() {
		handler := r.Handler
		a.setupAPI.Mount(r.Pattern, func(w http.ResponseWriter, request *http.Request) {
			if a.management != nil && request.Method != http.MethodGet && a.requireManagement(a.setupAPI.ManagementToken(request)) != nil {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{"status": 403, "code": "management_required", "detail": "Approve management with an organization owner or admin before installing updates."})
				return
			}
			handler(w, request)
		})
	}
	// What the player showed before a restart.
	if s := m.Status(); s != nil {
		a.publishOTA(s)
	} else {
		_ = os.Remove(filepath.Join(a.o.DataDir, otaFile))
	}
	return nil
}

const otaResultFile = "ota-result.json"

// publishOTA hands the update's state to the player.
func (a *Agent) publishOTA(s *ota.Status) {
	path := filepath.Join(a.o.DataDir, otaFile)
	if s != nil && ota.Terminal(s.Phase) && s.Phase != ota.Cancelled {
		result := playerapi.UpdateResult{Phase: s.Phase, Version: s.Version, FinishedAt: time.Now().UTC()}
		if b, err := json.Marshal(result); err == nil {
			if err := fsutil.WriteFileAtomic(filepath.Join(a.o.DataDir, otaResultFile), b, 0o600); err != nil {
				a.log.Warn("write the last update outcome", "err", err)
			}
		}
	}
	if s == nil || ota.Terminal(s.Phase) {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			a.log.Warn("clear the player's update state", "err", err)
		}
	} else if b, err := json.Marshal(s); err == nil {
		if err := fsutil.WriteFileAtomic(path, b, 0o600); err != nil {
			a.log.Warn("write the player's update state", "err", err)
		}
	}
	a.publishState()
}

// location is the screen's time zone, for install windows.
func (a *Agent) location() *time.Location {
	if tz := a.state.Get().Timezone; tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	return time.UTC
}
