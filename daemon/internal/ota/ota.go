// Package ota is nexiqd's update agent. The cloud offers an update
// (ota_offer); the agent downloads the bundle, resuming after an
// interruption, verifies its checksum, waits for the install window (and,
// for an optional update, a "Later" on the TV), asks the system to install
// it, and reboots into the new slot. The health gate (agent/health.go)
// confirms the slot or the bootloader falls back; the result is reported
// against the offer, whose state survives the reboot in job.json.
//
// A phone can also carry a bundle to a screen that cannot reach the cloud:
// the setup API's upload routes (uploads.go) hand it to the same install.
//
// Every step is reported to the cloud (ota_state) and to the player
// (ota.json), and only one update runs at a time.
package ota

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/nexiq/signage/daemon/internal/fsutil"
	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/daemon/internal/slot"
	"github.com/nexiq/signage/protocol/devicewire"
)

// Phases, as devicewire.OtaPhases lists them.
const (
	Offered       = "offered"
	Downloading   = "downloading"
	Verifying     = "verifying"
	Installing    = "installing"
	RebootPending = "reboot_pending"
	Confirming    = "confirming"
	Succeeded     = "succeeded"
	Failed        = "failed"
	RolledBack    = "rolled_back"
	Deferred      = "deferred"
	Cancelled     = "cancelled"
)

// Error codes reported with failed.
const (
	ErrNoSpace        = "no_space"
	ErrChecksum       = "checksum_mismatch"
	ErrDownload       = "download_failed"
	ErrInstall        = "install_failed"
	ErrIncompatible   = "incompatible"
	ErrNotNewer       = "not_newer"
	ErrUnsupported    = "unsupported"
	ErrNewSlotMissing = "new_slot_not_booted"
)

// Status is an update as the TV shows it (ota.json) and, reduced, as the
// cloud hears it (ota_state).
type Status struct {
	OfferID   string  `json:"offer_id,omitempty"`
	Phase     string  `json:"phase"`
	Version   string  `json:"version,omitempty"`
	Progress  float64 `json:"progress,omitempty"`
	Mandatory bool    `json:"mandatory,omitempty"`
	// Error is for people; ErrorCode for the cloud.
	Error     string `json:"error,omitempty"`
	ErrorCode string `json:"error_code,omitempty"`
	Slot      string `json:"slot,omitempty"`
	// Sideload: the bundle came from a phone, not an offer.
	Sideload bool `json:"sideload,omitempty"`
	// DeferredUntil is when a deferred update goes on.
	DeferredUntil *time.Time         `json:"deferred_until,omitempty"`
	InstallWindow *devicewire.Window `json:"install_window,omitempty"`
}

// Terminal reports whether the phase ends an update.
func Terminal(phase string) bool {
	switch phase {
	case Succeeded, Failed, RolledBack, Cancelled:
		return true
	}
	return false
}

// job is the update in progress, kept in job.json so a reboot does not
// lose it.
type job struct {
	Offer  devicewire.OtaOffer `json:"offer"`
	Status Status              `json:"status"`
	// Bundle is the file being downloaded to, or the sideloaded one.
	Bundle string `json:"bundle"`
	// BootID is the boot the install happened in: a later boot is the
	// new slot's (or the old one's, after a rollback).
	BootID string `json:"boot_id,omitempty"`
	// LaterUntil is a "Later" chosen on the TV.
	LaterUntil *time.Time `json:"later_until,omitempty"`
	// ConfirmingSince is when this boot started waiting for the result.
	ConfirmingSince *time.Time `json:"confirming_since,omitempty"`
	// BadDownloads counts downloads that failed their checksum.
	BadDownloads int `json:"bad_downloads,omitempty"`
}

