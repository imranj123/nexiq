package ota

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/hal/fake"
	"github.com/nexiq/signage/daemon/internal/slot"
	"github.com/nexiq/signage/protocol/devicewire"
)

const compat = "nexiq-signage-rpi4_64"

// cloud serves one bundle at /v1/device/ota/{offer}/bundle, like the cloud
// behind its redirect.
type cloud struct {
	srv    *httptest.Server
	body   []byte
	gone   atomic.Bool
	drop   atomic.Int64 // serve only this many bytes once, then cut
	ranges []string
	mu     sync.Mutex
}

func newCloud(t *testing.T, body []byte) *cloud {
	t.Helper()
	c := &cloud{body: body}
	c.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if c.gone.Load() {
			w.WriteHeader(http.StatusGone)
			return
		}
		c.mu.Lock()
		c.ranges = append(c.ranges, r.Header.Get("Range"))
		c.mu.Unlock()
		start := int64(0)
		if rg := r.Header.Get("Range"); rg != "" {
			start, _ = strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(rg, "bytes="), "-"), 10, 64)
			w.Header().Set("Content-Range", "bytes "+strconv.FormatInt(start, 10)+"-/"+strconv.Itoa(len(c.body)))
			w.WriteHeader(http.StatusPartialContent)
		}
		rest := c.body[start:]
		if n := c.drop.Swap(0); n > 0 && n < int64(len(rest)) {
			w.Header().Set("Content-Length", strconv.Itoa(len(rest)))
			_, _ = w.Write(rest[:n])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			panic(http.ErrAbortHandler) // the connection breaks
		}
		_, _ = w.Write(rest)
	}))
	t.Cleanup(c.srv.Close)
	return c
}

type rig struct {
	t       *testing.T
	m       *Manager
	dir     string
	results *slot.Store
	power   *fake.Power
	cloud   *cloud
	now     time.Time
	loc     *time.Location

	mu       sync.Mutex
	sent     []devicewire.OtaState
	shown    []*Status
	rebooted int
	online   bool
}

func newRig(t *testing.T, body []byte, bootID string, edit ...func(*Options)) *rig {
	t.Helper()
	r := &rig{
		t: t, dir: t.TempDir(), power: &fake.Power{Updates: true}, now: time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC),
		loc: time.UTC, online: true,
	}
	r.results = &slot.Store{Dir: filepath.Join(r.dir, "system")}
	if body != nil {
		r.cloud = newCloud(t, body)
	}
	r.open(bootID, edit...)
	return r
}

func (r *rig) open(bootID string, edit ...func(*Options)) {
	r.t.Helper()
	o := Options{
		Dir: filepath.Join(r.dir, "ota"), Updater: r.power, Compatible: compat, OSVersion: "2026.9.0",
		BootID: bootID, Slot: "A", Results: r.results,
		Source: func() (string, string) {
			r.mu.Lock()
			defer r.mu.Unlock()
			if !r.online || r.cloud == nil {
				return "", ""
			}
			return r.cloud.srv.URL, "tok"
		},
		Send: func(st devicewire.OtaState) error {
			r.mu.Lock()
			defer r.mu.Unlock()
			if !r.online {
				return errors.New("offline")
			}
			r.sent = append(r.sent, st)
			return nil
		},
		Publish: func(s *Status) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.shown = append(r.shown, s)
		},
		Reboot: func() error {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.rebooted++
			return nil
		},
		Location: func() *time.Location { return r.loc },
		Now: func() time.Time {
			r.mu.Lock()
			defer r.mu.Unlock()
			return r.now
		},
		Log: slog.New(slog.DiscardHandler), Retry: 10 * time.Millisecond, Poll: 20 * time.Millisecond,
	}
	for _, e := range edit {
		e(&o)
	}
	m, err := New(o)
	if err != nil {
		r.t.Fatal(err)
	}
	r.m = m
}

// run works the manager in the background until the test ends, or until
// the returned stop (a reboot) is called.
func (r *rig) run() (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.m.Run(ctx); close(done) }()
	var once sync.Once
	stop = func() { once.Do(func() { cancel(); <-done }) }
	r.t.Cleanup(stop)
	return stop
}

