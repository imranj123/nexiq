package api_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

// Server-owned fields cannot be written: with a typed contract a request
// naming one is refused outright.
func TestServerOwnedFieldsAreRefused(t *testing.T) {
	f := newAPIFixture(t, nil)
	globex := globexID(t, f)

	for _, body := range []string{
		`{"name":"Menu","id":"pl_forged"}`,
		`{"name":"Menu","org_id":"` + globex + `"}`,
		`{"name":"Menu","status":"published"}`,
		`{"name":"Menu","updated_at":"1999-01-01T00:00:00Z"}`,
	} {
		res := f.acme(t, http.MethodPost, "/v1/playlists", body)
		if res.code != http.StatusUnprocessableEntity || res.problem(t) != "validation_failed" {
			t.Errorf("create %s: %d %s", body, res.code, res.raw)
		}
	}
	res := f.acme(t, http.MethodPost, "/v1/playlists", `{"name":"Menu"}`)
	if res.code != http.StatusCreated || res.body["status"] != "draft" || res.body["org_id"] != nil {
		t.Fatalf("create: %d %s", res.code, res.raw)
	}
	id, _ := res.body["id"].(string)
	if res := f.acme(t, http.MethodPatch, "/v1/playlists/"+id, `{"name":"Lunch","status":"published"}`); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("patch with status: %d %s", res.code, res.raw)
	}
	res = f.acme(t, http.MethodPatch, "/v1/playlists/"+id, `{"name":"Lunch"}`)
	if res.code != http.StatusOK || res.body["id"] != id || res.body["status"] != "draft" || res.body["name"] != "Lunch" {
		t.Fatalf("patch: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPost, "/v1/layouts", `{"name":"Mine","is_template":true}`); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("layout with is_template: %d", res.code)
	}
}