// Options configure a Manager.
type Options struct {
	// Dir holds bundles and job.json (writable by nexiqd:
	// /data/nexiq/daemon/ota).
	Dir string
	// HTTP downloads bundles; its timeout must allow a large download.
	HTTP    *http.Client
	Updater hal.Updater
	// Compatible is this system's RAUC compatible; OSVersion what it runs.
	Compatible, OSVersion string
	// BootID identifies this boot; Slot the slot it booted.
	BootID, Slot string
	// Results is the root-written update state (slot.Store at
	// /data/nexiq/ota); nil on systems without A/B slots.
	Results *slot.Store
	// Source is where bundles come from: the cloud's HTTPS origin and the
	// access token, "" while offline.
	Source func() (base, token string)
	// BundleURL overrides only the firmware fetch path for anonymous recovery.
	BundleURL func(base string, offer devicewire.OtaOffer) string
	// Send reports to the cloud; an error means it was not sent (offline).
	Send func(devicewire.OtaState) error
	// Publish tells the TV (nil status: no update).
	Publish func(*Status)
	// Reboot restarts the screen into the new slot (after showing it).
	Reboot func() error
	// Location is the screen's time zone, for install windows.
	Location func() *time.Location
	Now      func() time.Time
	Log      *slog.Logger
	// Retry is how long a failed download waits (30 s); Poll how often a
	// waiting update looks again (1 min).
	Retry, Poll time.Duration
	// ConfirmTimeout is how long the new boot waits for the health gate's
	// verdict before calling the update failed (30 min).
	ConfirmTimeout time.Duration
}

// Manager runs updates, one at a time.
type Manager struct {
	o    Options
	wake chan struct{}

	mu sync.Mutex
	// cur is the update in progress, or nil.
	cur *job
	// stop cancels the step running for cur (a download).
	stop context.CancelFunc
	// unsent is the last state the cloud has not heard.
	unsent *devicewire.OtaState
	// lastSent throttles progress reports.
	lastSent time.Time
	// rebooted: this process already asked for the reboot into the update.
	rebooted bool
}

const jobFile = "job.json"

var shaPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// New opens the update state in o.Dir.
func New(o Options) (*Manager, error) {
	if o.Retry <= 0 {
		o.Retry = 30 * time.Second
	}
	if o.Poll <= 0 {
		o.Poll = time.Minute
	}
	if o.ConfirmTimeout <= 0 {
		o.ConfirmTimeout = 30 * time.Minute
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Location == nil {
		o.Location = func() *time.Location { return time.Local }
	}
	if o.Publish == nil {
		o.Publish = func(*Status) {}
	}
	if o.HTTP == nil {
		o.HTTP = &http.Client{Timeout: 2 * time.Hour}
	}
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return nil, err
	}
	m := &Manager{o: o, wake: make(chan struct{}, 1)}
	b, err := os.ReadFile(filepath.Join(o.Dir, jobFile)) //nolint:gosec // G304: a fixed name in the daemon's own directory
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		var j job
		if err := json.Unmarshal(b, &j); err != nil {
			o.Log.Error("the update state was unreadable; forgetting it", "err", err)
			break
		}
		j.Status.InstallWindow = j.Offer.Window
		m.cur = &j
		if j.Status.Phase == RebootPending && j.BootID != "" && j.BootID != o.BootID {
			// The reboot happened: see which slot came up.
			now := o.Now()
			j.Status.Phase, j.ConfirmingSince = Confirming, &now
			j.Status.Progress = 0
			j.Status.Slot = o.Slot
			_ = m.save()
		}
	}
	return m, nil
}

// Supported reports whether this system can take updates at all.
func (m *Manager) Supported() bool {
	if m.o.Updater == nil || m.o.Compatible == "" {
		return false
	}
	_, none := m.o.Updater.(hal.NoUpdater)
	return !none
}

// Status is the update in progress, or nil.
func (m *Manager) Status() *Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cur == nil {
		return nil
	}
	s := m.cur.Status
	return &s
}

// Busy reports whether an update is past the point where another could
// replace it (installing, or waiting for the reboot).
func (m *Manager) Busy() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cur != nil && committed(m.cur.Status.Phase)
}

func committed(phase string) bool {
	return phase == Installing || phase == RebootPending || phase == Confirming
}