func (r *rig) phases() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, s := range r.sent {
		if len(out) == 0 || out[len(out)-1] != s.Phase {
			out = append(out, s.Phase)
		}
	}
	return out
}

func (r *rig) last() devicewire.OtaState {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.sent) == 0 {
		return devicewire.OtaState{}
	}
	return r.sent[len(r.sent)-1]
}

func (r *rig) eventually(what string, ok func() bool) {
	r.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	r.t.Fatalf("timed out waiting for %s; sent %v", what, r.phases())
}

func offerFor(body []byte, id string) devicewire.OtaOffer {
	sum := sha256.Sum256(body)
	return devicewire.OtaOffer{
		OfferID: id, Version: "2026.10.0", Channel: "stable", Compatible: compat,
		Bundle: devicewire.Bundle{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body))},
	}
}

func bundle(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i * 7)
	}
	return b
}

// The whole way: offered, downloaded, installed, rebooted, confirmed.
func TestAnUpdateInstallsRebootsAndIsConfirmed(t *testing.T) {
	body := bundle(3<<20 + 17)
	r := newRig(t, body, "boot-1")
	reboot := r.run()
	r.m.Offer(offerFor(body, "ota_1"))
	r.eventually("the reboot", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.rebooted == 1
	})
	want := []string{Offered, Downloading, Verifying, Installing, RebootPending}
	if got := r.phases(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("phases %v, want %v", got, want)
	}
	if len(r.power.Installs()) != 1 || !strings.HasSuffix(r.power.Installs()[0], ".raucb") {
		t.Fatalf("installed %v", r.power.Installs())
	}
	if _, err := os.Stat(r.power.Installs()[0]); !os.IsNotExist(err) {
		t.Fatal("the installed bundle was kept")
	}

	// The next boot: on trial until the gate confirms it.
	reboot()
	if err := r.results.SetTrial(slot.Trial{Slot: "B", Version: "2026.10.0"}); err != nil {
		t.Fatal(err)
	}
	r.open("boot-2")
	if s := r.m.Status(); s == nil || s.Phase != Confirming || s.OfferID != "ota_1" {
		t.Fatalf("after the reboot: %+v", s)
	}
	r.run()
	r.m.Online()
	r.eventually("confirming to be reported", func() bool { return r.last().Phase == Confirming })
	if err := r.results.SetResult(slot.Result{Version: "2026.10.0", Slot: "B", Outcome: slot.Succeeded, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	_ = r.results.ClearTrial()
	r.eventually("success", func() bool { return r.last().Phase == Succeeded })
	if st := r.last(); st.OfferID != "ota_1" || st.Slot != "B" {
		t.Fatalf("success report %+v", st)
	}
	if r.m.Status() != nil {
		t.Fatal("the update is still in progress")
	}
	if _, err := os.Stat(filepath.Join(r.dir, "ota", jobFile)); !os.IsNotExist(err) {
		t.Fatal("job.json survived the update")
	}
}

// The new slot never confirmed; the bootloader went back to the old one.
func TestARollbackIsReportedAgainstTheOffer(t *testing.T) {
	body := bundle(1 << 20)
	r := newRig(t, body, "boot-1")
	reboot := r.run()
	r.m.Offer(offerFor(body, "ota_2"))
	r.eventually("the reboot", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.rebooted == 1
	})
	reboot()
	if err := r.results.SetResult(slot.Result{Version: "2026.10.0", Slot: "B", Outcome: slot.RolledBack, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	r.open("boot-2")
	r.run()
	r.eventually("the rollback", func() bool { return r.last().Phase == RolledBack })
	if st := r.last(); st.OfferID != "ota_2" || st.ErrorCode != "rolled_back" {
		t.Fatalf("report %+v", st)
	}
}

// A dropped connection resumes where it stopped, with a Range request.
func TestADownloadResumesAfterTheConnectionDrops(t *testing.T) {
	body := bundle(5 << 20)
	r := newRig(t, body, "boot-1")
	r.cloud.drop.Store(2 << 20)
	r.run()
	r.m.Offer(offerFor(body, "ota_3"))
	r.eventually("the install", func() bool { return len(r.power.Installs()) == 1 })
	r.cloud.mu.Lock()
	ranges := append([]string(nil), r.cloud.ranges...)
	r.cloud.mu.Unlock()
	if len(ranges) < 2 || ranges[0] != "" || !strings.HasPrefix(ranges[len(ranges)-1], "bytes=") {
		t.Fatalf("requests %q: the second should resume", ranges)
	}
}

func TestADamagedBundleIsFetchedAgainThenRefused(t *testing.T) {
	body := bundle(1 << 20)
	r := newRig(t, body, "boot-1")
	o := offerFor(body, "ota_4")
	o.Bundle.SHA256 = strings.Repeat("ab", 32) // what the cloud serves never matches
	r.run()
	r.m.Offer(o)
	r.eventually("the failure", func() bool { return r.last().Phase == Failed })
	// The reason goes with the code, so the phone can say why.
	if st := r.last(); st.ErrorCode != ErrChecksum || st.Error == "" {
		t.Fatalf("report %+v", st)
	}
	if len(r.power.Installs()) != 0 {
		t.Fatal("a damaged bundle was installed")
	}
}

func TestCancellingStopsTheDownload(t *testing.T) {
	body := bundle(2 << 20)
	r := newRig(t, body, "boot-1")
	r.mu.Lock()
	r.online = false // the offer arrives, then the link drops before it downloads
	r.mu.Unlock()
	r.run()
	r.m.Offer(offerFor(body, "ota_5"))
	time.Sleep(50 * time.Millisecond)
	r.mu.Lock()
	r.online = true
	r.mu.Unlock()
	r.m.Cancel("ota_5")
	r.eventually("cancelled", func() bool { return r.last().Phase == Cancelled })
	if r.m.Status() != nil {
		t.Fatal("still in progress")
	}
	matches, _ := filepath.Glob(filepath.Join(r.dir, "ota", "*.raucb*"))
	if len(matches) != 0 {
		t.Fatalf("files left: %v", matches)
	}
}

func TestAnUpdateWaitsForItsWindowAndForLater(t *testing.T) {
	body := bundle(1 << 20)
	r := newRig(t, body, "boot-1")
	o := offerFor(body, "ota_6")
	o.Window = &devicewire.Window{Start: "02:00", End: "05:00"}
	r.run()
	r.m.Offer(o)
	r.eventually("deferred", func() bool { return r.last().Phase == Deferred })
	s := r.m.Status()
	if s.DeferredUntil == nil || !s.DeferredUntil.Equal(time.Date(2026, 9, 28, 2, 0, 0, 0, time.UTC)) {
		t.Fatalf("deferred until %v", s.DeferredUntil)
	}
	if len(r.power.Installs()) != 0 {
		t.Fatal("installed outside its window")
	}
	// "Later" on the TV puts it off a day, past tonight's window.
	r.m.Choose(false)
	r.mu.Lock()
	r.now = time.Date(2026, 9, 28, 3, 0, 0, 0, time.UTC)
	r.mu.Unlock()
	time.Sleep(60 * time.Millisecond)
	if len(r.power.Installs()) != 0 {
		t.Fatal("installed despite Later")
	}
	r.m.Choose(true)
	r.eventually("the install in the window", func() bool { return len(r.power.Installs()) == 1 })
}

func TestOffersThisScreenCantTakeAreRefused(t *testing.T) {
	body := bundle(1024)
	r := newRig(t, body, "boot-1")
	o := offerFor(body, "ota_7")
	o.Compatible = "nexiq-signage-rpi5"
	r.m.Offer(o)
	if st := r.last(); st.Phase != Failed || st.ErrorCode != ErrIncompatible {
		t.Fatalf("incompatible: %+v", st)
	}
	u := newRig(t, body, "boot-1", func(o *Options) { o.Compatible = "" })
	u.m.Offer(offerFor(body, "ota_8"))
	if st := u.last(); st.Phase != Failed || st.ErrorCode != ErrUnsupported {
		t.Fatalf("unsupported: %+v", st)
	}
}

func TestAnOfferOlderThanTheSystemIsRefusedBeforeDownloading(t *testing.T) {
	body := bundle(1024)
	r := newRig(t, body, "boot-1", func(o *Options) { o.OSVersion = "2026.11.0" })
	r.m.Offer(offerFor(body, "ota_10")) // 2026.10.0
	if st := r.last(); st.Phase != Failed || st.ErrorCode != ErrNotNewer {
		t.Fatalf("older: %+v", st)
	}
	if r.m.Status() != nil {
		t.Fatal("a refused offer starts no update")
	}
}

func TestAWithdrawnOfferStops(t *testing.T) {
	body := bundle(1024)
	r := newRig(t, body, "boot-1")
	r.cloud.gone.Store(true)
	r.run()
	r.m.Offer(offerFor(body, "ota_9"))
	r.eventually("cancelled", func() bool { return r.last().Phase == Cancelled })
}

func TestWindows(t *testing.T) {
	loc := time.FixedZone("x", 3600)
	at := func(h, m int) time.Time { return time.Date(2026, 9, 27, h, m, 0, 0, loc) }
	for _, c := range []struct {
		start, end string
		now        time.Time
		inside     bool
		next       time.Time
	}{
		{"02:00", "05:00", at(3, 0), true, time.Time{}},
		{"02:00", "05:00", at(5, 0), false, at(2, 0).AddDate(0, 0, 1)},
		{"02:00", "05:00", at(1, 0), false, at(2, 0)},
		{"23:00", "02:00", at(23, 30), true, time.Time{}},
		{"23:00", "02:00", at(1, 30), true, time.Time{}},
		{"23:00", "02:00", at(12, 0), false, at(23, 0)},
		{"bad", "02:00", at(12, 0), true, time.Time{}},
	} {
		next, inside := windowAt(c.start, c.end, c.now, loc)
		if inside != c.inside || !next.Equal(c.next) {
			t.Errorf("%s–%s at %s: %v %v, want %v %v", c.start, c.end, c.now.Format("15:04"), inside, next, c.inside, c.next)
		}
	}
}

func TestAFailureReportsItsReasonWithinTheLimit(t *testing.T) {
	j := &job{Status: Status{Phase: Failed, ErrorCode: ErrInstall, Error: strings.Repeat("é", 400)}}
	st := stateOf(j)
	if n := len([]rune(st.Error)); n != 300 {
		t.Fatalf("reason of %d characters, want 300", n)
	}
	j.Status.Phase, j.Status.Error = Downloading, "stale"
	if st := stateOf(j); st.Error != "" {
		t.Fatalf("a running update carried a reason: %+v", st)
	}
}

// A version installed by nexiqd from before its post-install read the
// bundle's manifest records no version on the slot (RAUC 1.15 gives system
// handlers no RAUC_MF_VERSION). A confirmed slot running the offered version
// is still the update succeeding, not new_slot_not_booted as on a Pi 3.
func TestAConfirmedSlotWithNoRecordedVersionRunsTheOfferedOne(t *testing.T) {
	body := bundle(1 << 20)
	r := newRig(t, body, "boot-1")
	reboot := r.run()
	r.m.Offer(offerFor(body, "ota_1"))
	r.eventually("the reboot", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.rebooted == 1
	})
	reboot()
	if err := r.results.SetTrial(slot.Trial{Slot: "B"}); err != nil {
		t.Fatal(err)
	}
	r.open("boot-2", func(o *Options) { o.OSVersion = "2026.10.0" }) // what the offer carries
	r.run()
	r.m.Online()
	r.eventually("confirming to be reported", func() bool { return r.last().Phase == Confirming })
	if err := r.results.SetResult(slot.Result{Slot: "B", Outcome: slot.Succeeded, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	_ = r.results.ClearTrial()
	r.eventually("success", func() bool { return r.last().Phase == Succeeded })
}
