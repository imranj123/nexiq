package api_test

import (
	"net/http"
	"testing"

	"github.com/nexiq/signage/protocol/devicewire"
)

func (f *apiFixture) acmeIf(t *testing.T, method, path, ifMatch, body string) response {
	t.Helper()
	return doWith(t, f.h, method, path, f.acmeToken, "acme", body, map[string]string{"If-Match": ifMatch})
}

// A change based on an old version is refused, so two people editing the
// same playlist cannot silently overwrite each other.
func TestStaleChangesAreRefused(t *testing.T) {
	f := newAPIFixture(t, nil)
	id := f.made(t, "/v1/playlists", `{"name":"Menu"}`)
	got := f.acme(t, http.MethodGet, "/v1/playlists/"+id, "")
	if got.header.Get("ETag") != `"1"` || got.body["version"] != float64(1) {
		t.Fatalf("new playlist: ETag %q %s", got.header.Get("ETag"), got.raw)
	}

	res := f.acmeIf(t, http.MethodPatch, "/v1/playlists/"+id, `"1"`, `{"name":"Lunch"}`)
	if res.code != http.StatusOK || res.body["version"] != float64(2) || res.header.Get("ETag") != `"2"` {
		t.Fatalf("change on the current version: %d %s", res.code, res.raw)
	}
	// Someone who loaded version 1 is told, not overwritten.
	res = f.acmeIf(t, http.MethodPatch, "/v1/playlists/"+id, `"1"`, `{"name":"Dinner"}`)
	if res.code != http.StatusPreconditionFailed || res.problem(t) != "version_conflict" {
		t.Fatalf("stale change: %d %s", res.code, res.raw)
	}
	if res := f.acmeIf(t, http.MethodDelete, "/v1/playlists/"+id, `W/"1"`, ""); res.code != http.StatusPreconditionFailed {
		t.Fatalf("stale delete: %d %s", res.code, res.raw)
	}
	// Without If-Match (or with *), the change applies to what is current.
	if res := f.acmeIf(t, http.MethodPatch, "/v1/playlists/"+id, "*", `{"name":"Supper"}`); res.code != http.StatusOK {
		t.Fatalf("If-Match *: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPatch, "/v1/playlists/"+id, `{"name":"Tea"}`); res.code != http.StatusOK || res.body["version"] != float64(4) {
		t.Fatalf("no If-Match: %d %s", res.code, res.raw)
	}
}

// Screens show what was published: editing the working copy changes
// nothing on them until someone publishes again.
func TestScreensShowWhatWasPublished(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	link.online[f.acmeDeviceID] = true
	med := f.made(t, "/v1/media", `{"name":"Burger","url":"https://cdn.test/burger.png"}`)
	sha := f.stored(t, med)
	pl := f.made(t, "/v1/playlists", `{"name":"Lunch","items":[{"asset_id":"`+med+`","duration_sec":7.6}]}`)

	// A draft on a screen shows nothing yet.
	if res := f.acme(t, http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, `{"playlist_id":"`+pl+`"}`); res.code != http.StatusOK {
		t.Fatalf("assign: %d %s", res.code, res.raw)
	}
	if m := f.manifest(t, f.acmeDeviceID); m.Default.Kind != devicewire.TargetNone || len(m.Playlists) != 0 {
		t.Fatalf("a draft reached the manifest: %+v", m)
	}
	told := len(link.messages(devicewire.TypeManifestAvailable))

	res := f.acme(t, http.MethodPost, "/v1/playlists/"+pl+"/publish", "")
	if res.code != http.StatusOK || res.body["status"] != "published" || res.body["has_unpublished_changes"] != false {
		t.Fatalf("publish: %d %s", res.code, res.raw)
	}
	if n := len(link.messages(devicewire.TypeManifestAvailable)); n != told+1 {
		t.Fatalf("publishing told the screen %d times", n-told)
	}
	m := f.manifest(t, f.acmeDeviceID)
	got := m.Playlists[pl]
	if m.Default != (devicewire.Target{Kind: devicewire.TargetPlaylist, Ref: pl}) || got.Name != "Lunch" || len(got.Items) != 1 ||
		got.Items[0].Asset != med || got.Items[0].DurationMS != 8000 || got.Items[0].Kind != "image" ||
		m.Assets[med].URL != "/v1/device/assets/"+sha || m.Assets[med].SHA256 == nil || *m.Assets[med].SHA256 != sha {
		t.Fatalf("published manifest: %+v", m)
	}

	// Editing: the screen keeps the published version, and is not told.
	told = len(link.messages(devicewire.TypeManifestAvailable))
	res = f.acme(t, http.MethodPatch, "/v1/playlists/"+pl, `{"name":"Brunch","items":[]}`)
	if res.code != http.StatusOK || res.body["has_unpublished_changes"] != true || res.body["status"] != "published" {
		t.Fatalf("edit after publishing: %d %s", res.code, res.raw)
	}
	if n := len(link.messages(devicewire.TypeManifestAvailable)); n != told {
		t.Fatalf("editing told the screen (%d → %d)", told, n)
	}
	res = f.acme(t, http.MethodPost, "/v1/playlists/"+pl+"/publish", "")
	if res.body["has_unpublished_changes"] != false {
		t.Fatalf("republish: %s", res.raw)
	}
	if n := len(link.messages(devicewire.TypeManifestAvailable)); n != told+1 {
		t.Fatalf("republishing told the screen %d times", n-told)
	}
	if m := f.manifest(t, f.acmeDeviceID); m.Playlists[pl].Name != "Brunch" || len(m.Playlists[pl].Items) != 0 {
		t.Fatalf("after republishing: %+v", m.Playlists[pl])
	}
}

// A layout's zones show widgets and media live and playlists as
// published; publishing the layout is what puts it on screens.
func TestPublishedLayoutsReachScreens(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	link.online[f.acmeDeviceID] = true
	// The first listing gives the organization its templates.
	if res := f.acme(t, http.MethodGet, "/v1/layouts", ""); res.code != http.StatusOK || len(res.items(t)) != 2 {
		t.Fatal(res.raw)
	}
	wdg := f.made(t, "/v1/widgets", `{"name":"Clock","type":"clock","config":{"timezone":"Europe/London"}}`)
	lay := f.made(t, "/v1/layouts", `{"name":"Board","zones":[{"id":"z1","name":"Top","x":0,"y":0,"w":100,"h":20,"zone_type":"widget","widget_id":"`+wdg+`"}]}`)
	if res := f.acme(t, http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, `{"layout_id":"`+lay+`"}`); res.code != http.StatusOK {
		t.Fatalf("assign layout: %d %s", res.code, res.raw)
	}
	if m := f.manifest(t, f.acmeDeviceID); m.Default.Kind != devicewire.TargetNone {
		t.Fatalf("a draft layout reached the manifest: %+v", m.Default)
	}
	told := len(link.messages(devicewire.TypeManifestAvailable))
	if res := f.acme(t, http.MethodPost, "/v1/layouts/"+lay+"/publish", ""); res.code != http.StatusOK || res.body["status"] != "published" {
		t.Fatalf("publish layout: %d %s", res.code, res.raw)
	}
	if n := len(link.messages(devicewire.TypeManifestAvailable)); n != told+1 {
		t.Fatalf("publishing told the screen %d times", n-told)
	}
	m := f.manifest(t, f.acmeDeviceID)
	zones := m.Layouts[lay].Zones
	if m.Default != (devicewire.Target{Kind: devicewire.TargetLayout, Ref: lay}) || len(zones) != 1 ||
		zones[0].Content != (devicewire.ZoneContent{Kind: devicewire.ContentWidget, Ref: wdg}) || m.Widgets[wdg].Type != "clock" {
		t.Fatalf("manifest: %+v", m)
	}
	// A widget is live: changing it tells the screens showing it.
	if res := f.acme(t, http.MethodPatch, "/v1/widgets/"+wdg, `{"config":{"timezone":"Asia/Tokyo"}}`); res.code != http.StatusOK {
		t.Fatalf("edit widget: %d %s", res.code, res.raw)
	}
	if n := len(link.messages(devicewire.TypeManifestAvailable)); n != told+2 {
		t.Fatalf("editing a shown widget told the screen %d times in all, want 2", n-told)
	}
	if m := f.manifest(t, f.acmeDeviceID); m.Widgets[wdg].Config["timezone"] != "Asia/Tokyo" {
		t.Fatalf("widget: %+v", m.Widgets[wdg])
	}
	// Templates are never published.
	if res := f.acme(t, http.MethodPost, "/v1/layouts/tpl_split/publish", ""); res.code != http.StatusForbidden || res.problem(t) != "template_read_only" {
		t.Fatalf("publish a template: %d %s", res.code, res.raw)
	}
}

// Schedules reach a screen directly and through its group; a playlist a
// schedule plays appears once published.
func TestSchedulesReachScreensThroughGroups(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	link.online[f.acmeDeviceID] = true
	pl := f.made(t, "/v1/playlists", `{"name":"Breakfast","items":[{"layout":{"title":"Coffee"},"duration_sec":5}]}`)
	grp := f.made(t, "/v1/groups", `{"name":"Front","device_ids":["`+f.acmeDeviceID+`"]}`)
	sc := f.made(t, "/v1/schedules", `{"name":"Mornings","playlist_id":"`+pl+`","days":[1,2,3,4,5],"start":"07:00","end":"11:00","group_ids":["`+grp+`"]}`)
	if m := f.manifest(t, f.acmeDeviceID); len(m.Schedules) != 0 {
		t.Fatalf("a schedule of a draft: %+v", m.Schedules)
	}
	told := len(link.messages(devicewire.TypeManifestAvailable))
	if res := f.acme(t, http.MethodPost, "/v1/playlists/"+pl+"/publish", ""); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	if n := len(link.messages(devicewire.TypeManifestAvailable)); n != told+1 {
		t.Fatalf("publishing a scheduled playlist told the screen %d times", n-told)
	}
	m := f.manifest(t, f.acmeDeviceID)
	if len(m.Schedules) != 1 || m.Schedules[0].ID != sc || m.Schedules[0].Scope != devicewire.ScopeGroup ||
		m.Schedules[0].Start != "07:00" || len(m.Schedules[0].Days) != 5 || m.Playlists[pl].Items[0].Kind != devicewire.TargetLayout ||
		m.Playlists[pl].Items[0].Slide["title"] != "Coffee" {
		t.Fatalf("manifest: %+v", m)
	}
	// Named directly too: the device scope wins.
	if res := f.acme(t, http.MethodPatch, "/v1/schedules/"+sc, `{"device_ids":["`+f.acmeDeviceID+`"]}`); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	if m := f.manifest(t, f.acmeDeviceID); len(m.Schedules) != 1 || m.Schedules[0].Scope != devicewire.ScopeDevice {
		t.Fatalf("direct: %+v", m.Schedules)
	}
	told = len(link.messages(devicewire.TypeManifestAvailable))
	if res := f.acme(t, http.MethodDelete, "/v1/schedules/"+sc, ""); res.code != http.StatusNoContent {
		t.Fatal(res.raw)
	}
	if n := len(link.messages(devicewire.TypeManifestAvailable)); n != told+1 {
		t.Fatalf("deleting the schedule told the screen %d times", n-told)
	}
	if m := f.manifest(t, f.acmeDeviceID); len(m.Schedules) != 0 {
		t.Fatalf("after delete: %+v", m.Schedules)
	}
}

// Nothing a screen, playlist, layout or schedule shows can be deleted from
// under it.
func TestContentInUseCannotBeDeleted(t *testing.T) {
	f := newAPIFixture(t, nil)
	med := f.made(t, "/v1/media", `{"name":"Burger","url":"https://cdn.test/b.png"}`)
	pl := f.made(t, "/v1/playlists", `{"name":"Lunch","items":[{"asset_id":"`+med+`"}]}`)
	res := f.acme(t, http.MethodDelete, "/v1/media/"+med, "")
	if res.code != http.StatusConflict || res.problem(t) != "in_use" {
		t.Fatalf("media in a playlist: %d %s", res.code, res.raw)
	}

	// Out of the working copy but still published: still in use.
	if res := f.acme(t, http.MethodPost, "/v1/playlists/"+pl+"/publish", ""); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	if res := f.acme(t, http.MethodPatch, "/v1/playlists/"+pl, `{"items":[]}`); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	if res := f.acme(t, http.MethodDelete, "/v1/media/"+med, ""); res.code != http.StatusConflict || res.problem(t) != "in_use" {
		t.Fatalf("media in a published playlist: %d %s", res.code, res.raw)
	}

	if res := f.acme(t, http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, `{"playlist_id":"`+pl+`"}`); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	res = f.acme(t, http.MethodDelete, "/v1/playlists/"+pl, "")
	if res.code != http.StatusConflict || res.problem(t) != "in_use" {
		t.Fatalf("playlist on a screen: %d %s", res.code, res.raw)
	}
	if detail, _ := res.body["detail"].(string); detail != "Screens are showing it. Remove it from there first." {
		t.Errorf("detail: %q", detail)
	}

	// Once nothing uses them, both go.
	if res := f.acme(t, http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, `{"playlist_id":null}`); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	if res := f.acme(t, http.MethodDelete, "/v1/playlists/"+pl, ""); res.code != http.StatusNoContent {
		t.Fatalf("delete unused playlist: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodDelete, "/v1/media/"+med, ""); res.code != http.StatusNoContent {
		t.Fatalf("delete unused media: %d %s", res.code, res.raw)
	}
}

// An approval publishes exactly what was reviewed; one request is open per
// playlist at a time.
func TestApprovalsPublishTheVersionReviewed(t *testing.T) {
	f := newAPIFixture(t, nil)
	editor := editorToken(t, f)
	as := func(tok, method, path, body string) response { return do(t, f.h, method, path, tok, "acme", body) }

	pl := as(editor, http.MethodPost, "/v1/playlists", `{"name":"Specials"}`)
	plID, _ := pl.body["id"].(string)
	apr := as(editor, http.MethodPost, "/v1/approvals", `{"resource_type":"playlist","resource_id":"`+plID+`"}`)
	aprID, _ := apr.body["id"].(string)
	if apr.code != http.StatusCreated || apr.body["resource_version"] != float64(1) {
		t.Fatalf("request: %d %s", apr.code, apr.raw)
	}
	if res := as(editor, http.MethodPost, "/v1/approvals", `{"resource_type":"playlist","resource_id":"`+plID+`"}`); res.code != http.StatusConflict || res.problem(t) != "already_pending" {
		t.Fatalf("second request: %d %s", res.code, res.raw)
	}

	// The editor changes it after asking: approving now would publish
	// something nobody reviewed.
	if res := as(editor, http.MethodPatch, "/v1/playlists/"+plID, `{"name":"Specials v2"}`); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	res := as(f.acmeToken, http.MethodPost, "/v1/approvals/"+aprID+"/approve", "")
	if res.code != http.StatusConflict || res.problem(t) != "changed_since_request" {
		t.Fatalf("approve a changed playlist: %d %s", res.code, res.raw)
	}
	if res := as(f.acmeToken, http.MethodGet, "/v1/playlists/"+plID, ""); res.body["status"] != "draft" {
		t.Fatalf("the refused approval published it: %s", res.raw)
	}

	// Withdraw, ask again, approve.
	if res := as(editor, http.MethodPost, "/v1/approvals/"+aprID+"/reject", `{"note":"asking again"}`); res.code != http.StatusOK {
		t.Fatalf("withdraw: %d %s", res.code, res.raw)
	}
	again := as(editor, http.MethodPost, "/v1/approvals", `{"resource_type":"playlist","resource_id":"`+plID+`"}`)
	againID, _ := again.body["id"].(string)
	if again.code != http.StatusCreated || again.body["resource_version"] != float64(2) {
		t.Fatalf("ask again: %d %s", again.code, again.raw)
	}
	if res := as(f.acmeToken, http.MethodPost, "/v1/approvals/"+againID+"/approve", ""); res.code != http.StatusOK || res.body["status"] != "approved" {
		t.Fatalf("approve: %d %s", res.code, res.raw)
	}
	got := as(f.acmeToken, http.MethodGet, "/v1/playlists/"+plID, "")
	if got.body["status"] != "published" || got.body["name"] != "Specials v2" || got.body["has_unpublished_changes"] != false {
		t.Fatalf("after approval: %s", got.raw)
	}

	// An editor withdraws their own request, never someone else's.
	other := f.made(t, "/v1/playlists", `{"name":"Owner's"}`)
	req := f.acme(t, http.MethodPost, "/v1/approvals", `{"resource_type":"playlist","resource_id":"`+other+`"}`)
	reqID, _ := req.body["id"].(string)
	if res := as(editor, http.MethodPost, "/v1/approvals/"+reqID+"/reject", ""); res.code != http.StatusForbidden || res.problem(t) != "insufficient_role" {
		t.Fatalf("editor rejecting the owner's request: %d %s", res.code, res.raw)
	}

	// The activity feed tells the story.
	acts := f.acme(t, http.MethodGet, "/v1/activity", "").items(t)
	actions := map[string]bool{}
	for _, a := range acts {
		action, _ := a["action"].(string)
		actions[action] = true
	}
	for _, want := range []string{"playlist.created", "playlist.updated", "approval.requested", "approval.rejected", "approval.approved"} {
		if !actions[want] {
			t.Errorf("activity lacks %s: %v", want, actions)
		}
	}
}

// Groups own their screens: a screen is in one group at most.
func TestAScreenIsInOneGroup(t *testing.T) {
	f := newAPIFixture(t, nil)
	a := f.made(t, "/v1/groups", `{"name":"Front","device_ids":["`+f.acmeDeviceID+`"]}`)
	b := f.made(t, "/v1/groups", `{"name":"Back","device_ids":["`+f.acmeDeviceID+`"]}`)
	groups := f.acme(t, http.MethodGet, "/v1/groups", "").items(t)
	byID := map[string][]any{}
	for _, g := range groups {
		id, _ := g["id"].(string)
		ids, _ := g["device_ids"].([]any)
		byID[id] = ids
	}
	if len(byID[a]) != 0 || len(byID[b]) != 1 {
		t.Fatalf("groups after moving the screen: %v", byID)
	}
	if res := f.acme(t, http.MethodGet, "/v1/devices/"+f.acmeDeviceID, ""); res.body["group_id"] != b {
		t.Fatalf("screen's group: %s", res.raw)
	}
	// Deleting the group lets the screen go.
	if res := f.acme(t, http.MethodDelete, "/v1/groups/"+b, ""); res.code != http.StatusNoContent {
		t.Fatal(res.raw)
	}
	if res := f.acme(t, http.MethodGet, "/v1/devices/"+f.acmeDeviceID, ""); res.body["group_id"] != nil {
		t.Fatalf("screen after its group went: %s", res.raw)
	}
}