// Offer takes an update the cloud offered. The same offer again is ignored;
// another one replaces an update that has not started installing.
func (m *Manager) Offer(o devicewire.OtaOffer) {
	refuse := func(code, why string) {
		m.o.Log.Warn("refusing an update offer", "offer_id", o.OfferID, "version", o.Version, "why", why)
		m.send(devicewire.OtaState{OfferID: o.OfferID, Phase: Failed, ErrorCode: code})
	}
	switch {
	case !m.Supported():
		refuse(ErrUnsupported, "this system cannot install updates")
		return
	case o.Compatible != m.o.Compatible:
		refuse(ErrIncompatible, "the bundle is for "+o.Compatible)
		return
	case !shaPattern.MatchString(o.Bundle.SHA256) || o.Bundle.Size <= 0:
		refuse(ErrChecksum, "the offer has no valid checksum")
		return
	case olderThanRunning(o.Version, m.o.OSVersion):
		refuse(ErrNotNewer, "the system runs "+m.o.OSVersion+" and refuses older bundles")
		return
	}
	m.mu.Lock()
	if m.cur != nil {
		if m.cur.Offer.OfferID == o.OfferID {
			m.mu.Unlock()
			m.resend()
			return
		}
		if committed(m.cur.Status.Phase) {
			m.mu.Unlock()
			m.send(devicewire.OtaState{OfferID: o.OfferID, Phase: Deferred, ErrorCode: "busy"})
			return
		}
		m.abandonLocked(Cancelled, "replaced by a newer offer")
	}
	m.cur = &job{
		Offer:  o,
		Status: Status{OfferID: o.OfferID, Phase: Offered, Version: o.Version, Mandatory: o.Mandatory, InstallWindow: o.Window},
		Bundle: filepath.Join(m.o.Dir, o.Bundle.SHA256+".raucb"),
	}
	m.mu.Unlock()
	m.o.Log.Info("update offered", "offer_id", o.OfferID, "version", o.Version, "mandatory", o.Mandatory)
	m.changed(true)
	m.kick()
}

// Cancel withdraws an offer, unless it is already installing.
func (m *Manager) Cancel(offerID string) {
	m.mu.Lock()
	if m.cur == nil || m.cur.Offer.OfferID != offerID || committed(m.cur.Status.Phase) {
		m.mu.Unlock()
		return
	}
	m.abandonLocked(Cancelled, "")
	m.mu.Unlock()
	m.o.Log.Info("update withdrawn", "offer_id", offerID)
}

// Choose records the TV's Download or Later for an optional update.
func (m *Manager) Choose(download bool) {
	m.mu.Lock()
	if m.cur == nil || m.cur.Offer.Mandatory || committed(m.cur.Status.Phase) {
		m.mu.Unlock()
		return
	}
	if download {
		m.cur.LaterUntil = nil
	} else {
		until := m.o.Now().Add(24 * time.Hour)
		m.cur.LaterUntil = &until
	}
	m.mu.Unlock()
	_ = m.save()
	m.kick()
}

// Sideload installs a bundle a phone brought (already checked against its
// checksum), replacing any update not yet installing.
func (m *Manager) Sideload(path, sha256 string, size int64, version string) error {
	if !m.Supported() {
		return hal.ErrUnsupported
	}
	m.mu.Lock()
	if m.cur != nil {
		if committed(m.cur.Status.Phase) {
			m.mu.Unlock()
			return ErrBusy
		}
		m.abandonLocked(Cancelled, "replaced by a bundle from a phone")
	}
	m.cur = &job{
		Offer:  devicewire.OtaOffer{Version: version, Compatible: m.o.Compatible, Bundle: devicewire.Bundle{SHA256: sha256, Size: size}, Mandatory: true},
		Status: Status{Phase: Verifying, Version: version, Mandatory: true, Sideload: true},
		Bundle: path,
	}
	m.mu.Unlock()
	m.o.Log.Info("installing a bundle from a phone", "version", version)
	m.changed(true)
	m.kick()
	return nil
}

// ErrBusy: an update is installing or waiting for its reboot.
var ErrBusy = errors.New("ota: an update is already installing")

// Online is called when the cloud link comes up: it hears the state it
// missed, and a download waiting for the link goes on.
func (m *Manager) Online() {
	m.resend()
	m.kick()
}

