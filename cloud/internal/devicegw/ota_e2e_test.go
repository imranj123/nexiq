package devicegw_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/devicegw"
	"github.com/nexiq/signage/cloud/internal/devicegw/devicetest"
	"github.com/nexiq/signage/cloud/internal/jobs"
	"github.com/nexiq/signage/cloud/internal/storage/storagetest"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

// bundle fetches an offer's bundle as nexiqd does: through the gateway,
// which redirects to the bucket. It returns the status and, on success,
// the body's sha256.
func bundle(t *testing.T, r *replica, d *devicetest.Device, offerID string) (int, string) {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, r.srv.URL+"/v1/device/ota/"+offerID+"/bundle", nil)
	req.Header.Set("Authorization", "Bearer "+d.Welcome.AccessToken.Token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, ""
	}
	h := sha256.New()
	if _, err := io.Copy(h, res.Body); err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, hex.EncodeToString(h.Sum(nil))
}

// P10's done-when: a staged rollout of a release that doesn't boot, over a
// simulated fleet. Screens take their offer, download and check the bundle,
// install it, restart, and come back on their old slot. The rollout halts
// on its own before it reaches the whole fleet; screens still working
// through it are told to stop and can no longer fetch the bundle; nothing
// more is offered.
func TestABrokenReleaseHaltsItsRolloutAcrossAFleet(t *testing.T) {
	c := newCluster(t)
	objects := storagetest.New(t)
	r := c.replica(t, "gw-1", func(o *devicegw.Options) { o.Objects = objects })
	ctx := context.Background()

	const fleet = 30
	screens := map[string]*devicetest.Device{}
	for range fleet {
		d := updatable(t, r, "2026.9.0")
		screens[d.ID] = d
	}
	for _, d := range screens {
		eventually(t, "presence", func() bool { return c.online(t, d.ID) })
	}

	rel := release(t, c.store, objects, "2026.10.0", store.ChannelStable)
	ro, err := c.store.CreateRollout(ctx, store.NewRollout{
		ReleaseID: rel.ID, Stages: []int32{5, 50, 100}, SoakSeconds: 600,
		MaxFailureRate: 0.05, MaxRollbackRate: 0.02, MinSample: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	engine := &jobs.OTA{Store: c.store, Devices: c.bus, Log: slog.New(slog.DiscardHandler), Now: func() time.Time { return now }}

	offers := map[string]devicewire.OtaOffer{} // by screen
	var open []string                          // screens holding an offer they haven't finished
	finished := 0
	for round := 0; ; round++ {
		if err := engine.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		got, err := c.store.RolloutByID(ctx, ro.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status == store.RolloutHalted {
			if got.HaltedReason == "" || got.Percent() == 100 {
				t.Fatalf("halted at %d%%: %q", got.Percent(), got.HaltedReason)
			}
			break
		}
		if got.Percent() == 100 || round > 5 {
			t.Fatalf("the broken release reached %d%% (%s) after %d rollbacks", got.Percent(), got.Status, finished)
		}

		// This round's new offers.
		rows, err := c.pool.Query(ctx, `SELECT device_id FROM ota_attempts WHERE rollout_id = $1`, ro.ID)
		if err != nil {
			t.Fatal(err)
		}
		var fresh []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			if _, seen := offers[id]; !seen {
				fresh = append(fresh, id)
			}
		}
		rows.Close()
		for _, id := range fresh {
			d := screens[id]
			var o devicewire.OtaOffer
			d.Expect(devicewire.TypeOtaOffer, &o)
			offers[id] = o
			d.Send(devicewire.TypeOtaState, devicewire.OtaState{OfferID: o.OfferID, Phase: "downloading", Progress: 0})
			status, sum := bundle(t, r, d, o.OfferID)
			if status != http.StatusOK || sum != o.Bundle.SHA256 {
				t.Fatalf("%s fetched %d %s, offered %s", id, status, sum, o.Bundle.SHA256)
			}
			// One failure in the first stage, the rest once it widens; any
			// beyond the minimum sample are still downloading at the halt.
			if finished >= ro.MinSample || round == 0 && finished >= 1 {
				open = append(open, id)
				continue
			}
			for _, phase := range []string{"verifying", "installing", "reboot_pending"} {
				d.Send(devicewire.TypeOtaState, devicewire.OtaState{OfferID: o.OfferID, Phase: phase})
			}
			// Restarted into the new slot, which didn't come up: back on A.
			d.Send(devicewire.TypeOtaState, devicewire.OtaState{OfferID: o.OfferID, Phase: "rolled_back", Slot: "A", ErrorCode: "health_gate"})
			finished++
		}
		want := finished
		eventually(t, "the reports to be recorded", func() bool {
			return count(t, c.pool, `SELECT count(*) FROM ota_attempts WHERE rollout_id = $1 AND phase = 'rolled_back'`, ro.ID) == want
		})
		now = now.Add(11 * time.Minute) // past the stage's soak
	}

	if finished < ro.MinSample {
		t.Fatalf("halted on %d rollbacks, below the minimum sample", finished)
	}
	if len(open) == 0 {
		t.Fatal("no screen was still working through the rollout at the halt")
	}
	if len(offers) >= fleet {
		t.Fatalf("every screen was offered the broken release")
	}
	// Screens still downloading are told to stop, and the bucket is closed to them.
	for _, id := range open {
		var cancel devicewire.OtaCancel
		screens[id].Expect(devicewire.TypeOtaCancel, &cancel)
		if cancel.OfferID != offers[id].OfferID {
			t.Fatalf("%s: cancelled %q, want %q", id, cancel.OfferID, offers[id].OfferID)
		}
		if status, _ := bundle(t, r, screens[id], offers[id].OfferID); status != http.StatusGone {
			t.Fatalf("%s fetched a withdrawn bundle: %d", id, status)
		}
	}
	// A halted rollout offers nothing more, however long it waits.
	now = now.Add(24 * time.Hour)
	if err := engine.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, c.pool, `SELECT count(*) FROM ota_attempts WHERE rollout_id = $1`, ro.ID); n != len(offers) {
		t.Fatalf("%d attempts after the halt, %d before", n, len(offers))
	}
	counts, err := c.store.RolloutCountsOf(ctx, ro.ID)
	if err != nil {
		t.Fatal(err)
	}
	if counts.RolledBack != finished || counts.Cancelled != len(open) {
		t.Fatalf("counts %+v; %d rolled back, %d withdrawn", counts, finished, len(open))
	}
}
