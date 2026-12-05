package devicegw_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/nexiq/signage/cloud/internal/devicebus"
	"github.com/nexiq/signage/cloud/internal/devicegw/devicetest"
	"github.com/nexiq/signage/protocol/devicewire"
)

func TestAMessageReachesTheReplicaHoldingTheSocket(t *testing.T) {
	c := newCluster(t)
	a, b := c.replica(t, "gw-a"), c.replica(t, "gw-b")
	d := devicetest.New(t)
	c.pairAndClaim(t, a, d, c.acme)
	d.Close()
	d.MustConnect(b.url)
	d.Expect(devicewire.TypeManifestAvailable, nil) // the check on connect
	eventually(t, "presence", func() bool { return c.online(t, d.ID) })

	ctx := context.Background()
	if err := c.bus.Deliver(ctx, d.ID, devicewire.TypeManifestAvailable, devicewire.ManifestAvailable{Version: 1, ETag: `"a"`}); err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	var m devicewire.ManifestAvailable
	d.Expect(devicewire.TypeManifestAvailable, &m)
	if m.Version != 1 {
		t.Fatalf("got %+v", m)
	}
	// Fire-and-forget sends arrive too, in order.
	for v := int64(2); v <= 4; v++ {
		if err := c.bus.Send(ctx, d.ID, devicewire.TypeManifestAvailable, devicewire.ManifestAvailable{Version: v, ETag: `"x"`}); err != nil {
			t.Fatal(err)
		}
	}
	for v := int64(2); v <= 4; v++ {
		d.Expect(devicewire.TypeManifestAvailable, &m)
		if m.Version != v {
			t.Fatalf("got version %d, want %d", m.Version, v)
		}
	}
}

func TestANewerSocketOnAnotherReplicaReplacesTheOld(t *testing.T) {
	c := newCluster(t)
	a, b := c.replica(t, "gw-a"), c.replica(t, "gw-b")
	d := devicetest.New(t)
	c.pairAndClaim(t, a, d, c.acme)
	eventually(t, "presence", func() bool { return c.online(t, d.ID) })

	// The same key connecting again from elsewhere (a restart the old socket
	// missed): the old one is closed.
	twin := devicetest.New(t)
	twin.Key, twin.SPKI, twin.ID, twin.BootID = d.Key, d.SPKI, d.ID, d.BootID
	twin.MustConnect(b.url)
	var r *devicetest.Refused
	if err := d.Ended(); !errors.As(err, &r) || r.Close != devicewire.CloseReplaced {
		t.Fatalf("old socket ended with %v, want %d", err, devicewire.CloseReplaced)
	}
	// The replaced socket's cleanup must not take the device offline.
	time.Sleep(100 * time.Millisecond)
	if !c.online(t, d.ID) {
		t.Fatal("device offline after reconnecting to another replica")
	}
	if err := c.bus.Deliver(context.Background(), d.ID, devicewire.TypeManifestAvailable, devicewire.ManifestAvailable{Version: 9, ETag: `"x"`}); err != nil {
		t.Fatalf("Deliver after the move: %v", err)
	}
	twin.Expect(devicewire.TypeManifestAvailable, nil)
}

