package api_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/nexiq/signage/protocol/devicewire"
)

// TestNEXIQCoreMenuToScreenManifest proves the NEXIQ content path using only
// Brother primitives: workspace, products, menu, publish, menu widget,
// published layout on a device, optional fallback playlist, and a scheduled
// playlist with timezone. The manifest must embed the published menu snapshot
// for the menu widget (see internal/manifest/build.go).
func TestNEXIQCoreMenuToScreenManifest(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	link.online[f.acmeDeviceID] = true

	ws := f.made(t, "/v1/workspaces", `{"name":"Colombo Branch"}`)

	burger := f.made(t, "/v1/products", `{"name":"Classic Burger","description":"Beef patty","price_cents":120000,"currency":"LKR"}`)
	cola := f.made(t, "/v1/products", `{"name":"Cola","price_cents":35000,"currency":"LKR"}`)

	menuBody := `{"name":"Main Menu","sections":[` +
		`{"name":"Burgers","items":[{"product_id":"` + burger + `"}]},` +
		`{"name":"Drinks","items":[{"product_id":"` + cola + `"}]}]}`
	menu := f.made(t, "/v1/menus", menuBody)

	got := f.acme(t, http.MethodGet, "/v1/menus/"+menu, "")
	if got.code != http.StatusOK {
		t.Fatalf("draft menu: %d %s", got.code, got.raw)
	}
	etag := got.header.Get("ETag")
	if etag == "" {
		t.Fatal("draft menu missing ETag")
	}

	res := f.acmeIf(t, http.MethodPost, "/v1/menus/"+menu+"/publish", etag, "")
	if res.code != http.StatusOK || res.body["status"] != "published" {
		t.Fatalf("publish menu: %d %s", res.code, res.raw)
	}
	if res.header.Get("ETag") != `"2"` {
		t.Fatalf("published menu ETag: %q", res.header.Get("ETag"))
	}

	wdg := f.made(t, "/v1/widgets", `{"name":"Main Menu Board","type":"menu","config":{"menu_id":"`+menu+`"}}`)
	lay := f.made(t, "/v1/layouts", `{"name":"Main Menu Screen","zones":[{"id":"full","name":"Menu","x":0,"y":0,"w":100,"h":100,"zone_type":"widget","widget_id":"`+wdg+`"}]}`)

	fallbackPl := f.made(t, "/v1/playlists", `{"name":"After Hours","items":[{"layout":{"title":"Closed"},"duration_sec":5}]}`)
	lunchPl := f.made(t, "/v1/playlists", `{"name":"Lunch Slot","items":[{"layout":{"title":"Lunch service"},"duration_sec":300}]}`)

	if res := f.acme(t, http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, `{"workspace_id":"`+ws+`","layout_id":"`+lay+`","playlist_id":"`+fallbackPl+`"}`); res.code != http.StatusOK {
		t.Fatalf("assign device: %d %s", res.code, res.raw)
	}

	sc := f.made(t, "/v1/schedules", `{"name":"Lunch","playlist_id":"`+lunchPl+`","days":[0,1,2,3,4,5,6],"start":"11:00","end":"15:00","timezone":"Asia/Colombo","device_ids":["`+f.acmeDeviceID+`"]}`)

	told := len(link.messages(devicewire.TypeManifestAvailable))

	for _, spec := range []struct{ path, label string }{
		{"/v1/layouts/" + lay + "/publish", "layout"},
		{"/v1/playlists/" + fallbackPl + "/publish", "fallback playlist"},
		{"/v1/playlists/" + lunchPl + "/publish", "lunch playlist"},
	} {
		if res := f.acme(t, http.MethodPost, spec.path, ""); res.code != http.StatusOK || res.body["status"] != "published" {
			t.Fatalf("publish %s: %d %s", spec.label, res.code, res.raw)
		}
	}

	if n := len(link.messages(devicewire.TypeManifestAvailable)); n <= told {
		t.Fatalf("expected manifest_available after publishing assigned content; before=%d after=%d", told, n)
	}

	m := f.manifest(t, f.acmeDeviceID)

	if m.Default != (devicewire.Target{Kind: devicewire.TargetLayout, Ref: lay}) {
		t.Fatalf("default target: %+v", m.Default)
	}
	if len(m.Layouts[lay].Zones) != 1 || m.Layouts[lay].Zones[0].Content.Kind != devicewire.ContentWidget || m.Layouts[lay].Zones[0].Content.Ref != wdg {
		t.Fatalf("layout zone: %+v", m.Layouts[lay].Zones)
	}
	w := m.Widgets[wdg]
	if w.Type != "menu" {
		t.Fatalf("widget type: %q", w.Type)
	}
	menuSnap, ok := w.Config["menu"].(map[string]any)
	if !ok || menuSnap["name"] != "Main Menu" {
		t.Fatalf("embedded menu: %#v", w.Config["menu"])
	}
	sections, _ := menuSnap["sections"].([]any)
	if len(sections) != 2 {
		t.Fatalf("sections: %#v", sections)
	}
	burgers, _ := sections[0].(map[string]any)
	if burgers["name"] != "Burgers" {
		t.Fatalf("first section: %#v", burgers)
	}
	items, _ := burgers["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("burger items: %#v", items)
	}
	item, _ := items[0].(map[string]any)
	if item["name"] != "Classic Burger" || item["price_cents"] != float64(120000) || item["currency"] != "LKR" {
		t.Fatalf("burger item: %#v", item)
	}

	if len(m.Schedules) != 1 || m.Schedules[0].ID != sc || m.Schedules[0].Start != "11:00" || m.Schedules[0].End != "15:00" ||
		m.Schedules[0].Timezone != "Asia/Colombo" || m.Schedules[0].Target.Ref != lunchPl {
		t.Fatalf("schedule: %+v", m.Schedules)
	}
	if _, ok := m.Playlists[fallbackPl]; !ok {
		t.Fatalf("fallback playlist missing from manifest")
	}
	if _, ok := m.Playlists[lunchPl]; !ok {
		t.Fatalf("lunch playlist missing from manifest")
	}

	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("nexiq core manifest (excerpt length %d bytes)", len(raw))
}