// Run works updates until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	t := time.NewTicker(m.o.Poll)
	defer t.Stop()
	for {
		m.step(ctx)
		select {
		case <-ctx.Done():
			return
		case <-m.wake:
		case <-t.C:
			m.resend()
		}
	}
}

func (m *Manager) kick() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// step moves the update on as far as it can go now.
func (m *Manager) step(ctx context.Context) {
	for ctx.Err() == nil {
		m.mu.Lock()
		j := m.cur
		if j == nil {
			m.mu.Unlock()
			return
		}
		phase := j.Status.Phase
		m.mu.Unlock()
		var next bool
		switch phase {
		case Offered, Downloading:
			next = m.download(ctx, j)
		case Verifying:
			next = m.verify(j)
		case Deferred:
			next = m.whenReady(j)
		case Installing:
			next = m.install(ctx, j)
		case RebootPending:
			next = m.reboot(j)
		case Confirming:
			next = m.confirm(j)
		default:
			m.finish(j)
			return
		}
		if !next {
			return
		}
	}
}

// to moves j to phase (with a progress of 0) and reports it.
func (m *Manager) to(j *job, phase string) {
	m.mu.Lock()
	if m.cur != j {
		m.mu.Unlock()
		return
	}
	j.Status.Phase, j.Status.Progress, j.Status.DeferredUntil = phase, 0, nil
	m.mu.Unlock()
	m.changed(true)
}

// fail ends j as failed with code, and what to tell people.
func (m *Manager) fail(j *job, code, why string) {
	m.mu.Lock()
	if m.cur != j {
		m.mu.Unlock()
		return
	}
	j.Status.Phase, j.Status.ErrorCode, j.Status.Error = Failed, code, why
	m.mu.Unlock()
	m.o.Log.Error("update failed", "version", j.Offer.Version, "code", code, "why", why)
	m.changed(true)
	m.finish(j)
}

func (m *Manager) download(ctx context.Context, j *job) bool {
	base, token := "", ""
	if m.o.Source != nil {
		base, token = m.o.Source()
	}
	if j.Status.Sideload {
		m.to(j, Verifying)
		return true
	}
	if base == "" {
		return false // offline: the next wake-up tries again
	}
	m.to(j, Downloading)
	dctx, cancel := context.WithCancel(ctx)
	m.mu.Lock()
	if m.cur != j {
		m.mu.Unlock()
		cancel()
		return false
	}
	m.stop = cancel
	m.mu.Unlock()
	defer cancel()
	url := base + "/v1/device/ota/" + j.Offer.OfferID + "/bundle"
	if m.o.BundleURL != nil {
		url = m.o.BundleURL(base, j.Offer)
	}
	err := fetch(dctx, m.o.HTTP, url, token, j.Bundle, j.Offer.Bundle, func(done int64) {
		m.progress(j, float64(done)/float64(j.Offer.Bundle.Size))
	})
	switch {
	case err == nil:
		m.to(j, Verifying)
		return true
	case errors.Is(err, errNoSpace):
		m.fail(j, ErrNoSpace, "There isn't room for the update on this screen.")
	case errors.Is(err, errGone):
		m.mu.Lock()
		m.abandonLocked(Cancelled, "the offer was withdrawn")
		m.mu.Unlock()
	case dctx.Err() != nil:
		// Cancelled, or shutting down: the state says which.
	default:
		m.o.Log.Warn("update download interrupted; resuming later", "err", err)
		go func() {
			select {
			case <-ctx.Done():
			case <-time.After(m.o.Retry):
				m.kick()
			}
		}()
	}
	return false
}

func (m *Manager) verify(j *job) bool {
	ok, err := checksum(j.Bundle, j.Offer.Bundle)
	if err != nil || !ok {
		_ = os.Remove(j.Bundle)
		if j.Status.Sideload {
			m.fail(j, ErrChecksum, "The bundle from the phone is damaged. Send it again.")
			return false
		}
		m.mu.Lock()
		j.BadDownloads++
		again := j.BadDownloads < 2
		m.mu.Unlock()
		if !again {
			m.fail(j, ErrChecksum, "The update arrived damaged twice.")
			return false
		}
		m.o.Log.Warn("the downloaded bundle did not match its checksum; downloading again", "err", err)
		m.to(j, Downloading)
		return true
	}
	return m.whenReady(j)
}

