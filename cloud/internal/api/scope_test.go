package api_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/nexiq/signage/cloud/internal/store"
)

// scoped gives acme two workspaces, the fixture's screen in the first and a
// second screen in the other, and an admin limited to the first. It returns
// the admin's session, the out-of-scope screen and the two workspaces.
func scoped(t *testing.T, f *apiFixture) (token, hidden, wsIn, wsOut string) {
	t.Helper()
	ctx := context.Background()
	in, err := f.store.CreateWorkspace(ctx, f.acmeID, "Front")
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.store.CreateWorkspace(ctx, f.acmeID, "Back")
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.store.RegisterDevice(ctx, "SN-ACME-2", "raspberry-pi-4", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.AssignDevice(ctx, d.ID, f.acmeID, "", false); err != nil {
		t.Fatal(err)
	}
	for dev, ws := range map[string]string{f.acmeDeviceID: in.ID, d.ID: out.ID} {
		if _, err := f.store.UpdateDevice(ctx, f.acmeID, dev, store.DevicePatch{WorkspaceID: store.OptionalID{Set: true, Value: ws}}); err != nil {
			t.Fatal(err)
		}
	}
	u := addAccount(t, f.store, "front@acme.test", "")
	if _, err := f.store.AddMembership(ctx, f.acmeID, u.ID, store.RoleAdmin, []string{in.ID}); err != nil {
		t.Fatal(err)
	}
	return mobileSession(t, f.store, "front@acme.test", "acme"), d.ID, in.ID, out.ID
}

func TestWorkspaceScopeLimitsScreens(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	tok, hidden, wsIn, wsOut := scoped(t, f)
	link.online[hidden] = true
	as := func(method, path, body string) response {
		return do(t, f.h, method, path, tok, "acme", body)
	}

	if items := as(http.MethodGet, "/v1/devices", "").items(t); len(items) != 1 || items[0]["id"] != f.acmeDeviceID {
		t.Fatalf("scoped list: %v", items)
	}
	if items := as(http.MethodGet, "/v1/devices?workspace_id="+wsOut, "").items(t); len(items) != 0 {
		t.Fatalf("scoped list of the other workspace: %v", items)
	}
	if items := f.acme(t, http.MethodGet, "/v1/devices", "").items(t); len(items) != 2 {
		t.Fatalf("the owner sees every screen: %v", items)
	}

	for _, c := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/devices/" + hidden, ""},
		{http.MethodPatch, "/v1/devices/" + hidden, `{"name":"Mine now"}`},
		{http.MethodPost, "/v1/devices/" + hidden + "/commands", `{"name":"refresh"}`},
		{http.MethodGet, "/v1/devices/" + hidden + "/commands", ""},
		{http.MethodPost, "/v1/devices/" + hidden + "/reboot", ""},
	} {
		if res := as(c.method, c.path, c.body); res.code != http.StatusNotFound {
			t.Errorf("%s %s outside the scope: %d %s", c.method, c.path, res.code, res.raw)
		}
	}
	if res := as(http.MethodGet, "/v1/devices/"+f.acmeDeviceID, ""); res.code != http.StatusOK {
		t.Fatalf("get in scope: %d %s", res.code, res.raw)
	}
	if res := as(http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, `{"name":"Lobby"}`); res.code != http.StatusOK {
		t.Fatalf("patch in scope: %d %s", res.code, res.raw)
	}
	for _, body := range []string{`{"workspace_id":"` + wsOut + `"}`, `{"workspace_id":null}`} {
		if res := as(http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, body); res.code != http.StatusBadRequest || res.problem(t) != "invalid_reference" {
			t.Errorf("moving a screen out of the scope with %s: %d %s", body, res.code, res.raw)
		}
	}
	if res := as(http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, `{"workspace_id":"`+wsIn+`"}`); res.code != http.StatusOK {
		t.Fatalf("keeping the workspace: %d %s", res.code, res.raw)
	}
}

