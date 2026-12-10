package devicegw_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/devicegw"
	"github.com/nexiq/signage/cloud/internal/devicegw/devicetest"
	"github.com/nexiq/signage/cloud/internal/jobs"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/storage/storagetest"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

const compatible = "nexiq-signage-rpi4_64"

// updatable connects a screen that can take updates, running version.
func updatable(t *testing.T, r *replica, version string) *devicetest.Device {
	t.Helper()
	d := devicetest.New(t)
	if err := d.Connect(r.url, func(h *devicewire.Hello) {
		h.Compatible = compatible
		h.Capabilities = append(h.Capabilities, "ota")
		h.Versions.OS = version
	}); err != nil {
		t.Fatal(err)
	}
	return d
}

// release stores a ready release with its bundle.
func release(t *testing.T, s *store.Store, objects *storage.Store, version, channel string) *store.Release {
	t.Helper()
	ctx := context.Background()
	body := []byte("a signed bundle of " + version)
	key := "ota/" + compatible + "/" + version + ".raucb"
	if objects != nil {
		if err := objects.Put(ctx, key, bytes.NewReader(body), int64(len(body)), "application/octet-stream"); err != nil {
			t.Fatal(err)
		}
	}
	rel, err := s.CreateRelease(ctx, store.NewRelease{
		Version: version, Compatible: compatible, Channel: channel, BundleKey: key, DeclaredSize: int64(len(body)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.MarkReleaseVerifying(ctx, rel.ID); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	rel, err = s.MarkReleaseReady(ctx, rel.ID, hex.EncodeToString(sum[:]), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	return rel
}

// A broken release: screens roll back, the rollout halts on its own, and
// the screens still working through it are told to stop.
func TestARolloutHaltsOnRollbacksAndWithdrawsItsOffers(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-1")
	ctx := context.Background()
	var screens []*devicetest.Device
	for range 6 {
		screens = append(screens, updatable(t, r, "2026.9.0"))
	}
	// Up to date, and unable to update: never offered.
	current := updatable(t, r, "2026.10.0")
	old := devicetest.New(t).MustConnect(r.url)
	for _, d := range append(screens, current, old) {
		eventually(t, "presence", func() bool { return c.online(t, d.ID) })
	}

	rel := release(t, c.store, nil, "2026.10.0", store.ChannelStable)
	ro, err := c.store.CreateRollout(ctx, store.NewRollout{
		ReleaseID: rel.ID, Stages: []int32{100}, SoakSeconds: 3600, MaxFailureRate: 0.05, MaxRollbackRate: 0.02, MinSample: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.store.CreateRollout(ctx, store.NewRollout{ReleaseID: rel.ID, Stages: []int32{100}}); !errors.Is(err, store.ErrRolloutActive) {
		t.Fatalf("second rollout: %v", err)
	}
	engine := &jobs.OTA{Store: c.store, Devices: c.bus, Log: slog.New(slog.DiscardHandler)}
	if err := engine.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	offers := map[string]devicewire.OtaOffer{}
	for _, d := range screens {
		var o devicewire.OtaOffer
		d.Expect(devicewire.TypeOtaOffer, &o)
		if o.Version != "2026.10.0" || o.Compatible != compatible || o.Bundle.SHA256 != rel.SHA256 || o.Channel != "stable" {
			t.Fatalf("offer %+v", o)
		}
		offers[d.ID] = o
	}
	// A second tick offers nothing new.
	if err := engine.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, c.pool, `SELECT count(*) FROM ota_attempts WHERE rollout_id = $1`, ro.ID); n != len(screens) {
		t.Fatalf("%d attempts, want %d", n, len(screens))
	}

	// Three screens try it and come back on their old slot.
	for _, d := range screens[:3] {
		o := offers[d.ID]
		d.Send(devicewire.TypeOtaState, devicewire.OtaState{OfferID: o.OfferID, Phase: "downloading", Progress: 0.5})
		d.Send(devicewire.TypeOtaState, devicewire.OtaState{OfferID: o.OfferID, Phase: "rolled_back", Slot: "A"})
	}
	eventually(t, "the rollbacks to be recorded", func() bool {
		return count(t, c.pool, `SELECT count(*) FROM ota_attempts WHERE phase = 'rolled_back'`) == 3
	})
	if err := engine.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := c.store.RolloutByID(ctx, ro.ID)
	if err != nil || got.Status != store.RolloutHalted || got.HaltedReason == "" {
		t.Fatalf("rollout: %+v %v", got, err)
	}
	// The others are told to stop.
	for _, d := range screens[3:] {
		var cancel devicewire.OtaCancel
		d.Expect(devicewire.TypeOtaCancel, &cancel)
		if cancel.OfferID != offers[d.ID].OfferID {
			t.Fatalf("cancelled %q, want %q", cancel.OfferID, offers[d.ID].OfferID)
		}
	}
	// A late report about a withdrawn offer is answered with a cancel.
	late := screens[4]
	late.Send(devicewire.TypeOtaState, devicewire.OtaState{OfferID: offers[late.ID].OfferID, Phase: "downloading", Progress: 0.2})
	var again devicewire.OtaCancel
	late.Expect(devicewire.TypeOtaCancel, &again)
	counts, _ := c.store.RolloutCountsOf(ctx, ro.ID)
	if counts.RolledBack != 3 || counts.Cancelled != 3 {
		t.Fatalf("counts %+v", counts)
	}
}

// A stage reaches its share of the fleet, and the next stage follows once
// the soak time is up.
func TestStagesWidenAfterTheirSoak(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-1")
	ctx := context.Background()
	for range 12 {
		d := updatable(t, r, "2026.9.0")
		eventually(t, "presence", func() bool { return c.online(t, d.ID) })
	}
	rel := release(t, c.store, nil, "2026.10.0", store.ChannelStable)
	ro, err := c.store.CreateRollout(ctx, store.NewRollout{
		ReleaseID: rel.ID, Stages: []int32{1, 100}, SoakSeconds: 600, MaxFailureRate: 0.5, MaxRollbackRate: 0.5, MinSample: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	engine := &jobs.OTA{Store: c.store, Devices: c.bus, Log: slog.New(slog.DiscardHandler), Now: func() time.Time { return now }}
	if err := engine.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	first := count(t, c.pool, `SELECT count(*) FROM ota_attempts WHERE rollout_id = $1`, ro.ID)
	if first > 3 {
		t.Fatalf("the 1%% stage reached %d of 12", first)
	}
	now = now.Add(11 * time.Minute)
	if err := engine.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.store.RolloutByID(ctx, ro.ID); got.Percent() != 100 {
		t.Fatalf("stage %d (%d%%)", got.Stage, got.Percent())
	}
	if n := count(t, c.pool, `SELECT count(*) FROM ota_attempts WHERE rollout_id = $1`, ro.ID); n != 12 {
		t.Fatalf("after widening: %d of 12", n)
	}
}

func TestTheBundleIsForTheOfferedScreenOnly(t *testing.T) {
	c := newCluster(t)
	objects := storagetest.New(t)
	r := c.replica(t, "gw-1", func(o *devicegw.Options) { o.Objects = objects })
	ctx := context.Background()
	d := updatable(t, r, "2026.9.0")
	other := updatable(t, r, "2026.9.0")
	rel := release(t, c.store, objects, "2026.10.0", store.ChannelStable)
	a, err := c.store.CreateAttempt(ctx, store.Attempt{ReleaseID: rel.ID, DeviceID: d.ID})
	if err != nil {
		t.Fatal(err)
	}
	get := func(dev *devicetest.Device, offer string) *http.Response {
		t.Helper()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.srv.URL+"/v1/device/ota/"+offer+"/bundle", nil)
		req.Header.Set("Authorization", "Bearer "+dev.Welcome.AccessToken.Token)
		res, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res
	}
	if res := get(d, a.OfferID); res.StatusCode != http.StatusFound || res.Header.Get("Location") == "" {
		t.Fatalf("bundle: %d", res.StatusCode)
	}
	if res := get(other, a.OfferID); res.StatusCode != http.StatusNotFound {
		t.Fatalf("another screen: %d", res.StatusCode)
	}
	if _, err := c.store.CancelAttempt(ctx, a.OfferID); err != nil {
		t.Fatal(err)
	}
	if res := get(d, a.OfferID); res.StatusCode != http.StatusGone {
		t.Fatalf("withdrawn offer: %d", res.StatusCode)
	}
	// One open update at a time per screen.
	if _, err := c.store.CreateAttempt(ctx, store.Attempt{ReleaseID: rel.ID, DeviceID: other.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.store.CreateAttempt(ctx, store.Attempt{ReleaseID: rel.ID, DeviceID: other.ID}); !errors.Is(err, store.ErrUpdateInProgress) {
		t.Fatalf("second open attempt: %v", err)
	}
}

// A rollout that reached 100% and soaked keeps offering until a newer one
// replaces it.
func TestANewRolloutReplacesOneThatFinishedItsStages(t *testing.T) {
	c := newCluster(t)
	ctx := context.Background()
	first := release(t, c.store, nil, "2026.10.0", store.ChannelStable)
	old, err := c.store.CreateRollout(ctx, store.NewRollout{ReleaseID: first.ID, Stages: []int32{100}, SoakSeconds: 0})
	if err != nil {
		t.Fatal(err)
	}
	next := release(t, c.store, nil, "2026.11.0", store.ChannelStable)
	if _, err := c.store.CreateRollout(ctx, store.NewRollout{ReleaseID: next.ID, Stages: []int32{1, 100}, SoakSeconds: 3600}); err != nil {
		t.Fatalf("replacing a finished rollout: %v", err)
	}
	if got, _ := c.store.RolloutByID(ctx, old.ID); got.Status != store.RolloutCompleted {
		t.Fatalf("the old rollout is %s", got.Status)
	}
	third := release(t, c.store, nil, "2026.12.0", store.ChannelStable)
	if _, err := c.store.CreateRollout(ctx, store.NewRollout{ReleaseID: third.ID}); !errors.Is(err, store.ErrRolloutActive) {
		t.Fatalf("replacing one still staging: %v", err)
	}
}

// A screen says why an update failed; the attempt keeps it for the phone.
// Only its journal knew "Failed creating mount path" on the first Pi 3s.
func TestAFailedUpdateKeepsTheScreensReason(t *testing.T) {
	c := newCluster(t)
	objects := storagetest.New(t)
	r := c.replica(t, "gw-1", func(o *devicegw.Options) { o.Objects = objects })
	ctx := context.Background()
	d := updatable(t, r, "2026.9.0")
	rel := release(t, c.store, objects, "2026.10.0", store.ChannelStable)
	a, err := c.store.CreateAttempt(ctx, store.Attempt{ReleaseID: rel.ID, DeviceID: d.ID})
	if err != nil {
		t.Fatal(err)
	}
	why := "Failed mounting bundle: Failed creating mount path '/mnt/rauc/bundle': Read-only file system"
	d.Send(devicewire.TypeOtaState, devicewire.OtaState{OfferID: a.OfferID, Phase: "failed", ErrorCode: "install_failed", Error: why})
	eventually(t, "the failure", func() bool {
		got, err := c.store.AttemptByOffer(ctx, a.OfferID)
		return err == nil && got.Phase == "failed"
	})
	got, _ := c.store.AttemptByOffer(ctx, a.OfferID)
	if got.ErrorCode != "install_failed" || got.Error != why {
		t.Fatalf("attempt %+v", got)
	}
}

func TestRescueDiscoveryRequiresApprovalAndExactBoardChannel(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-rescue")
	d := devicetest.New(t)
	if err := d.Connect(r.url, func(h *devicewire.Hello) { h.Slot = "recovery"; h.Compatible = compatible; h.Versions.OS = "recovery" }); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	fetch := func() (*http.Response, devicewire.OtaOffer) {
		req, _ := http.NewRequest(http.MethodGet, r.srv.URL+"/v1/device/recovery/offer", nil)
		req.Header.Set("Authorization", "Bearer "+d.Welcome.AccessToken.Token)
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var offer devicewire.OtaOffer
		if response.StatusCode == http.StatusOK {
			if err = json.NewDecoder(response.Body).Decode(&offer); err != nil {
				t.Fatal(err)
			}
		}
		return response, offer
	}
	// Ready is not rescue-approved. Newer beta must not leak into stable.
	release(t, c.store, nil, "9.0.0", "stable")
	beta := release(t, c.store, nil, "8.0.0", "beta")
	if _, err := c.store.ApproveRescue(ctx, beta.ID, "", true); err != nil {
		t.Fatal(err)
	}
	if res, _ := fetch(); res.StatusCode != http.StatusNoContent {
		t.Fatalf("unapproved rescue: %d", res.StatusCode)
	}
	older := release(t, c.store, nil, "1.2.0", "stable")
	newer := release(t, c.store, nil, "1.10.0", "stable")
	for _, rel := range []*store.Release{older, newer} {
		if _, err := c.store.ApproveRescue(ctx, rel.ID, "", true); err != nil {
			t.Fatal(err)
		}
	}
	res, offer := fetch()
	if res.StatusCode != http.StatusOK || offer.Version != "1.10.0" || !offer.Recovery || !offer.Mandatory || offer.Compatible != compatible {
		t.Fatalf("approved rescue: %d %+v", res.StatusCode, offer)
	}
	_, same := fetch()
	if same.OfferID != offer.OfferID {
		t.Fatal("reconnect discovery did not resume the existing offer")
	}
	rollout, err := c.store.CreateRollout(ctx, store.NewRollout{ReleaseID: newer.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.pool.Exec(ctx, `UPDATE ota_rollouts SET status='halted' WHERE id=$1`, rollout.ID); err != nil {
		t.Fatal(err)
	}
	_, fallback := fetch()
	if fallback.Version != "1.2.0" || fallback.OfferID == offer.OfferID {
		t.Fatalf("halted release was reused: %+v", fallback)
	}
	if eligible, err := c.store.RescueEligible(ctx, newer.ID); err != nil || eligible {
		t.Fatal("halted rescue remains downloadable")
	}
	if _, err = c.store.YankRelease(ctx, older.ID); err != nil {
		t.Fatal(err)
	}
	if res, _ = fetch(); res.StatusCode != http.StatusNoContent {
		t.Fatal("withdrawn rescue remains discoverable")
	}
	if _, err = c.store.ApproveRescue(ctx, newer.ID, "", true); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("halted release could be reapproved")
	}
}

func TestPublicRescueExposesOnlyApprovedFirmware(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "public-rescue")
	rel := release(t, c.store, nil, "2.0.0", "stable")
	get := func(path string) (int, map[string]any) {
		res, err := http.Get(r.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var body map[string]any
		if res.StatusCode == http.StatusOK {
			if err = json.NewDecoder(res.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
		}
		return res.StatusCode, body
	}
	path := "/v1/rescue/" + compatible + "/stable/offer"
	if status, _ := get(path); status != 204 {
		t.Fatal("unapproved public firmware exposed")
	}
	if _, err := c.store.ApproveRescue(context.Background(), rel.ID, "", true); err != nil {
		t.Fatal(err)
	}
	status, body := get(path)
	if status != 200 || body["offer_id"] != rel.ID || body["recovery"] != true {
		t.Fatalf("firmware metadata %d %v", status, body)
	}
	for key := range body {
		switch key {
		case "offer_id", "recovery", "version", "channel", "compatible", "mandatory", "bundle":
		default:
			t.Fatalf("public recovery leaks unexpected field %s", key)
		}
	}
	if count(t, c.pool, `SELECT count(*) FROM ota_attempts`) != 0 {
		t.Fatal("anonymous recovery created device attempts")
	}
	if status, _ = get("/v1/rescue/nexiq-signage-cm5/stable/offer"); status != 204 {
		t.Fatal("wrong-board rescue exposed")
	}
	if _, err := c.store.ApproveRescue(context.Background(), rel.ID, "", false); err != nil {
		t.Fatal(err)
	}
	if status, _ = get("/v1/rescue/releases/" + rel.ID + "/bundle"); status != 404 {
		t.Fatal("withdrawn public bundle remains downloadable")
	}
}
