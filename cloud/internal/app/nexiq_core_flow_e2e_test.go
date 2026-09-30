package app_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/app"
	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/devicegw/devicetest"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
	"github.com/nexiq/signage/protocol/devicewire"
)

// TestNEXIQCoreMenuDeviceWebSocketEndToEnd proves menu content over the device
// gateway: publish menu → menu widget → published layout → assign device →
// manifest pull → manifest_applied on the API device record.
func TestNEXIQCoreMenuDeviceWebSocketEndToEnd(t *testing.T) {
	dbURL, platform := testdb.NewWithURL(t)
	ctx := t.Context()
	tenant, err := db.Open(ctx, dbURL, db.Options{MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tenant.Close)
	s := store.New(platform, tenant)
	org, err := s.CreateOrg(ctx, "NEXIQ Demo", "nexiq-demo")
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.CreateAccount(ctx, store.NewAccount{Email: "admin@nexiq-demo.test", Name: "Admin", PasswordHash: "x", EmailVerified: true})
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

	api := start(t, dbURL, "api-menu", app.RoleAPI)
	gw := start(t, dbURL, "gw-menu", app.RoleGateway)
	c := console{t: t, base: api.url(), token: token}
	wsURL := func(p *process) string { return "ws://" + p.cfg.HTTPAddr + "/v1/connect" }

	d := devicetest.New(t)
	d.MustConnect(wsURL(gw))
	if d.Welcome.State != devicewire.StateUnclaimed {
		t.Fatalf("welcome = %+v", d.Welcome)
	}
	var code devicewire.PairingCode
	d.Expect(devicewire.TypePairingCode, &code)

	var dev struct{ ID, Name string }
	if st := c.callWithSlug(http.MethodPost, "/v1/devices/claim", "nexiq-demo", map[string]string{"pairing_code": code.Code, "name": "Test Screen"}, &dev); st != http.StatusOK || dev.ID != d.ID {
		t.Fatalf("claim: %d %+v", st, dev)
	}
	var claimed devicewire.Claimed
	d.Expect(devicewire.TypeClaimed, &claimed)

	var pr struct{ ID string }
	if st := c.callWithSlug(http.MethodPost, "/v1/products", "nexiq-demo", map[string]any{"name": "Classic Burger", "price_cents": 120000, "currency": "LKR"}, &pr); st != http.StatusCreated {
		t.Fatalf("product: %d", st)
	}

	var mn struct{ ID string }
	if st := c.callWithSlug(http.MethodPost, "/v1/menus", "nexiq-demo", map[string]any{
		"name": "Main Menu",
		"sections": []map[string]any{
			{"name": "Burgers", "items": []map[string]any{{"product_id": pr.ID}}},
		},
	}, &mn); st != http.StatusCreated {
		t.Fatalf("menu: %d", st)
	}
	if st := c.callWithSlug(http.MethodPost, "/v1/menus/"+mn.ID+"/publish", "nexiq-demo", nil, nil); st != http.StatusOK {
		t.Fatalf("publish menu: %d", st)
	}

	var wdg struct{ ID string }
	if st := c.callWithSlug(http.MethodPost, "/v1/widgets", "nexiq-demo", map[string]any{"name": "Board", "type": "menu", "config": map[string]any{"menu_id": mn.ID}}, &wdg); st != http.StatusCreated {
		t.Fatalf("widget: %d", st)
	}
	var lay struct{ ID string }
	if st := c.callWithSlug(http.MethodPost, "/v1/layouts", "nexiq-demo", map[string]any{
		"name": "Screen",
		"zones": []map[string]any{
			{"id": "full", "name": "Main", "x": 0, "y": 0, "w": 100, "h": 100, "zone_type": "widget", "widget_id": wdg.ID},
		},
	}, &lay); st != http.StatusCreated {
		t.Fatalf("layout: %d", st)
	}
	if st := c.callWithSlug(http.MethodPost, "/v1/layouts/"+lay.ID+"/publish", "nexiq-demo", nil, nil); st != http.StatusOK {
		t.Fatalf("publish layout: %d", st)
	}
	if st := c.callWithSlug(http.MethodPatch, "/v1/devices/"+d.ID, "nexiq-demo", map[string]any{"layout_id": lay.ID}, nil); st != http.StatusOK {
		t.Fatalf("assign: %d", st)
	}

	var avail devicewire.ManifestAvailable
	for avail.Version < 2 {
		d.Expect(devicewire.TypeManifestAvailable, &avail)
	}
	res, m := d.Manifest(gw.url(), "")
	if res.StatusCode != http.StatusOK || m.Default.Ref != lay.ID {
		t.Fatalf("manifest: %d default=%+v", res.StatusCode, m.Default)
	}
	menuCfg, ok := m.Widgets[wdg.ID].Config["menu"].(map[string]any)
	if !ok || menuCfg["name"] != "Main Menu" {
		t.Fatalf("menu in manifest: %#v", m.Widgets[wdg.ID].Config)
	}
	d.Send(devicewire.TypeManifestApplied, devicewire.ManifestAppliedReport{Version: m.Version, Status: devicewire.ManifestApplied})

	var got struct {
		AppliedManifestVersion int64  `json:"applied_manifest_version"`
		ManifestStatus         string `json:"manifest_status"`
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		c.callWithSlug(http.MethodGet, "/v1/devices/"+d.ID, "nexiq-demo", nil, &got)
		if got.AppliedManifestVersion == m.Version && got.ManifestStatus == devicewire.ManifestApplied {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("device status: %+v want version %d status %q", got, m.Version, devicewire.ManifestApplied)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// callWithSlug uses the organization slug on API calls (console helper uses acme only).
func (c console) callWithSlug(method, path, slug string, body, out any) int {
	c.t.Helper()
	var raw string
	if body != nil {
		b, _ := json.Marshal(body)
		raw = string(b)
	}
	req, err := http.NewRequestWithContext(c.t.Context(), method, c.base+path, strings.NewReader(raw))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Host = "api.nexiq.test"
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("X-Org-Slug", slug)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	if out != nil {
		_ = json.Unmarshal(b, out)
	}
	return res.StatusCode
}
