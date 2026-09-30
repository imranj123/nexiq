package api_test

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// The endpoints the web consoles rely on beyond P3: workspaces, schedule and
// group edits, inventory lifecycle and trend series.

func TestWorkspaceLifecycle(t *testing.T) {
	f := newAPIFixture(t, nil)

	r := f.acme(t, http.MethodPost, "/v1/workspaces", `{"name":" Lobby "}`)
	if r.code != http.StatusCreated || r.body["name"] != "Lobby" {
		t.Fatalf("create: %d %s", r.code, r.raw)
	}
	id, _ := r.body["id"].(string)
	if r := f.acme(t, http.MethodPatch, "/v1/workspaces/"+id, `{"name":"Front of house"}`); r.code != http.StatusOK ||
		r.body["name"] != "Front of house" {
		t.Fatalf("rename: %d %s", r.code, r.raw)
	}
	// Another organization's owner can't see it.
	globex := mobileSession(t, f.store, "owner@globex.test", "globex")
	if r := do(t, f.h, http.MethodPatch, "/v1/workspaces/"+id, globex, "globex", `{"name":"x"}`); r.code != http.StatusNotFound {
		t.Fatalf("cross-org rename: %d %s", r.code, r.raw)
	}

	// A workspace with screens can't be deleted.
	if r := f.acme(t, http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, `{"workspace_id":"`+id+`"}`); r.code != http.StatusOK {
		t.Fatalf("move screen: %d %s", r.code, r.raw)
	}
	r = f.acme(t, http.MethodDelete, "/v1/workspaces/"+id, "")
	if r.code != http.StatusConflict || r.problem(t) != "workspace_in_use" {
		t.Fatalf("delete busy: %d %s", r.code, r.raw)
	}
	if r := f.acme(t, http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, `{"workspace_id":null}`); r.code != http.StatusOK {
		t.Fatalf("move screen out: %d %s", r.code, r.raw)
	}
	if r := f.acme(t, http.MethodDelete, "/v1/workspaces/"+id, ""); r.code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", r.code, r.raw)
	}
	audit := f.acme(t, http.MethodGet, "/v1/org/audit?action=workspace.", "")
	if n := len(audit.items(t)); n != 3 {
		t.Fatalf("audit has %d workspace entries, want created, renamed, deleted: %s", n, audit.raw)
	}
}

func TestSchedulesAndGroupsCanBeEdited(t *testing.T) {
	f := newAPIFixture(t, nil)

	pl := f.acme(t, http.MethodPost, "/v1/playlists", `{"name":"Menu"}`)
	plID, _ := pl.body["id"].(string)
	g := f.acme(t, http.MethodPost, "/v1/groups", `{"name":"Counter","device_ids":["`+f.acmeDeviceID+`"]}`)
	groupID, _ := g.body["id"].(string)
	if g.code != http.StatusCreated {
		t.Fatalf("group: %d %s", g.code, g.raw)
	}

	sc := f.acme(t, http.MethodPost, "/v1/schedules",
		`{"name":"Lunch","playlist_id":"`+plID+`","group_ids":["`+groupID+`"],"days":[1,2],"start":"11:00","end":"14:00"}`)
	if sc.code != http.StatusCreated {
		t.Fatalf("schedule: %d %s", sc.code, sc.raw)
	}
	scID, _ := sc.body["id"].(string)

	r := f.acme(t, http.MethodPatch, "/v1/schedules/"+scID, `{"end":"15:00","timezone":"Europe/London"}`)
	if r.code != http.StatusOK || r.body["end"] != "15:00" || r.body["start"] != "11:00" || r.body["timezone"] != "Europe/London" {
		t.Fatalf("patch schedule: %d %s", r.code, r.raw)
	}
	// Targets must be this organization's.
	other := do(t, f.h, http.MethodPost, "/v1/groups", mobileSession(t, f.store, "owner@globex.test", "globex"), "globex",
		`{"name":"Theirs"}`)
	theirs, _ := other.body["id"].(string)
	r = f.acme(t, http.MethodPatch, "/v1/schedules/"+scID, `{"group_ids":["`+theirs+`"]}`)
	if r.code != http.StatusBadRequest || r.problem(t) != "invalid_reference" {
		t.Fatalf("foreign group: %d %s", r.code, r.raw)
	}

	if r := f.acme(t, http.MethodPatch, "/v1/groups/"+groupID, `{"name":"Counters","device_ids":[]}`); r.code != http.StatusOK ||
		r.body["name"] != "Counters" {
		t.Fatalf("patch group: %d %s", r.code, r.raw)
	}
	for _, path := range []string{"/v1/schedules/" + scID, "/v1/groups/" + groupID} {
		if r := f.acme(t, http.MethodDelete, path, ""); r.code != http.StatusNoContent {
			t.Fatalf("delete %s: %d %s", path, r.code, r.raw)
		}
	}
	if n := len(f.acme(t, http.MethodGet, "/v1/schedules", "").items(t)); n != 0 {
		t.Fatalf("%d schedules left", n)
	}
}