func TestNEXIQCoreFlowSafetyCases(t *testing.T) {
	t.Run("stale menu publish refused", func(t *testing.T) {
		f := newAPIFixture(t, nil)
		menu := f.made(t, "/v1/menus", `{"name":"Main Menu","sections":[{"name":"Mains","items":[]}]}`)
		etag := f.menuETag(t, menu)
		if res := f.acmeIf(t, http.MethodPost, "/v1/menus/"+menu+"/publish", etag, ""); res.code != http.StatusOK {
			t.Fatalf("first publish: %d %s", res.code, res.raw)
		}
		stale := `"1"`
		if etag == stale {
			stale = `"0"`
		}
		if res := f.acmeIf(t, http.MethodPost, "/v1/menus/"+menu+"/publish", stale, ""); res.code != http.StatusPreconditionFailed || res.problem(t) != "version_conflict" {
			t.Fatalf("stale publish: %d %s", res.code, res.raw)
		}
	})

	t.Run("draft playlist on scheduled screen not in manifest", func(t *testing.T) {
		f := newAPIFixture(t, nil)
		pl := f.made(t, "/v1/playlists", `{"name":"Lunch","items":[{"layout":{"title":"Hi"},"duration_sec":5}]}`)
		f.made(t, "/v1/schedules", `{"name":"Lunch","playlist_id":"`+pl+`","days":[1],"start":"11:00","end":"15:00","timezone":"Asia/Colombo","device_ids":["`+f.acmeDeviceID+`"]}`)
		m := f.manifest(t, f.acmeDeviceID)
		if len(m.Schedules) != 0 {
			t.Fatalf("draft schedule leaked: %+v", m.Schedules)
		}
	})

	t.Run("menu widget without published menu omits menu payload", func(t *testing.T) {
		f := newAPIFixture(t, nil)
		menu := f.made(t, "/v1/menus", `{"name":"Draft Only","sections":[{"name":"Mains","items":[]}]}`)
		wdg := f.made(t, "/v1/widgets", `{"name":"Board","type":"menu","config":{"menu_id":"`+menu+`"}}`)
		lay := f.made(t, "/v1/layouts", `{"name":"Board","zones":[{"id":"z1","name":"Main","x":0,"y":0,"w":100,"h":100,"zone_type":"widget","widget_id":"`+wdg+`"}]}`)
		if res := f.acme(t, http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, `{"layout_id":"`+lay+`"}`); res.code != http.StatusOK {
			t.Fatal(res.raw)
		}
		if res := f.acme(t, http.MethodPost, "/v1/layouts/"+lay+"/publish", ""); res.code != http.StatusOK {
			t.Fatal(res.raw)
		}
		m := f.manifest(t, f.acmeDeviceID)
		cfg := m.Widgets[wdg].Config
		if _, has := cfg["menu"]; has {
			t.Fatalf("unpublished menu embedded: %#v", cfg)
		}
	})
}