// whenReady moves a verified update to installing when it may install now
// (inside its window, and not put off on the TV), or defers it. The Run
// loop's poll looks again.
func (m *Manager) whenReady(j *job) bool {
	now := m.o.Now()
	until := time.Time{}
	if w := j.Offer.Window; w != nil && !j.Status.Sideload {
		if next, inside := windowAt(w.Start, w.End, now, m.o.Location()); !inside {
			until = next
		}
	}
	if j.LaterUntil != nil && now.Before(*j.LaterUntil) && until.Before(*j.LaterUntil) {
		until = *j.LaterUntil
	}
	if until.IsZero() {
		m.to(j, Installing)
		return true
	}
	m.mu.Lock()
	changed := j.Status.Phase != Deferred || j.Status.DeferredUntil == nil || !j.Status.DeferredUntil.Equal(until)
	j.Status.Phase, j.Status.Progress, j.Status.DeferredUntil = Deferred, 0, &until
	m.mu.Unlock()
	if changed {
		m.o.Log.Info("update waiting to install", "version", j.Offer.Version, "until", until)
		m.changed(true)
	}
	return false
}

func (m *Manager) install(ctx context.Context, j *job) bool {
	m.mu.Lock()
	j.BootID = m.o.BootID
	m.mu.Unlock()
	_ = m.save()
	ictx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	if err := m.o.Updater.Install(ictx, j.Bundle); err != nil {
		if ctx.Err() != nil {
			return false // shutting down: installing again after the restart
		}
		m.fail(j, ErrInstall, "The update could not be installed: "+err.Error())
		return false
	}
	_ = os.Remove(j.Bundle) // the slot has it now
	m.o.Log.Info("update installed; rebooting into it", "version", j.Offer.Version)
	m.to(j, RebootPending)
	return true
}

func (m *Manager) reboot(*job) bool {
	m.mu.Lock()
	asked := m.rebooted
	m.rebooted = true
	m.mu.Unlock()
	if m.o.Reboot == nil || asked {
		return false
	}
	if err := m.o.Reboot(); err != nil {
		m.o.Log.Error("reboot into the update", "err", err)
		m.mu.Lock()
		m.rebooted = false // the next poll asks again
		m.mu.Unlock()
	}
	return false // the reboot ends this process
}

// confirm waits, on the boot after the install, for the health gate's
// verdict (slot.Result): succeeded when the new slot confirmed, rolled
// back when the bootloader fell back to the old one.
func (m *Manager) confirm(j *job) bool {
	if m.o.Results != nil {
		res, err := m.o.Results.Result()
		// A result with no version comes from a post-install that couldn't
		// read one (nexiqd before 0.0.6 on RAUC 1.15): it's this update's
		// when the system now runs the version offered.
		if err == nil && res != nil && (res.Version == j.Offer.Version ||
			(res.Version == "" && m.o.OSVersion == j.Offer.Version)) {
			m.mu.Lock()
			j.Status.Slot = res.Slot
			if res.Outcome == slot.Succeeded {
				j.Status.Phase = Succeeded
			} else {
				j.Status.Phase, j.Status.ErrorCode = RolledBack, "rolled_back"
				j.Status.Error = "The update didn't start properly, so the screen went back to the previous version."
			}
			m.mu.Unlock()
			m.o.Log.Info("update finished", "version", j.Offer.Version, "outcome", j.Status.Phase)
			m.changed(true)
			m.finish(j)
			return false
		}
		if t, _ := m.o.Results.Trial(); t != nil {
			return false // still on trial: the gate decides
		}
	}
	if j.ConfirmingSince != nil && m.o.Now().Sub(*j.ConfirmingSince) > m.o.ConfirmTimeout {
		m.fail(j, ErrNewSlotMissing, "The screen did not start the new version.")
		return false
	}
	return false
}

