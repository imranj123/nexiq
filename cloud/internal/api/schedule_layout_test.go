package api_test

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/nexiq/signage/protocol/devicewire"
)

func TestScheduleLayoutTarget(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	link.online[f.acmeDeviceID] = true

	wdg := f.made(t, "/v1/widgets", `{"name":"Board","type":"menu","config":{"menu_id":"`+f.made(t, "/v1/menus", `{"name":"Lunch","sections":[]}`)+`"}}`)
	lay := f.made(t, "/v1/layouts", `{"name":"Lunch layout","zones":[{"id":"z1","name":"Main","x":0,"y":0,"w":100,"h":100,"zone_type":"widget","widget_id":"`+wdg+`"}]}`)
	pl := f.made(t, "/v1/playlists", `{"name":"Generic","items":[{"layout":{"title":"x"},"duration_sec":5}]}`)

	if res := f.acme(t, http.MethodPost, "/v1/schedules", `{"name":"Both","playlist_id":"`+pl+`","layout_id":"`+lay+`","days":[1],"start":"11:00","end":"15:00"}`); res.code != http.StatusBadRequest {
		t.Fatalf("both targets: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPost, "/v1/schedules", `{"name":"Neither","days":[1],"start":"11:00","end":"15:00"}`); res.code != http.StatusBadRequest {
		t.Fatalf("neither target: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPost, "/v1/schedules", `{"name":"Draft layout","layout_id":"`+lay+`","days":[1],"start":"11:00","end":"15:00","device_ids":["`+f.acmeDeviceID+`"]}`); res.code != http.StatusConflict || res.problem(t) != "conflict" {
		t.Fatalf("unpublished layout schedule: %d %s", res.code, res.raw)
	}

	if res := f.acme(t, http.MethodPost, "/v1/layouts/"+lay+"/publish", ""); res.code != http.StatusOK {
		t.Fatalf("publish layout: %d %s", res.code, res.raw)
	}

	scPl := f.made(t, "/v1/schedules", `{"name":"Playlist slot","playlist_id":"`+pl+`","days":[1],"start":"09:00","end":"10:00","device_ids":["`+f.acmeDeviceID+`"]}`)
	scLay := f.made(t, "/v1/schedules", `{"name":"Layout slot","layout_id":"`+lay+`","days":[1],"start":"11:00","end":"15:00","device_ids":["`+f.acmeDeviceID+`"]}`)

	if res := f.acme(t, http.MethodPost, "/v1/playlists/"+pl+"/publish", ""); res.code != http.StatusOK {
		t.Fatalf("publish playlist: %d %s", res.code, res.raw)
	}

	m := f.manifest(t, f.acmeDeviceID)
	if len(m.Schedules) != 2 {
		t.Fatalf("schedules: %+v", m.Schedules)
	}
	var sawPl, sawLay bool
	for _, s := range m.Schedules {
		switch s.ID {
		case scPl:
			sawPl = s.Target == (devicewire.Target{Kind: devicewire.TargetPlaylist, Ref: pl})
		case scLay:
			sawLay = s.Target == (devicewire.Target{Kind: devicewire.TargetLayout, Ref: lay})
		}
	}
	if !sawPl || !sawLay {
		t.Fatalf("manifest targets: %+v", m.Schedules)
	}
	if _, ok := m.Layouts[lay]; !ok {
		t.Fatalf("layout missing from manifest: %+v", m.Layouts)
	}
}

func TestLayoutScheduleOvernight(t *testing.T) {
	f := newAPIFixture(t, nil)
	lay := f.made(t, "/v1/layouts", `{"name":"Night","zones":[{"id":"z1","name":"Main","x":0,"y":0,"w":100,"h":100,"zone_type":"content"}]}`)
	if res := f.acme(t, http.MethodPost, "/v1/layouts/"+lay+"/publish", ""); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	sc := f.made(t, "/v1/schedules", `{"name":"Overnight","layout_id":"`+lay+`","days":[1,2,3,4,5,6,0],"start":"22:00","end":"06:00","device_ids":["`+f.acmeDeviceID+`"]}`)
	m := f.manifest(t, f.acmeDeviceID)
	if len(m.Schedules) != 1 || m.Schedules[0].ID != sc || m.Schedules[0].Target.Kind != devicewire.TargetLayout {
		t.Fatalf("overnight layout schedule: %+v", m.Schedules)
	}
}

func TestLayoutSchedulePublishSafety(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	link.online[f.acmeDeviceID] = true

	menuProd := f.made(t, "/v1/products", `{"name":"Item","price_cents":100,"currency":"USD"}`)
	menu := f.made(t, "/v1/menus", `{"name":"Lunch","sections":[{"name":"M","items":[{"product_id":"`+menuProd+`"}]}]}`)
	if res := f.acme(t, http.MethodPost, "/v1/menus/"+menu+"/publish", ""); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	wdg := f.made(t, "/v1/widgets", `{"name":"Menu","type":"menu","config":{"menu_id":"`+menu+`"}}`)
	lay := f.made(t, "/v1/layouts", `{"name":"Lunch board","zones":[{"id":"z1","name":"Main","x":0,"y":0,"w":100,"h":100,"zone_type":"widget","widget_id":"`+wdg+`"}]}`)
	if res := f.acme(t, http.MethodPost, "/v1/layouts/"+lay+"/publish", ""); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	f.made(t, "/v1/schedules", `{"name":"Lunch","layout_id":"`+lay+`","days":[1],"start":"11:00","end":"15:00","device_ids":["`+f.acmeDeviceID+`"]}`)

	m1 := f.manifest(t, f.acmeDeviceID)
	v1 := m1.Widgets[wdg].Config["menu"]
	if v1 == nil {
		t.Fatalf("menu snapshot missing: %+v", m1.Widgets[wdg])
	}

	draftProd := f.made(t, "/v1/products", `{"name":"Draft only","price_cents":200,"currency":"USD"}`)
	if res := f.acme(t, http.MethodPatch, "/v1/menus/"+menu, `{"sections":[{"name":"M","items":[{"product_id":"`+draftProd+`"}]}]}`); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	m2 := f.manifest(t, f.acmeDeviceID)
	if !reflect.DeepEqual(m2.Widgets[wdg].Config["menu"], v1) {
		t.Fatalf("draft menu edit changed scheduled manifest")
	}

	if res := f.acme(t, http.MethodPost, "/v1/menus/"+menu+"/publish", ""); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	m3 := f.manifest(t, f.acmeDeviceID)
	if reflect.DeepEqual(m3.Widgets[wdg].Config["menu"], v1) {
		t.Fatalf("published menu did not update manifest")
	}
}