func TestWorkspaceScopedClaimNeedsAWorkspaceInScope(t *testing.T) {
	f := newAPIFixture(t, newFakeLink())
	tok, _, wsIn, wsOut := scoped(t, f)
	_, code, _ := pendingDevice(t, f.store)

	for _, body := range []string{`{"pairing_code":"` + code + `"}`, `{"pairing_code":"` + code + `","workspace_id":"` + wsOut + `"}`} {
		if res := do(t, f.h, http.MethodPost, "/v1/devices/claim", tok, "acme", body); res.code != http.StatusBadRequest {
			t.Errorf("claim with %s: %d %s", body, res.code, res.raw)
		}
	}
	res := do(t, f.h, http.MethodPost, "/v1/devices/claim", tok, "acme", `{"pairing_code":"`+code+`","workspace_id":"`+wsIn+`"}`)
	if res.code != http.StatusOK || res.body["workspace_id"] != wsIn {
		t.Fatalf("claim into the scope: %d %s", res.code, res.raw)
	}
}

func TestWorkspaceScopedTargetsKeepHiddenScreens(t *testing.T) {
	f := newAPIFixture(t, nil)
	tok, hidden, _, _ := scoped(t, f)
	as := func(method, path, body string, headers map[string]string) response {
		return doWith(t, f.h, method, path, tok, "acme", body, headers)
	}

	if res := as(http.MethodPost, "/v1/groups", `{"name":"x","device_ids":["`+hidden+`"]}`, nil); res.code != http.StatusBadRequest || res.problem(t) != "invalid_reference" {
		t.Fatalf("group of a hidden screen: %d %s", res.code, res.raw)
	}
	// The owner groups both screens; the scoped admin's edit, listing only
	// the screen they see, leaves the other in.
	g := f.made(t, "/v1/groups", `{"name":"Both","device_ids":["`+f.acmeDeviceID+`","`+hidden+`"]}`)
	res := as(http.MethodPatch, "/v1/groups/"+g, `{"device_ids":[]}`, nil)
	if res.code != http.StatusOK {
		t.Fatalf("scoped group edit: %d %s", res.code, res.raw)
	}
	if got := strs(res.body["device_ids"]); !slices.Equal(got, []string{hidden}) {
		t.Fatalf("group screens after the scoped edit: %v", got)
	}
	// Listing it back, as a client that shows every id would, is fine.
	res = as(http.MethodPatch, "/v1/groups/"+g, `{"device_ids":["`+hidden+`","`+f.acmeDeviceID+`"]}`, nil)
	if res.code != http.StatusOK || len(strs(res.body["device_ids"])) != 2 {
		t.Fatalf("resending the hidden screen: %d %s", res.code, res.raw)
	}

	pl := f.made(t, "/v1/playlists", `{"name":"P"}`)
	sc := f.made(t, "/v1/schedules", `{"name":"S","playlist_id":"`+pl+`","days":[1],"start":"09:00","end":"17:00","device_ids":["`+hidden+`"]}`)
	res = as(http.MethodPatch, "/v1/schedules/"+sc, `{"device_ids":["`+f.acmeDeviceID+`"]}`, nil)
	got := strs(res.body["device_ids"])
	slices.Sort(got)
	want := []string{f.acmeDeviceID, hidden}
	slices.Sort(want)
	if res.code != http.StatusOK || !slices.Equal(got, want) {
		t.Fatalf("scoped schedule edit: %d %s", res.code, res.raw)
	}
}

func TestWorkspaceScopedReports(t *testing.T) {
	f := newAPIFixture(t, nil)
	tok, _, _, _ := scoped(t, f)
	res := do(t, f.h, http.MethodGet, "/v1/reports/uptime", tok, "acme", "")
	devices, _ := res.body["devices"].([]any)
	if res.code != http.StatusOK || len(devices) != 1 {
		t.Fatalf("scoped uptime: %d %s", res.code, res.raw)
	}
	res = do(t, f.h, http.MethodGet, "/v1/reports/fleet", tok, "acme", "")
	if res.code != http.StatusOK || res.body["claimed"] != float64(1) {
		t.Fatalf("scoped fleet: %d %s", res.code, res.raw)
	}
	if h, _ := res.body["history"].([]any); h == nil || len(h) != 0 {
		t.Fatalf("scoped fleet history: %s", res.raw)
	}
	if res := f.acme(t, http.MethodGet, "/v1/reports/fleet", ""); res.body["claimed"] != float64(2) {
		t.Fatalf("owner fleet: %s", res.raw)
	}
}

func strs(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, x := range list {
		s, _ := x.(string)
		out = append(out, s)
	}
	return out
}