// finish ends an update that reached a terminal phase: its state is
// reported (resent until the cloud hears it) and the job forgotten.
func (m *Manager) finish(j *job) {
	m.mu.Lock()
	if m.cur != j {
		m.mu.Unlock()
		return
	}
	m.cur = nil
	// Under the lock, with save's write, so job.json is gone by the time
	// the update is seen as over and no save in flight brings it back.
	err := os.Remove(filepath.Join(m.o.Dir, jobFile))
	m.mu.Unlock()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		m.o.Log.Warn("forget the update", "err", err)
	}
	if j.Status.Phase != Succeeded {
		_ = os.Remove(j.Bundle)
	}
	_ = os.Remove(j.Bundle + ".part")
	m.o.Publish(nil)
}

// abandonLocked ends the current update as phase (cancelled) with m.mu
// held: its download stops and it is reported.
func (m *Manager) abandonLocked(phase, why string) {
	j := m.cur
	if j == nil {
		return
	}
	if m.stop != nil {
		m.stop()
		m.stop = nil
	}
	j.Status.Phase, j.Status.Error = phase, why
	st := stateOf(j)
	m.cur = nil
	_ = os.Remove(filepath.Join(m.o.Dir, jobFile))
	m.mu.Unlock()
	m.send(st)
	_ = os.Remove(j.Bundle)
	_ = os.Remove(j.Bundle + ".part")
	m.o.Publish(nil)
	m.mu.Lock()
}

// progress records download progress, reporting it at most every few
// seconds.
func (m *Manager) progress(j *job, p float64) {
	m.mu.Lock()
	if m.cur != j {
		m.mu.Unlock()
		return
	}
	p = min(max(p, 0), 1)
	j.Status.Progress = p
	report := m.o.Now().Sub(m.lastSent) >= 5*time.Second
	m.mu.Unlock()
	m.changed(report)
}

// changed saves and publishes the current state, and reports it when
// report is set.
func (m *Manager) changed(report bool) {
	m.mu.Lock()
	j := m.cur
	if j == nil {
		m.mu.Unlock()
		return
	}
	s := j.Status
	st := stateOf(j)
	m.mu.Unlock()
	if err := m.save(); err != nil {
		m.o.Log.Warn("save the update state", "err", err)
	}
	m.o.Publish(&s)
	if report {
		m.send(st)
	}
}

func stateOf(j *job) devicewire.OtaState {
	st := devicewire.OtaState{
		OfferID: j.Offer.OfferID, Phase: j.Status.Phase, Progress: j.Status.Progress, Slot: j.Status.Slot,
		ErrorCode: j.Status.ErrorCode,
	}
	// A failure says why, in words, for the people looking after the screen.
	if j.Status.Phase == Failed {
		st.Error = firstRunes(j.Status.Error, 300)
	}
	return st
}

// firstRunes is s cut to at most n characters.
func firstRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// send reports a state, keeping it to resend when the cloud is not there.
// A sideload has no offer: the cloud learns of it from the new version.
func (m *Manager) send(st devicewire.OtaState) {
	if st.OfferID == "" {
		return
	}
	m.mu.Lock()
	m.lastSent = m.o.Now()
	m.mu.Unlock()
	if m.o.Send == nil || m.o.Send(st) != nil {
		m.mu.Lock()
		m.unsent = &st
		m.mu.Unlock()
		return
	}
	m.mu.Lock()
	if m.unsent != nil && m.unsent.OfferID == st.OfferID {
		m.unsent = nil
	}
	m.mu.Unlock()
}

// resend reports what the cloud missed: the last undelivered state, or the
// update in progress.
func (m *Manager) resend() {
	m.mu.Lock()
	st := m.unsent
	if m.cur != nil && m.cur.Offer.OfferID != "" {
		s := stateOf(m.cur)
		st = &s
	}
	m.mu.Unlock()
	if st != nil {
		m.send(*st)
	}
}

// save writes the current job to job.json. It writes with m.mu held, so it
// can't land after finish or abandonLocked has removed the file.
func (m *Manager) save() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cur == nil {
		return nil
	}
	b, err := json.Marshal(m.cur)
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(filepath.Join(m.o.Dir, jobFile), b, 0o600)
}

// String is for logs.
func (s Status) String() string {
	return fmt.Sprintf("%s %s %.0f%%", s.Phase, s.Version, s.Progress*100)
}