func TestInventoryLifecycle(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)

	r := do(t, f.h, http.MethodGet, "/v1/inventory/devices/"+f.acmeDeviceID, f.masterToken, "", "")
	if r.code != http.StatusOK || r.body["org_id"] != f.acmeID {
		t.Fatalf("get: %d %s", r.code, r.raw)
	}
	if r := do(t, f.h, http.MethodGet, "/v1/inventory/devices/dev_nope", f.masterToken, "", ""); r.code != http.StatusNotFound {
		t.Fatalf("get unknown: %d", r.code)
	}

	r = do(t, f.h, http.MethodPost, "/v1/inventory/devices/"+f.acmeDeviceID+"/unassign", f.masterToken, "", "")
	if r.code != http.StatusOK || r.body["status"] != "unassigned" || r.body["org_id"] != nil {
		t.Fatalf("unassign: %d %s", r.code, r.raw)
	}
	if len(link.released) != 1 || link.released[0] != f.acmeDeviceID {
		t.Fatalf("released sockets = %v", link.released)
	}
	// The organization that lost it sees it in its audit trail.
	if n := len(f.acme(t, http.MethodGet, "/v1/org/audit?action=device.unassigned", "").items(t)); n != 1 {
		t.Fatalf("acme audit entries: %d", n)
	}

	r = do(t, f.h, http.MethodPost, "/v1/inventory/devices/"+f.acmeDeviceID+"/retire", f.masterToken, "", "")
	if r.code != http.StatusOK || r.body["status"] != "retired" {
		t.Fatalf("retire: %d %s", r.code, r.raw)
	}
	r = do(t, f.h, http.MethodPost, "/v1/inventory/devices/"+f.acmeDeviceID+"/unassign", f.masterToken, "", "")
	if r.code != http.StatusConflict {
		t.Fatalf("unassign retired: %d %s", r.code, r.raw)
	}
}

func TestTrendSeries(t *testing.T) {
	f := newAPIFixture(t, nil)
	if err := f.store.SnapshotFleet(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}

	r := do(t, f.h, http.MethodGet, "/v1/platform/stats/series?days=7", f.masterToken, "", "")
	if r.code != http.StatusOK {
		t.Fatalf("series: %d %s", r.code, r.raw)
	}
	for _, key := range []string{"new_organizations", "activations"} {
		days, _ := r.body[key].([]any)
		if len(days) != 7 {
			t.Fatalf("%s has %d days, want 7: %s", key, len(days), r.raw)
		}
	}
	today, _ := r.body["activations"].([]any)
	if last, _ := today[6].(map[string]any); last["count"] != float64(2) {
		t.Fatalf("activations today = %v, want both fixture screens", last)
	}
	if fleet, _ := r.body["fleet"].([]any); len(fleet) != 1 {
		t.Fatalf("fleet = %v", fleet)
	}

	r = f.acme(t, http.MethodGet, "/v1/reports/fleet?days=7", "")
	if r.code != http.StatusOK || r.body["claimed"] != float64(1) {
		t.Fatalf("fleet report: %d %s", r.code, r.raw)
	}
	if h, _ := r.body["history"].([]any); len(h) != 1 {
		t.Fatalf("history = %s", r.raw)
	}

	members := do(t, f.h, http.MethodGet, "/v1/platform/orgs/"+f.acmeID+"/members", f.masterToken, "", "")
	if members.code != http.StatusOK || len(decodeArray(t, members.raw)) == 0 {
		t.Fatalf("platform members: %d %s", members.code, members.raw)
	}
	ws := do(t, f.h, http.MethodGet, "/v1/platform/orgs/"+f.acmeID+"/workspaces", f.masterToken, "", "")
	if ws.code != http.StatusOK {
		t.Fatalf("platform workspaces: %d %s", ws.code, ws.raw)
	}
}
