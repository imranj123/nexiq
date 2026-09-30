package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/app"
	"github.com/nexiq/signage/cloud/internal/config"
	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/devicegw/devicetest"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
	"github.com/nexiq/signage/protocol/devicewire"
)

// process is one nexiq-cloud process of the test's deployment.
type process struct {
	cfg  *config.Config
	stop context.CancelFunc
	done chan error
	once sync.Once // shutdown runs from the test and from its cleanup
}

func (p *process) url() string { return "http://" + p.cfg.HTTPAddr }

// start runs nexiq-cloud with roles on the shared database and waits until it
// is ready.
func start(t *testing.T, dbURL, instance string, roles ...app.Role) *process {
	t.Helper()
	return startWith(t, dbURL, instance, nil, roles...)
}

// startWith is start with edit applied to the configuration first.
func startWith(t *testing.T, dbURL, instance string, edit func(*config.Config), roles ...app.Role) *process {
	t.Helper()
	cfg := &config.Config{
		Env: config.Development, InstanceID: instance,
		HTTPAddr: freeAddr(t), AdminAddr: freeAddr(t),
		DatabaseURL: dbURL, DatabaseMaxConns: 6,
		ShutdownDelay: 50 * time.Millisecond, ShutdownTimeout: 5 * time.Second,
		GatewayDrain: 2 * time.Second, DeviceEnroll: "tofu",
		BaseDomain: "nexiq.test", PublicScheme: "http",
		DataKey: bytes.Repeat([]byte{7}, 32), // the same on every replica: tokens verify anywhere
	}
	if edit != nil {
		edit(cfg)
	}
	ctx, stop := context.WithCancel(context.Background())
	p := &process{cfg: cfg, stop: stop, done: make(chan error, 1)}
	go func() { p.done <- app.Run(ctx, cfg, slog.New(slog.DiscardHandler), roles) }()
	t.Cleanup(p.shutdown)
	for deadline := time.Now().Add(20 * time.Second); ; {
		if code, err := get(t, "http://"+cfg.AdminAddr+"/readyz"); err == nil && code == http.StatusOK {
			return p
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never became ready", instance)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (p *process) shutdown() {
	p.once.Do(func() {
		p.stop()
		<-p.done
	})
}

// console calls the API as an organization's admin.
type console struct {
	t     *testing.T
	base  string
	token string
}

func (c console) call(method, path string, body any, out any) int {
	c.t.Helper()
	var r *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	} else {
		r = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(c.t.Context(), method, c.base+path, r)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Host = "api.nexiq.test" // as the mobile app calls it
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("X-Org-Slug", "acme")
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 400 {
		c.t.Logf("%s %s: %d %s", method, path, res.StatusCode, raw)
	}
	if out != nil {
		_ = json.Unmarshal(raw, out)
	}
	return res.StatusCode
}

// The whole device path, across processes as deployed: a screen enrolls on
// one gateway replica, is claimed through the API by its code, gets content
// when it is published and assigned, reports proof of play, and when its
// replica goes away comes back on the other and carries on; the plays show
// up in the report.
func TestDeviceEndToEndAcrossTwoGatewayReplicas(t *testing.T) {
	dbURL, platform := testdb.NewWithURL(t)
	ctx := context.Background()
	tenant, err := db.Open(ctx, dbURL, db.Options{MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tenant.Close)
	s := store.New(platform, tenant)
	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.CreateAccount(ctx, store.NewAccount{Email: "admin@acme.test", Name: "Admin", PasswordHash: "x", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddMembership(ctx, org.ID, u.ID, store.RoleAdmin, nil); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	token, _, err := s.CreateSession(ctx, store.NewSession{
		UserID: u.ID, Kind: store.KindMobile, Scope: store.ScopeOrg, OrgID: org.ID,
		Idle: time.Hour, TTL: time.Hour, MFAAt: &now,
	})
	if err != nil {
		t.Fatal(err)
	}

	api := start(t, dbURL, "api-1", app.RoleAPI)
	gwA := start(t, dbURL, "gw-a", app.RoleGateway)
	gwB := start(t, dbURL, "gw-b", app.RoleGateway)
	c := console{t: t, base: api.url(), token: token}
	ws := func(p *process) string { return "ws://" + p.cfg.HTTPAddr + "/v1/connect" }

	// 1. A new screen enrolls on replica A and shows a code.
	d := devicetest.New(t)
	d.MustConnect(ws(gwA))
	if d.Welcome.State != devicewire.StateUnclaimed {
		t.Fatalf("welcome = %+v", d.Welcome)
	}
	var code devicewire.PairingCode
	d.Expect(devicewire.TypePairingCode, &code)

	// 2. Claimed through the API by that code; the screen hears it.
	var dev struct{ ID, Name string }
	if st := c.call(http.MethodPost, "/v1/devices/claim", map[string]string{"pairing_code": code.Code, "name": "Lobby"}, &dev); st != http.StatusOK || dev.ID != d.ID {
		t.Fatalf("claim: %d %+v", st, dev)
	}
	var claimed devicewire.Claimed
	d.Expect(devicewire.TypeClaimed, &claimed)
	if claimed.Org.ID != org.ID || claimed.DeviceName != "Lobby" {
		t.Fatalf("claimed = %+v", claimed)
	}

	// 3. Content published and assigned: the screen is told, and fetches it.
	var pl struct{ ID string }
	if st := c.call(http.MethodPost, "/v1/playlists", map[string]any{
		"name":  "Menu",
		"items": []map[string]any{{"id": "it_1", "kind": "layout", "duration_sec": 10, "layout": map[string]any{"title": "Hi"}}},
	}, &pl); st != http.StatusCreated {
		t.Fatalf("create playlist: %d", st)
	}
	if st := c.call(http.MethodPost, "/v1/playlists/"+pl.ID+"/publish", nil, nil); st != http.StatusOK {
		t.Fatalf("publish: %d", st)
	}
	if st := c.call(http.MethodPatch, "/v1/devices/"+d.ID, map[string]any{"playlist_id": pl.ID}, nil); st != http.StatusOK {
		t.Fatalf("assign: %d", st)
	}
	// The claim itself announced a first (empty) manifest; wait for the one
	// with the playlist.
	var avail devicewire.ManifestAvailable
	for avail.Version < 2 {
		d.Expect(devicewire.TypeManifestAvailable, &avail)
	}
	res, m := d.Manifest(gwA.url(), "")
	if res.StatusCode != http.StatusOK || m.Default.Ref != pl.ID || m.Version != avail.Version {
		t.Fatalf("manifest: %d %+v (announced %d)", res.StatusCode, m, avail.Version)
	}
	d.Send(devicewire.TypeManifestApplied, devicewire.ManifestAppliedReport{Version: m.Version, Status: devicewire.ManifestApplied})

	// 4. Proof of play, acknowledged.
	play := func(seq int64) {
		t.Helper()
		d.Send(devicewire.TypePopBatch, devicewire.PopBatch{BatchSeq: seq, Events: []devicewire.PlayEvent{{
			Seq: seq, StartedAt: time.Now().Add(-10 * time.Second).UTC().Truncate(time.Millisecond),
			DurationMS: 10000, PlaylistID: pl.ID, ItemID: "it_1", Outcome: devicewire.PlayPlayed,
		}}})
		var ack devicewire.PopAck
		d.Expect(devicewire.TypePopAck, &ack)
		if ack.UpToSeq != seq {
			t.Fatalf("ack = %+v, want %d", ack, seq)
		}
	}
	play(1)

	// 5. Replica A goes away: it asks the screen to come back later, and the
	//    screen carries on from replica B, already claimed.
	go gwA.shutdown()
	var ga devicewire.Goaway
	d.Expect(devicewire.TypeGoaway, &ga)
	var refused *devicetest.Refused
	if err := d.Ended(); err != nil && !errors.As(err, &refused) && !strings.Contains(err.Error(), "close") {
		t.Logf("socket ended: %v", err)
	}
	d.MustConnect(ws(gwB))
	if d.Welcome.State != devicewire.StateClaimed || d.Welcome.Org == nil || d.Welcome.Org.ID != org.ID {
		t.Fatalf("welcome on B = %+v", d.Welcome)
	}
	play(2)

	// 6. Both plays are in the report.
	var report struct {
		Summary struct {
			TotalPlays int `json:"total_plays"`
			Devices    int `json:"devices"`
		} `json:"summary"`
	}
	if st := c.call(http.MethodGet, "/v1/reports/plays", nil, &report); st != http.StatusOK || report.Summary.TotalPlays != 2 || report.Summary.Devices != 1 {
		t.Fatalf("report: %d %+v", st, report)
	}
	var got struct {
		AppliedManifestVersion int64  `json:"applied_manifest_version"`
		ManifestStatus         string `json:"manifest_status"`
	}
	c.call(http.MethodGet, "/v1/devices/"+d.ID, nil, &got)
	if got.AppliedManifestVersion != m.Version || got.ManifestStatus != devicewire.ManifestApplied {
		t.Fatalf("device after apply: %+v", got)
	}
}