func TestReleaseTellsTheDeviceAndClosesItsSocket(t *testing.T) {
	c := newCluster(t)
	a, b := c.replica(t, "gw-a"), c.replica(t, "gw-b")
	d := devicetest.New(t)
	c.pairAndClaim(t, a, d, c.acme)
	d.Close()
	d.MustConnect(b.url)
	eventually(t, "presence", func() bool { return c.online(t, d.ID) })

	if err := c.store.UnassignDevice(context.Background(), c.acme.ID, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := c.bus.Release(context.Background(), d.ID); err != nil {
		t.Fatal(err)
	}
	d.Expect(devicewire.TypeReleased, nil)
	d.Ended()
	eventually(t, "the device to go offline", func() bool { return !c.online(t, d.ID) })
	// It comes back as an unclaimed screen, with a code.
	d.MustConnect(a.url)
	if d.Welcome.State != devicewire.StateUnclaimed {
		t.Fatalf("welcome after release: %+v", d.Welcome)
	}
	d.Expect(devicewire.TypePairingCode, nil)
}

func TestNothingIsQueuedForAnOfflineDevice(t *testing.T) {
	c := newCluster(t)
	a := c.replica(t, "gw-a")
	d := devicetest.New(t)
	c.pairAndClaim(t, a, d, c.acme)
	d.Close()
	eventually(t, "the device to go offline", func() bool { return !c.online(t, d.ID) })
	start := time.Now()
	if err := c.bus.Deliver(context.Background(), d.ID, devicewire.TypeManifestAvailable, devicewire.ManifestAvailable{Version: 1, ETag: `"x"`}); !errors.Is(err, devicebus.ErrOffline) {
		t.Fatalf("Deliver = %v, want ErrOffline", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("an offline device made the sender wait")
	}
	if n := count(t, c.pool, `SELECT count(*) FROM device_outbox WHERE device_id = $1 AND claimed_at IS NULL AND expires_at > now()`, d.ID); n != 0 {
		t.Fatalf("%d messages queued for an offline device", n)
	}
}

func TestPresenceEndsWithTheReplicasHeartbeat(t *testing.T) {
	c := newCluster(t)
	a := c.replica(t, "gw-a")
	d := devicetest.New(t).MustConnect(a.url)
	eventually(t, "presence", func() bool { return c.online(t, d.ID) })
	// gw-a stops heartbeating (it crashed without closing anything).
	if _, err := c.pool.Exec(context.Background(),
		`UPDATE gateway_instances SET seen_at = now() - interval '5 minutes' WHERE instance_id = 'gw-a'`); err != nil {
		t.Fatal(err)
	}
	if c.online(t, d.ID) {
		t.Fatal("a device on a dead replica is still online")
	}
}

func TestDrainAsksDevicesToComeBackLater(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-draining")
	d := devicetest.New(t).MustConnect(r.url)
	eventually(t, "presence", func() bool { return c.online(t, d.ID) })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go r.hub.Drain(ctx, 50*time.Millisecond)

	var g devicewire.Goaway
	d.Expect(devicewire.TypeGoaway, &g)
	if g.ReconnectAfterMS < 0 || g.ReconnectAfterMS > 5000 {
		t.Fatalf("goaway %+v", g)
	}
	var ref *devicetest.Refused
	if err := d.Ended(); !errors.As(err, &ref) || ref.Close != websocket.CloseServiceRestart {
		t.Fatalf("socket ended with %v, want 1012", err)
	}
	eventually(t, "the replica to unregister", func() bool {
		return count(t, c.pool, `SELECT count(*) FROM gateway_instances WHERE instance_id = 'gw-draining'`) == 0
	})
	if c.online(t, d.ID) {
		t.Fatal("a drained device is still online")
	}
	// A draining replica refuses new sockets so they go elsewhere.
	wantRefused(t, d.Connect(r.url, nil), 503, 0)
}

func TestTwoUnitsWithOneKeyAreFlagged(t *testing.T) {
	c := newCluster(t)
	a, b := c.replica(t, "gw-a"), c.replica(t, "gw-b")
	d := devicetest.New(t)
	c.pairAndClaim(t, a, d, c.acme)
	clone := devicetest.New(t)
	clone.Key, clone.SPKI, clone.ID = d.Key, d.SPKI, d.ID // another boot, same key
	units := []*devicetest.Device{clone, d, clone, d}
	for i, u := range units {
		srv := a
		if i%2 == 0 {
			srv = b
		}
		eventually(t, "presence", func() bool { return c.online(t, d.ID) })
		u.MustConnect(srv.url)
	}
	eventually(t, "the clone flag", func() bool {
		return count(t, c.pool, `SELECT count(*) FROM devices WHERE id = $1 AND clone_suspected_at IS NOT NULL`, d.ID) == 1
	})
	if n := count(t, c.pool, `SELECT count(*) FROM audit_log WHERE action = 'device.clone_suspected' AND target_id = $1`, d.ID); n != 1 {
		t.Fatalf("%d audit entries", n)
	}
}

// A notice about an older session that arrives after a newer one attached
// (LISTEN delivers late) must not close the newer socket.
func TestALateNoticeForAnOlderSessionClosesNothing(t *testing.T) {
	c := newCluster(t)
	a := c.replica(t, "gw-a")
	d := devicetest.New(t)
	c.pairAndClaim(t, a, d, c.acme)
	info, ok := a.hub.Sessions()[d.ID]
	if !ok {
		t.Fatal("no session")
	}
	a.hub.Supersede(d.ID, "ses_older", info.Epoch-1)
	a.hub.Supersede(d.ID, info.ID, info.Epoch)
	if _, ok := a.hub.Sessions()[d.ID]; !ok {
		t.Fatal("a stale notice closed the current socket")
	}
	// A newer session's notice does close it; so does one from a replica
	// of the previous release, which says no epoch.
	a.hub.Supersede(d.ID, "ses_newer", info.Epoch+1)
	var r *devicetest.Refused
	if err := d.Ended(); !errors.As(err, &r) || r.Close != devicewire.CloseReplaced {
		t.Fatalf("socket ended with %v, want %d", err, devicewire.CloseReplaced)
	}
}

func TestLiveKeysFenceOldSessionsAndDiscardExpiredMessages(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-live")
	d := devicetest.New(t)
	c.pairAndClaim(t, r, d, c.acme)
	ctx := context.Background()
	// These cannot be claimed by this socket, even when its doorbell rings.
	for _, stale := range []struct {
		session string
		expiry  time.Time
	}{
		{"replaced-session", time.Now().Add(time.Minute)},
		{"", time.Now().Add(-time.Second)},
	} {
		body, _ := devicewire.Encode(devicewire.TypeCommand, devicewire.Command{CommandID: "stale", Name: "key", ExpiresAt: stale.expiry})
		if _, err := c.pool.Exec(ctx, `INSERT INTO device_outbox (device_id, body, expires_at, session_id)
            VALUES ($1,$2,$3,COALESCE(NULLIF($4,''),(SELECT session_id FROM device_sessions WHERE device_id=$1)))`, d.ID, body, stale.expiry, stale.session); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"up", "ok", "back"} {
		if err := c.bus.Deliver(ctx, d.ID, devicewire.TypeCommand, devicewire.Command{CommandID: key, Name: "key", ExpiresAt: time.Now().Add(2 * time.Second)}); err != nil {
			t.Fatal(err)
		}
		var command devicewire.Command
		d.Expect(devicewire.TypeCommand, &command)
		if command.CommandID != key {
			t.Fatalf("got %q, want %q", command.CommandID, key)
		}
	}
	if n := count(t, c.pool, `SELECT count(*) FROM device_outbox WHERE device_id=$1 AND body->'payload'->>'command_id'='stale' AND delivered_at IS NOT NULL`, d.ID); n != 0 {
		t.Fatal("stale key delivered")
	}
}
