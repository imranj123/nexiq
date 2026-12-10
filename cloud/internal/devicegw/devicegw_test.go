package devicegw_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/devicebus"
	"github.com/nexiq/signage/cloud/internal/devicegw"
	"github.com/nexiq/signage/cloud/internal/devicegw/devicetest"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
	"github.com/nexiq/signage/protocol/devicewire"
)

// cluster is gateway replicas and an API-side bus sharing one database, the
// way `nexiq-cloud api` and `nexiq-cloud gateway` pods do.
type cluster struct {
	pool  *pgxpool.Pool
	store *store.Store
	bus   *devicebus.Bus
	acme  *store.Organization
	other *store.Organization
	box   *auth.SecretBox
}

func newCluster(t *testing.T) *cluster {
	t.Helper()
	pool, tenant := testdb.NewPools(t)
	s := store.New(pool, tenant)
	ctx := context.Background()
	acme, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateOrg(ctx, "Globex", "globex")
	if err != nil {
		t.Fatal(err)
	}
	box, err := auth.NewSecretBox(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	return &cluster{pool: pool, store: s, bus: devicebus.New(pool, slog.New(slog.DiscardHandler)), acme: acme, other: other, box: box}
}

type replica struct {
	hub *devicegw.Hub
	srv *httptest.Server
	url string
}

// replica runs one gateway replica, as `nexiq-cloud gateway` does, and
// drains it when the test ends.
func (c *cluster) replica(t *testing.T, instance string, edit ...func(*devicegw.Options)) *replica {
	t.Helper()
	o := devicegw.Options{
		Store:    store.New(c.pool, nil),
		Bus:      devicebus.New(c.pool, slog.New(slog.DiscardHandler)),
		Instance: instance,
		Log:      slog.New(slog.DiscardHandler),
		Metrics:  prometheus.NewRegistry(),
		Tokens:   devicegw.NewAccessTokens(c.box),
		Box:      c.box,
		ClaimURL: func(tok string) string { return "https://app.nexiq.test/claim?c=" + tok },
	}
	for _, e := range edit {
		e(&o)
	}
	hub := devicegw.New(o)
	ctx, cancel := context.WithCancel(context.Background())
	if err := hub.Start(ctx); err != nil {
		t.Fatalf("start %s: %v", instance, err)
	}
	stopped := make(chan struct{})
	go func() {
		hub.Run(ctx)
		close(stopped)
	}()
	eventually(t, instance+" to listen on the device bus", func() bool { return hub.Ready(ctx) == nil })
	mux := http.NewServeMux()
	mux.Handle("/v1/connect", hub)
	mux.HandleFunc("/v1/device/manifest", hub.ServeManifest)
	mux.HandleFunc("/v1/device/assets/{sha256}", hub.ServeAsset)
	mux.HandleFunc("/v1/device/recovery/offer", hub.ServeRecoveryOffer)
	mux.HandleFunc("/v1/rescue/{compatible}/{channel}/offer", hub.ServePublicRescue)
	mux.HandleFunc("/v1/rescue/releases/{release}/bundle", hub.ServePublicRescueBundle)
	mux.HandleFunc("/v1/device/ota/{offer}/bundle", hub.ServeBundle)
	srv := httptest.NewServer(mux)
	t.Cleanup(func() {
		dctx, dcancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer dcancel()
		hub.Drain(dctx, 0)
		srv.Close()
		cancel()
		<-stopped
	})
	return &replica{hub: hub, srv: srv, url: devicetest.URL(srv.URL)}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func (c *cluster) online(t *testing.T, id string) bool {
	t.Helper()
	ok, err := c.bus.Online(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// pairAndClaim connects d, claims it into org with the code it is shown,
// and returns it connected again as a claimed device.
func (c *cluster) pairAndClaim(t *testing.T, r *replica, d *devicetest.Device, org *store.Organization) {
	t.Helper()
	d.MustConnect(r.url)
	var code devicewire.PairingCode
	d.Expect(devicewire.TypePairingCode, &code)
	if _, err := c.store.ClaimByCode(context.Background(), org.ID, "", code.Code, "Lobby"); err != nil {
		t.Fatalf("claim: %v", err)
	}
	d.Close()
	d.MustConnect(r.url)
	if d.Welcome.State != devicewire.StateClaimed {
		t.Fatalf("welcome after the claim: %+v", d.Welcome)
	}
}

func wantRefused(t *testing.T, err error, status, closeCode int) {
	t.Helper()
	var r *devicetest.Refused
	if !errors.As(err, &r) || r.Status != status || r.Close != closeCode {
		t.Fatalf("connect = %v, want status %d close %d", err, status, closeCode)
	}
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// ── Handshake ────────────────────────────────────────────────────────

func TestAPlainRequestIsToldToUpgrade(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-1")
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		req, _ := http.NewRequestWithContext(context.Background(), method, r.srv.URL+"/v1/connect", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		want := http.StatusUpgradeRequired
		if method == http.MethodPost {
			want = http.StatusMethodNotAllowed
		}
		if resp.StatusCode != want {
			t.Errorf("%s: %d, want %d", method, resp.StatusCode, want)
		}
	}
	if n := count(t, c.pool, `SELECT count(*) FROM devices`); n != 0 {
		t.Fatalf("%d devices recorded", n)
	}
}

func TestADeviceMustProveItsIdentity(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-1")
	d := devicetest.New(t)
	other := devicetest.New(t)
	cases := map[string]func(h *devicewire.Hello){
		"a signature by another key": func(h *devicewire.Hello) {
			nonce := []byte("x")
			sig, _ := devicewire.SignHello(other.Key, nonce, h.DeviceID, "whatever")
			h.Sig = base64.StdEncoding.EncodeToString(sig)
		},
		"an id another key derives": func(h *devicewire.Hello) { h.DeviceID = other.ID },
		"another device's public key": func(h *devicewire.Hello) {
			h.PublicKey = base64.StdEncoding.EncodeToString(other.SPKI)
		},
		"no boot id": func(h *devicewire.Hello) { h.BootID = "" },
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			wantRefused(t, d.Connect(r.url, edit), 0, devicewire.CloseAuth)
		})
	}
	wantRefused(t, d.Connect(r.url, func(h *devicewire.Hello) { h.Versions.Proto = 2 }), 0, devicewire.CloseUpgradeRequired)
	if n := count(t, c.pool, `SELECT count(*) FROM devices`); n != 0 {
		t.Fatalf("refused handshakes recorded %d devices", n)
	}
	// Signed for another host (a replayed signature): refused too.
	wantRefused(t, d.Connect(r.url, func(h *devicewire.Hello) {
		sig, _ := devicewire.SignHello(d.Key, []byte("nonce"), h.DeviceID, "devices.evil.test")
		h.Sig = base64.StdEncoding.EncodeToString(sig)
	}), 0, devicewire.CloseAuth)
}

func TestAnEnrolledKeyAndARetiredUnit(t *testing.T) {
	c := newCluster(t)
	allow := c.replica(t, "gw-allow", func(o *devicegw.Options) { o.Enroll = store.EnrollAllowlist })
	d := devicetest.New(t)
	wantRefused(t, d.Connect(allow.url, nil), 0, devicewire.CloseAuth)
	if _, err := c.store.RegisterDeviceKey(context.Background(), d.SPKI, "NQ-1", "rpi4", ""); err != nil {
		t.Fatal(err)
	}
	d.MustConnect(allow.url)
	if d.Welcome.State != devicewire.StateUnclaimed {
		t.Fatalf("welcome: %+v", d.Welcome)
	}
	d.Close()
	if _, err := c.store.RetireDevice(context.Background(), d.ID); err != nil {
		t.Fatal(err)
	}
	wantRefused(t, d.Connect(allow.url, nil), 0, devicewire.CloseRetired)
}

// ── Pairing and claims ───────────────────────────────────────────────

func TestAnUnclaimedDeviceIsShownACodeAndLearnsItWasClaimed(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-1")
	d := devicetest.New(t).MustConnect(r.url)
	if d.Welcome.State != devicewire.StateUnclaimed || d.Welcome.AccessToken.Token == "" {
		t.Fatalf("welcome: %+v", d.Welcome)
	}
	var code devicewire.PairingCode
	d.Expect(devicewire.TypePairingCode, &code)
	if devicewire.NormalizeCode(code.Code) == "" || time.Until(code.ExpiresAt) < 14*time.Minute {
		t.Fatalf("pairing code %+v", code)
	}
	// Asking again replaces it.
	d.Send(devicewire.TypePairingCodeRequest, devicewire.PairingCodeRequest{})
	var again devicewire.PairingCode
	d.Expect(devicewire.TypePairingCode, &again)
	if again.Code == code.Code {
		t.Fatal("the new code is the old one")
	}
	if _, err := c.store.ClaimByCode(context.Background(), c.acme.ID, "", code.Code, ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the replaced code still claims: %v", err)
	}
	// The API claims it and tells it, through the bus.
	if _, err := c.store.ClaimByCode(context.Background(), c.acme.ID, "", again.Code, "Lobby"); err != nil {
		t.Fatal(err)
	}
	if err := c.bus.Send(context.Background(), d.ID, devicewire.TypeClaimed,
		devicewire.Claimed{Org: devicewire.Org{ID: c.acme.ID, Name: "Acme"}, DeviceName: "Lobby"}); err != nil {
		t.Fatal(err)
	}
	var claimed devicewire.Claimed
	d.Expect(devicewire.TypeClaimed, &claimed)
	if claimed.Org.ID != c.acme.ID || claimed.DeviceName != "Lobby" {
		t.Fatalf("claimed: %+v", claimed)
	}
	d.Close()
	d.MustConnect(r.url)
	if d.Welcome.State != devicewire.StateClaimed || d.Welcome.Org == nil || d.Welcome.Org.ID != c.acme.ID || d.Welcome.DeviceName != "Lobby" {
		t.Fatalf("welcome after the claim: %+v", d.Welcome)
	}
}

func TestAClaimIntentInHelloClaimsTheDevice(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-1")
	ctx := context.Background()
	_, token, err := c.store.CreateClaimIntent(ctx, c.acme.ID, "", "Counter", "")
	if err != nil {
		t.Fatal(err)
	}
	d := devicetest.New(t)
	if err := d.Connect(r.url, func(h *devicewire.Hello) { h.ClaimIntent = token }); err != nil {
		t.Fatal(err)
	}
	if d.Welcome.State != devicewire.StateClaimed || d.Welcome.DeviceName != "Counter" {
		t.Fatalf("welcome: %+v", d.Welcome)
	}
	// Another device presenting it is told why not, and stays unclaimed.
	d2 := devicetest.New(t)
	if err := d2.Connect(r.url, func(h *devicewire.Hello) { h.ClaimIntent = token }); err != nil {
		t.Fatal(err)
	}
	var rej devicewire.ClaimRejected
	d2.Expect(devicewire.TypeClaimRejected, &rej)
	if rej.Reason != devicewire.RejectUsed || d2.Welcome.State != devicewire.StateUnclaimed {
		t.Fatalf("second device: %+v %+v", rej, d2.Welcome)
	}
	d2.Expect(devicewire.TypePairingCode, nil)
}

// ── Commands and telemetry ───────────────────────────────────────────

func TestCommandsReachTheDeviceAndItsAnswerIsKept(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-1")
	ctx := context.Background()
	d := devicetest.New(t)
	c.pairAndClaim(t, r, d, c.acme)
	d.Close()
	// The handshake returns at the welcome, before the gateway has taken
	// the device's commands: wait for that session to end, or it takes the
	// one queued below and writes it to the closed socket.
	eventually(t, "the claimed session ends", func() bool { return !r.hub.HasSession(d.ID) })

	// Queued while offline: sent on connect.
	first, err := c.store.QueueCommand(ctx, c.acme.ID, d.ID, devicewire.CommandIdentify, []byte(`{"seconds":10}`), time.Minute, "")
	if err != nil {
		t.Fatal(err)
	}
	d.MustConnect(r.url)
	var cmd devicewire.Command
	d.Expect(devicewire.TypeCommand, &cmd)
	if cmd.CommandID != first.ID || cmd.Name != devicewire.CommandIdentify || string(cmd.Args) != `{"seconds": 10}` && string(cmd.Args) != `{"seconds":10}` {
		t.Fatalf("command: %+v %s", cmd, cmd.Args)
	}
	d.Send(devicewire.TypeCommandResult, devicewire.CommandResult{CommandID: cmd.CommandID, Status: devicewire.CommandSucceeded})

	// Queued while online: the bus nudges the session to take it.
	second, err := c.store.QueueCommand(ctx, c.acme.ID, d.ID, devicewire.CommandScreenshot, nil, time.Minute, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.bus.Send(ctx, d.ID, devicebus.TypeCommands, nil); err != nil {
		t.Fatal(err)
	}
	d.Expect(devicewire.TypeCommand, &cmd)
	if cmd.CommandID != second.ID {
		t.Fatalf("second command: %+v", cmd)
	}
	d.Send(devicewire.TypeCommandResult, devicewire.CommandResult{CommandID: cmd.CommandID, Status: devicewire.CommandUnsupported, Error: "not yet"})
	eventually(t, "both results", func() bool {
		list, _ := c.store.DeviceCommands(ctx, c.acme.ID, d.ID, 10)
		return len(list) == 2 && list[0].Status == store.CommandUnsupported && list[1].Status == store.CommandSucceeded
	})
}

func TestTelemetryIsKeptAndABadFrameIsAnswered(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-1")
	d := devicetest.New(t).MustConnect(r.url)
	d.Send(devicewire.TypeStatus, devicewire.Status{
		NTPSynced: true, Net: &devicewire.NetStatus{SSID: "Acme Guest", Signal: 70},
		Display: &devicewire.DisplayStatus{On: true, Outputs: []devicewire.OutputStatus{
			{Port: "HDMI-A-1", Connected: true, Primary: true, ActiveMode: "1920 × 1080 · 60 Hz"},
		}},
	})
	d.Send(devicewire.TypeMetrics, devicewire.Metrics{CPUPct: 12.5, MemUsedMB: 300, MemTotalMB: 4000, UptimeS: 99})
	eventually(t, "telemetry", func() bool {
		var ssid, port, mode string
		var uptime float64
		_ = c.pool.QueryRow(context.Background(),
			`SELECT COALESCE(telemetry->'status'->'net'->>'ssid', ''), COALESCE((telemetry->'metrics'->>'uptime_s')::float, 0),
			        COALESCE(telemetry#>>'{status,display,outputs,0,port}', ''),
			        COALESCE(telemetry#>>'{status,display,outputs,0,active_mode}', '')
			   FROM devices WHERE id = $1`, d.ID).Scan(&ssid, &uptime, &port, &mode)
		return ssid == "Acme Guest" && uptime == 99 && port == "HDMI-A-1" && mode == "1920 × 1080 · 60 Hz"
	})
	d.SendRaw([]byte(`{"type":"heartbeat","payload":{}}`))
	var e devicewire.Error
	d.Expect(devicewire.TypeError, &e)
	if e.Code != "bad_frame" {
		t.Fatalf("error %+v", e)
	}
	d.Send(devicewire.TypeWelcome, devicewire.Welcome{State: "unclaimed", Config: devicewire.DeviceConfig{MetricsIntervalS: 60}, AccessToken: devicewire.AccessToken{Token: "0123456789abcdef", ExpiresAt: time.Now()}})
	d.Expect(devicewire.TypeError, &e)
	if e.Code != "unexpected_type" {
		t.Fatalf("error %+v", e)
	}
}

func TestAccessTokens(t *testing.T) {
	box, _ := auth.NewSecretBox(make([]byte, 32))
	tokens := devicegw.NewAccessTokens(box)
	d := devicetest.New(t)
	tok, err := tokens.Mint(d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := tokens.Verify(tok.Token); err != nil || id != d.ID {
		t.Fatalf("verify: %q %v", id, err)
	}
	other, _ := auth.NewSecretBox(append(make([]byte, 31), 1))
	if _, err := devicegw.NewAccessTokens(other).Verify(tok.Token); !errors.Is(err, devicegw.ErrBadToken) {
		t.Fatalf("another key verifies it: %v", err)
	}
	if _, err := tokens.Verify(tok.Token + "x"); !errors.Is(err, devicegw.ErrBadToken) {
		t.Fatal("a tampered token verifies")
	}
}

// ── Manifest ─────────────────────────────────────────────────────────

func TestTVHomeUpdatesOnlyItsCurrentManagedPolicy(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-1")
	d := devicetest.New(t)
	c.pairAndClaim(t, r, d, c.acme)
	ctx := context.Background()
	start := &devicewire.HomePreferences{ShowHome: true, ShowTopShelf: true, Tiles: []string{"settings", "playback"}}
	before, err := c.store.UpdateDevice(ctx, c.acme.ID, d.ID, store.DevicePatch{HomeSet: true, HomePreferences: start})
	if err != nil {
		t.Fatal(err)
	}
	edit := devicewire.HomePreferencesSet{
		OrganizationID: c.acme.ID, Version: before.HomePreferencesVersion,
		Preferences: devicewire.HomePreferences{Tiles: []string{"network", "settings"}},
	}
	send := func(e devicewire.HomePreferencesSet, status string) devicewire.HomePreferencesResult {
		t.Helper()
		env, _ := devicewire.NewEnvelope("", devicewire.TypeHomePreferencesSet, e)
		raw, _ := json.Marshal(env)
		d.SendRaw(raw)
		var result devicewire.HomePreferencesResult
		reply := d.Expect(devicewire.TypeHomePreferencesResult, &result)
		if reply.Re != env.ID || result.Status != status {
			t.Fatalf("unexpected Home reply: %+v", reply)
		}
		return result
	}
	if _, err := c.store.SaveTVHome(ctx, d.ID, -1, edit); !errors.Is(err, store.ErrHomeVersionConflict) {
		t.Fatalf("a superseded connection could write Home: %v", err)
	}
	wrong := edit
	wrong.OrganizationID = "org_other"
	send(wrong, devicewire.HomeConflict)
	saved := send(edit, devicewire.HomeSaved)
	send(edit, devicewire.HomeConflict)
	if response, m := d.Manifest(r.srv.URL, ""); response.StatusCode != http.StatusOK ||
		m.Config.HomeVersion == nil || *m.Config.HomeVersion != saved.Version ||
		m.Config.Home == nil || !slices.Equal(m.Config.Home.Tiles, edit.Preferences.Tiles) {
		t.Fatalf("saved policy missing from manifest: %d %+v", response.StatusCode, m)
	}
}

func TestAClaimedDeviceFetchesItsManifest(t *testing.T) {
	c := newCluster(t)
	reg := prometheus.NewRegistry()
	r := c.replica(t, "gw-1", func(o *devicegw.Options) { o.Metrics = reg })

	// Unclaimed: nothing to play, and a bad token is refused.
	d := devicetest.New(t).MustConnect(r.url)
	if resp, _ := d.Manifest(r.srv.URL, ""); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("unclaimed: %d", resp.StatusCode)
	}
	d.Welcome.AccessToken.Token = "forged-token-0000"
	if resp, _ := d.Manifest(r.srv.URL, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("forged token: %d", resp.StatusCode)
	}
	d.Close()

	c.pairAndClaim(t, r, d, c.acme)
	var avail devicewire.ManifestAvailable
	d.Expect(devicewire.TypeManifestAvailable, &avail)
	resp, m := d.Manifest(r.srv.URL, "")
	if resp.StatusCode != http.StatusOK || m.Version != avail.Version || m.ETag != avail.ETag || resp.Header.Get("ETag") != m.ETag ||
		m.Device.ID != d.ID || m.Default.Kind != devicewire.TargetNone {
		t.Fatalf("manifest: %d %+v (announced %+v)", resp.StatusCode, m, avail)
	}
	if again, _ := d.Manifest(r.srv.URL, m.ETag); again.StatusCode != http.StatusNotModified {
		t.Fatalf("If-None-Match: %d", again.StatusCode)
	}
	d.Send(devicewire.TypeManifestApplied, devicewire.ManifestAppliedReport{Version: m.Version, Status: devicewire.ManifestApplied})
	eventually(t, "the applied version", func() bool {
		return count(t, c.pool, `SELECT count(*) FROM devices WHERE id = $1 AND applied_manifest_version = $2 AND manifest_status = 'applied'`, d.ID, m.Version) == 1
	})
	// Its delivery time is measured once: a repeated report isn't a second delivery.
	d.Send(devicewire.TypeManifestApplied, devicewire.ManifestAppliedReport{Version: m.Version, Status: devicewire.ManifestApplied})
	d.SendRaw([]byte(`{}`)) // answered after the report above is handled
	d.Expect(devicewire.TypeError, nil)
	if n := propagations(t, reg); n != 1 {
		t.Fatalf("%d propagation samples, want 1", n)
	}

	// Reconnecting with that version: not told again.
	d.Close()
	if err := d.Connect(r.url, func(h *devicewire.Hello) { h.ManifestVersion = m.Version }); err != nil {
		t.Fatal(err)
	}
	d.SendRaw([]byte(`{}`)) // anything that gets an answer, to see what comes first
	if env := d.Next(); env.Type != devicewire.TypeError {
		t.Fatalf("got %s first: told about a manifest it has", env.Type)
	}
}

// ── Proof of play ────────────────────────────────────────────────────

func TestPlaysAreAcknowledgedOnceStored(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-1")
	d := devicetest.New(t)
	c.pairAndClaim(t, r, d, c.acme)
	now := time.Now().UTC()
	batch := devicewire.PopBatch{BatchSeq: 1, Events: []devicewire.PlayEvent{
		{Seq: 1, StartedAt: now.Add(-time.Minute), DurationMS: 8000, PlaylistID: "pl_a", ItemID: "it_1", Outcome: devicewire.PlayPlayed},
		{Seq: 2, StartedAt: now, DurationMS: 1200, PlaylistID: "pl_a", ItemID: "it_2", Outcome: devicewire.PlayError},
	}}
	d.Send(devicewire.TypePopBatch, batch)
	var ack devicewire.PopAck
	d.Expect(devicewire.TypePopAck, &ack)
	if ack.UpToSeq != 2 {
		t.Fatalf("ack %+v", ack)
	}
	// Sent again: acknowledged, stored once.
	d.Send(devicewire.TypePopBatch, batch)
	d.Expect(devicewire.TypePopAck, &ack)
	if n := count(t, c.pool, `SELECT count(*) FROM play_events WHERE device_id = $1`, d.ID); n != 2 {
		t.Fatalf("%d plays stored", n)
	}
}

// propagations counts nexiq_manifest_propagation_seconds observations.
func propagations(t *testing.T, reg *prometheus.Registry) uint64 {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range families {
		if f.GetName() == "nexiq_manifest_propagation_seconds" {
			return f.GetMetric()[0].GetHistogram().GetSampleCount()
		}
	}
	return 0
}

// A claimed screen learns its organization's beacon key, the same one the
// organization's phones get; an unclaimed one learns nothing.
func TestAClaimedScreenGetsItsBeaconKey(t *testing.T) {
	c := newCluster(t)
	r := c.replica(t, "gw-1")
	d := devicetest.New(t).MustConnect(r.url)
	if d.Welcome.BLE != nil {
		t.Fatal("an unclaimed screen got a beacon key")
	}
	// Take this connection's code before closing it: one still being issued
	// would replace the code pairAndClaim types next.
	var code devicewire.PairingCode
	d.Expect(devicewire.TypePairingCode, &code)
	d.Close()
	c.pairAndClaim(t, r, d, c.acme)
	d.Close()
	d.MustConnect(r.url)
	if d.Welcome.BLE == nil || len(d.Welcome.BLE.BeaconKey) != 32 || !d.Welcome.BLE.OwnerService {
		t.Fatalf("welcome.ble %+v", d.Welcome.BLE)
	}
	first := d.Welcome.BLE.BeaconKey
	d.Close()
	d.MustConnect(r.url)
	if string(d.Welcome.BLE.BeaconKey) != string(first) {
		t.Fatal("the beacon key changed between connections")
	}
}