func TestWritesMayNotReferenceAnotherOrgsContent(t *testing.T) {
	f := newAPIFixture(t, nil)
	medG := f.globexMade(t, "/v1/media", `{"name":"theirs","url":"https://example.com/g.png"}`)
	plG := f.globexMade(t, "/v1/playlists", `{"name":"theirs"}`)
	wdgG := f.globexMade(t, "/v1/widgets", `{"name":"theirs","type":"clock"}`)
	fldG := f.globexMade(t, "/v1/folders", `{"name":"theirs"}`)
	zone := `{"id":"z","name":"Main","x":0,"y":0,"w":100,"h":100,`
	for _, tc := range []struct{ name, path, body string }{
		{"playlist item → globex media", "/v1/playlists", `{"name":"x","items":[{"kind":"image","asset_id":"` + medG + `"}]}`},
		{"layout zone → globex playlist", "/v1/layouts", `{"name":"x","zones":[` + zone + `"playlist_id":"` + plG + `"}]}`},
		{"layout zone → globex widget", "/v1/layouts", `{"name":"x","zones":[` + zone + `"widget_id":"` + wdgG + `"}]}`},
		{"schedule → globex playlist", "/v1/schedules", `{"name":"x","playlist_id":"` + plG + `","days":[1],"start":"09:00","end":"17:00"}`},
		{"group → globex device", "/v1/groups", `{"name":"x","device_ids":["` + f.globexDeviceID + `"]}`},
		{"wall → globex device", "/v1/walls", `{"name":"x","rows":1,"cols":1,"device_ids":["` + f.globexDeviceID + `"]}`},
		{"approval → globex playlist", "/v1/approvals", `{"resource_type":"playlist","resource_id":"` + plG + `"}`},
		{"media → globex folder", "/v1/media", `{"name":"x","url":"https://example.com/a.png","folder_id":"` + fldG + `"}`},
	} {
		res := f.acme(t, http.MethodPost, tc.path, tc.body)
		if tc.name == "schedule → globex playlist" {
			// Playlist is resolved in-org first; another tenant's id is not found.
			if res.code != http.StatusNotFound || res.problem(t) != "not_found" {
				t.Errorf("%s: %d %s", tc.name, res.code, res.raw)
			}
			continue
		}
		if res.code != http.StatusBadRequest || res.problem(t) != "invalid_reference" {
			t.Errorf("%s: %d %s", tc.name, res.code, res.raw)
		}
	}
	// An approval for something that is not a playlist or layout is not
	// even a valid request.
	if res := f.acme(t, http.MethodPost, "/v1/approvals", `{"resource_type":"device","resource_id":"`+f.acmeDeviceID+`"}`); res.code != http.StatusUnprocessableEntity {
		t.Errorf("approval of a device: %d", res.code)
	}

	// The same writes pointing at acme's own content are fine.
	med := f.made(t, "/v1/media", `{"name":"ours","url":"https://example.com/a.png"}`)
	if res := f.acme(t, http.MethodPost, "/v1/playlists", `{"name":"x","items":[{"kind":"image","asset_id":"`+med+`"}]}`); res.code != http.StatusCreated {
		t.Fatalf("own media: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPost, "/v1/groups", `{"name":"x","device_ids":["`+f.acmeDeviceID+`"]}`); res.code != http.StatusCreated {
		t.Fatalf("own device: %d %s", res.code, res.raw)
	}
}

func TestContentIsInvisibleAcrossOrganizations(t *testing.T) {
	f := newAPIFixture(t, nil)
	plG := f.globexMade(t, "/v1/playlists", `{"name":"Theirs"}`)
	for _, tc := range []struct{ method, body string }{
		{http.MethodGet, ""}, {http.MethodPatch, `{"name":"Mine"}`}, {http.MethodDelete, ""},
	} {
		if res := f.acme(t, tc.method, "/v1/playlists/"+plG, tc.body); res.code != http.StatusNotFound {
			t.Errorf("%s another org's playlist: %d", tc.method, res.code)
		}
	}
	if res := f.acme(t, http.MethodGet, "/v1/playlists", ""); len(res.items(t)) != 0 {
		t.Fatalf("acme sees %s", res.raw)
	}
}

func TestApprovalRules(t *testing.T) {
	f := newAPIFixture(t, nil)
	editor := editorToken(t, f)
	as := func(tok, method, path, body string) response { return do(t, f.h, method, path, tok, "acme", body) }

	pl := as(editor, http.MethodPost, "/v1/playlists", `{"name":"Specials"}`)
	plID, _ := pl.body["id"].(string)

	apr := as(editor, http.MethodPost, "/v1/approvals", `{"resource_type":"playlist","resource_id":"`+plID+`","note":"please"}`)
	if apr.code != http.StatusCreated || apr.body["status"] != "pending" || apr.body["requester"] != "editor@acme.test" || apr.body["resource_name"] != "Specials" {
		t.Fatalf("create approval: %d %s", apr.code, apr.raw)
	}
	aprID, _ := apr.body["id"].(string)

	if res := as(editor, http.MethodPost, "/v1/approvals/"+aprID+"/approve", ""); res.code != http.StatusForbidden {
		t.Fatalf("editor approving: %d", res.code)
	}
	if res := as(editor, http.MethodPatch, "/v1/approvals/"+aprID, `{"status":"approved"}`); res.code < 400 {
		t.Fatalf("patching an approval: %d", res.code)
	}
	res := as(f.acmeToken, http.MethodPost, "/v1/approvals/"+aprID+"/approve", `{"note":"looks good"}`)
	if res.code != http.StatusOK || res.body["status"] != "approved" || res.body["reviewer"] != "owner@acme.test" || res.body["review_note"] != "looks good" {
		t.Fatalf("owner approving: %d %s", res.code, res.raw)
	}
	if res := as(f.acmeToken, http.MethodPost, "/v1/approvals/"+aprID+"/reject", ""); res.code != http.StatusConflict || res.problem(t) != "already_decided" {
		t.Fatalf("deciding twice: %d %s", res.code, res.raw)
	}
	if res := as(f.acmeToken, http.MethodGet, "/v1/playlists/"+plID, ""); res.body["status"] != "published" {
		t.Fatalf("approved playlist: %s", res.raw)
	}

	// Nobody approves their own submission, but may withdraw (reject) it.
	own := as(f.acmeToken, http.MethodPost, "/v1/approvals", `{"resource_type":"playlist","resource_id":"`+plID+`"}`)
	ownID, _ := own.body["id"].(string)
	if res := as(f.acmeToken, http.MethodPost, "/v1/approvals/"+ownID+"/approve", ""); res.code != http.StatusForbidden || res.problem(t) != "self_approval" {
		t.Fatalf("self-approval: %d %s", res.code, res.raw)
	}
	if res := as(f.acmeToken, http.MethodPost, "/v1/approvals/"+ownID+"/reject", ""); res.code != http.StatusOK {
		t.Fatalf("withdrawing one's own: %d %s", res.code, res.raw)
	}
}

func TestTemplatesAreReadOnly(t *testing.T) {
	f := newAPIFixture(t, nil)
	res := f.acme(t, http.MethodGet, "/v1/layouts", "")
	if items := res.items(t); res.code != http.StatusOK || len(items) != 2 {
		t.Fatalf("layouts: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPatch, "/v1/layouts/tpl_fullscreen", `{"name":"Mine now"}`); res.code != http.StatusForbidden || res.problem(t) != "template_read_only" {
		t.Fatalf("patch template: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodDelete, "/v1/layouts/tpl_fullscreen", ""); res.code != http.StatusForbidden {
		t.Fatalf("delete template: %d", res.code)
	}
	dup := f.acme(t, http.MethodPost, "/v1/layouts/tpl_fullscreen/duplicate", "")
	zones, _ := dup.body["zones"].([]any)
	if dup.code != http.StatusCreated || dup.body["is_template"] != false || dup.body["name"] != "Fullscreen copy" || len(zones) != 1 {
		t.Fatalf("duplicate: %d %s", dup.code, dup.raw)
	}
}

func TestOwnerOnlyCatalogActions(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	link.online[f.acmeDeviceID] = true
	editor := editorToken(t, f)
	as := func(tok, method, path, body string) response { return do(t, f.h, method, path, tok, "acme", body) }

	pl := as(editor, http.MethodPost, "/v1/playlists", `{"name":"Menu"}`)
	plID, _ := pl.body["id"].(string)
	if _, err := f.store.UpdateDevice(context.Background(), f.acmeID, f.acmeDeviceID,
		store.DevicePatch{PlaylistID: store.OptionalID{Set: true, Value: plID}}); err != nil {
		t.Fatal(err)
	}
	if res := as(editor, http.MethodPost, "/v1/playlists/"+plID+"/publish", ""); res.code != http.StatusForbidden {
		t.Fatalf("editor publish: %d", res.code)
	}
	if res := as(f.acmeToken, http.MethodPost, "/v1/playlists/"+plID+"/publish", ""); res.code != http.StatusOK || res.body["status"] != "published" {
		t.Fatalf("owner publish: %d %s", res.code, res.raw)
	}
	if n := len(link.messages(devicewire.TypeManifestAvailable)); n != 1 {
		t.Fatalf("publishing told the screen %d times, want 1", n)
	}

	if res := as(editor, http.MethodPost, "/v1/mesh/servers", `{"name":"hub","role":"hub"}`); res.code != http.StatusForbidden {
		t.Fatalf("editor adding a mesh server: %d", res.code)
	}
	srv := as(f.acmeToken, http.MethodPost, "/v1/mesh/servers", `{"name":"hub","role":"hub"}`)
	if srv.code != http.StatusCreated || srv.body["consent"] != false {
		t.Fatalf("mesh create: %d %s", srv.code, srv.raw)
	}
	srvID, _ := srv.body["id"].(string)
	if res := as(f.acmeToken, http.MethodPost, "/v1/mesh/servers/"+srvID+"/consent", `{"grant":true}`); res.code != http.StatusOK || res.body["consent"] != true {
		t.Fatalf("mesh consent: %d %s", res.code, res.raw)
	}
}

func TestMediaFoldersAndNullableFields(t *testing.T) {
	f := newAPIFixture(t, nil)
	fld := f.acme(t, http.MethodPost, "/v1/folders", `{"name":"Menus"}`)
	fldID, _ := fld.body["id"].(string)
	med := f.acme(t, http.MethodPost, "/v1/media", `{"name":"a","url":"https://example.com/a.png","kind":"image","folder_id":"`+fldID+`"}`)
	if med.code != http.StatusCreated || med.body["folder_id"] != fldID || med.body["tags"] == nil {
		t.Fatalf("create media: %d %s", med.code, med.raw)
	}
	medID, _ := med.body["id"].(string)
	// null files it at the top level.
	if res := f.acme(t, http.MethodPatch, "/v1/media/"+medID, `{"folder_id":null}`); res.code != http.StatusOK || res.body["folder_id"] != nil {
		t.Fatalf("unfile: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPatch, "/v1/media/"+medID, `{"folder_id":"`+fldID+`"}`); res.body["folder_id"] != fldID {
		t.Fatalf("refile: %s", res.raw)
	}
	// Deleting the folder keeps the media, at the top level.
	if res := f.acme(t, http.MethodDelete, "/v1/folders/"+fldID, ""); res.code != http.StatusNoContent {
		t.Fatalf("delete folder: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodGet, "/v1/media/"+medID, ""); res.code != http.StatusOK || res.body["folder_id"] != nil {
		t.Fatalf("media after its folder went: %d %s", res.code, res.raw)
	}
}

func TestPagination(t *testing.T) {
	f := newAPIFixture(t, nil)
	for i := range 5 {
		if res := f.acme(t, http.MethodPost, "/v1/playlists", fmt.Sprintf(`{"name":"P%d"}`, i)); res.code != http.StatusCreated {
			t.Fatalf("create: %d %s", res.code, res.raw)
		}
	}
	seen := map[string]bool{}
	path, pages := "/v1/playlists?limit=2", 0
	for {
		res := f.acme(t, http.MethodGet, path, "")
		pages++
		for _, it := range res.items(t) {
			id, _ := it["id"].(string)
			if seen[id] {
				t.Fatalf("%s served twice", id)
			}
			seen[id] = true
		}
		next, _ := res.body["next_cursor"].(string)
		if next == "" {
			break
		}
		path = "/v1/playlists?limit=2&cursor=" + url.QueryEscape(next)
	}
	if len(seen) != 5 || pages != 3 {
		t.Fatalf("saw %d playlists over %d pages, want 5 over 3", len(seen), pages)
	}
	if res := f.acme(t, http.MethodGet, "/v1/playlists?cursor=not-a-cursor", ""); res.code != http.StatusBadRequest || res.problem(t) != "invalid_cursor" {
		t.Fatalf("bad cursor: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodGet, "/v1/playlists?limit=501", ""); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("limit 501: %d", res.code)
	}
}

func TestProblemsDescribeValidationFailures(t *testing.T) {
	f := newAPIFixture(t, nil)
	res := f.acme(t, http.MethodPost, "/v1/schedules", `{"name":"","playlist_id":"pl_x","days":[],"start":"9am","end":"17:00"}`)
	if res.code != http.StatusUnprocessableEntity || res.problem(t) != "validation_failed" {
		t.Fatalf("%d %s", res.code, res.raw)
	}
	errs, _ := res.body["errors"].([]any)
	locations := map[string]bool{}
	for _, e := range errs {
		m, _ := e.(map[string]any)
		loc, _ := m["location"].(string)
		locations[loc] = true
	}
	for _, want := range []string{"body.name", "body.days", "body.start"} {
		if !locations[want] {
			t.Errorf("no error at %s: %s", want, res.raw)
		}
	}
	if res.body["instance"] != "/v1/schedules" {
		t.Errorf("instance = %v", res.body["instance"])
	}
}

func TestUnknownEndpointsAreProblems(t *testing.T) {
	f := newAPIFixture(t, nil)
	res := f.acme(t, http.MethodGet, "/v1/no-such-thing", "")
	if res.code != http.StatusNotFound || res.problem(t) != "not_found" {
		t.Fatalf("%d %s", res.code, res.raw)
	}
}

func TestReports(t *testing.T) {
	f := newAPIFixture(t, nil)
	res := f.acme(t, http.MethodGet, "/v1/reports/uptime", "")
	devices, _ := res.body["devices"].([]any)
	if res.code != http.StatusOK || len(devices) != 1 || res.body["window_hours"] != float64(24) {
		t.Fatalf("uptime: %d %s", res.code, res.raw)
	}
	res = f.acme(t, http.MethodGet, "/v1/reports/plays", "")
	if plays, _ := res.body["plays"].([]any); res.code != http.StatusOK || plays == nil {
		t.Fatalf("plays: %d %s", res.code, res.raw)
	}
}
