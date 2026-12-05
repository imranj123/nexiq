package api_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

// pendingDevice enrolls a screen the way the gateway does and issues it a
// pairing code; it returns the screen's id, its code as shown (XXXX-XXXX)
// and its claim-link token.
func pendingDevice(t *testing.T, s *store.Store) (id, code, link string) {
	t.Helper()
	ctx := context.Background()
	key, err := devicewire.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	spki, _ := devicewire.PublicDER(key)
	d, err := s.EnrollDevice(ctx, store.Enrollment{PublicKey: spki, Board: "rpi4_64"}, store.EnrollTOFU)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.IssuePairing(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	return d.ID, devicewire.FormatCode(p.Code), p.LinkToken
}

func TestDeviceListShowsOnlyOwnOrganization(t *testing.T) {
	f := newAPIFixture(t, nil)
	res := f.acme(t, http.MethodGet, "/v1/devices", "")
	items := res.items(t)
	if res.code != http.StatusOK || len(items) != 1 || items[0]["serial"] != "SN-ACME" {
		t.Fatalf("list: %d %s", res.code, res.raw)
	}
	// The contract promises these are present, null when unset.
	for _, k := range []string{"last_seen", "playlist_id", "layout_id", "workspace_id", "group_id"} {
		if _, ok := items[0][k]; !ok {
			t.Errorf("device lacks %s: %v", k, items[0])
		}
	}
	for _, k := range []string{"tags", "capabilities"} {
		if _, ok := items[0][k].([]any); !ok {
			t.Errorf("%s is not an array: %v", k, items[0][k])
		}
	}
}

func TestDeviceListFilters(t *testing.T) {
	f := newAPIFixture(t, nil)
	if res := f.acme(t, http.MethodGet, "/v1/devices?online=true", ""); len(res.items(t)) != 0 {
		t.Fatalf("online=true: %s", res.raw)
	}
	if res := f.acme(t, http.MethodGet, "/v1/devices?online=false", ""); len(res.items(t)) != 1 {
		t.Fatalf("online=false: %s", res.raw)
	}
	if res := f.acme(t, http.MethodGet, "/v1/devices?online=maybe", ""); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("online=maybe: %d %s", res.code, res.raw)
	}
}

func TestDeviceGetRefusesAnotherOrgsDevice(t *testing.T) {
	f := newAPIFixture(t, nil)
	res := f.acme(t, http.MethodGet, "/v1/devices/"+f.globexDeviceID, "")
	if res.code != http.StatusNotFound || res.problem(t) != "not_found" {
		t.Fatalf("acme fetching a globex device: %d %s", res.code, res.raw)
	}
}

func TestDevicePatch(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	link.online[f.acmeDeviceID] = true
	menu := f.made(t, "/v1/playlists", `{"name":"Menu"}`)
	path := "/v1/devices/" + f.acmeDeviceID

	res := f.acme(t, http.MethodPatch, path, `{"name":" Front ","playlist_id":"`+menu+`","tags":["lobby"]}`)
	if res.code != http.StatusOK || res.body["name"] != "Front" || res.body["playlist_id"] != menu {
		t.Fatalf("assign: %d %s", res.code, res.raw)
	}
	if len(link.messages(devicewire.TypeManifestAvailable)) != 1 {
		t.Fatalf("pushes: %+v", link.sent)
	}
	if m := f.manifest(t, f.acmeDeviceID); m.Device.Name != "Front" {
		t.Fatalf("manifest device: %+v", m.Device)
	}

	// null clears; absent fields stay.
	res = f.acme(t, http.MethodPatch, path, `{"playlist_id":null}`)
	if res.code != http.StatusOK || res.body["playlist_id"] != nil || res.body["name"] != "Front" {
		t.Fatalf("clear: %d %s", res.code, res.raw)
	}
	// The playlist was never published, so clearing it changes nothing the
	// screen plays: it is not told again.
	if n := len(link.messages(devicewire.TypeManifestAvailable)); n != 1 {
		t.Fatalf("clearing told the screen %d times in all, want 1", n)
	}
	if m := f.manifest(t, f.acmeDeviceID); m.Default.Kind != devicewire.TargetNone {
		t.Fatalf("after clearing: %+v", m.Default)
	}

	for _, body := range []string{`{"name":"   "}`, `{"tags":[""]}`, `{"name":123}`, `{"owner":"x"}`} {
		if res := f.acme(t, http.MethodPatch, path, body); res.code != http.StatusUnprocessableEntity || res.problem(t) != "validation_failed" {
			t.Errorf("%s: %d %s, want 422", body, res.code, res.raw)
		}
	}
}

func TestDeviceHomePreferences(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	link.online[f.acmeDeviceID] = true
	path := "/v1/devices/" + f.acmeDeviceID
	body := `{"home_preferences":{"show_home":true,"show_top_shelf":false,"tiles":["settings","output"]}}`
	saved := f.acme(t, http.MethodPatch, path, body)
	if saved.code != http.StatusOK {
		t.Fatalf("set Home: %d %s", saved.code, saved.raw)
	}
	version := int64(saved.body["home_preferences_version"].(float64))
	if m := f.manifest(t, f.acmeDeviceID); m.Config.Home == nil || m.Config.Home.Tiles[0] != "settings" {
		t.Fatalf("manifest Home: %+v", m.Config.Home)
	}
	if res := f.acme(t, http.MethodPatch, path, `{"home_preferences":{"show_home":true,"show_top_shelf":true,"tiles":["output"]}}`); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("missing Settings tile accepted: %d %s", res.code, res.raw)
	}
	if res := f.acmeIf(t, http.MethodPatch, path, strconv.FormatInt(version-1, 10), `{"home_preferences":null}`); res.code != http.StatusPreconditionFailed {
		t.Fatalf("stale Home edit accepted: %d %s", res.code, res.raw)
	}
	if res := f.acmeIf(t, http.MethodPatch, path, strconv.FormatInt(version, 10), `{"home_preferences":null}`); res.code != http.StatusOK {
		t.Fatalf("clear Home: %d %s", res.code, res.raw)
	}
	if m := f.manifest(t, f.acmeDeviceID); m.Config.Home != nil {
		t.Fatalf("Home not cleared: %+v", m.Config.Home)
	}
}

func TestDevicePatchRejectsAnotherOrgsPlaylist(t *testing.T) {
	f := newAPIFixture(t, nil)
	theirs := f.globexMade(t, "/v1/playlists", `{"name":"Theirs"}`)
	res := f.acme(t, http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, `{"playlist_id":"`+theirs+`"}`)
	if res.code != http.StatusBadRequest || res.problem(t) != "invalid_reference" {
		t.Fatalf("%d %s", res.code, res.raw)
	}
}

func TestIndependentHDMIAssignments(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	link.online[f.acmeDeviceID] = true
	path := "/v1/devices/" + f.acmeDeviceID
	const idle = `{"output_assignments":{"HDMI-A-2":{"kind":"none"}}}`
	if res := f.acme(t, http.MethodPatch, path, idle); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("legacy screen accepted assignments: %d %s", res.code, res.raw)
	}
	if _, err := f.platform.Exec(context.Background(),
		`UPDATE devices SET capabilities = ARRAY['outputs.independent'] WHERE id = $1`, f.acmeDeviceID); err != nil {
		t.Fatal(err)
	}
	publisher := f.member(t, "publisher@acme.test", store.RolePublisher)
	if res := do(t, f.h, http.MethodPatch, path, publisher, "acme", idle); res.code != http.StatusForbidden {
		t.Fatalf("publisher could manage outputs: %d %s", res.code, res.raw)
	}
	media := f.made(t, "/v1/media", `{"name":"Window","url":"https://cdn.test/window.png"}`)
	f.stored(t, media)
	pl := f.made(t, "/v1/playlists", `{"name":"Window","items":[{"asset_id":"`+media+`","duration_sec":10}]}`)
	assign := `{"output_assignments":{"HDMI-A-2":{"kind":"playlist","ref":"` + pl + `"}}}`
	if res := f.acme(t, http.MethodPatch, path, assign); res.code != http.StatusBadRequest {
		t.Fatalf("draft accepted: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPost, "/v1/playlists/"+pl+"/publish", ""); res.code != http.StatusOK {
		t.Fatalf("publish: %d %s", res.code, res.raw)
	}
	current := f.acme(t, http.MethodGet, path, "")
	version := int64(current.body["output_assignments_version"].(float64))
	saved := f.acmeIf(t, http.MethodPatch, path, strconv.FormatInt(version, 10), assign)
	if saved.code != http.StatusOK {
		t.Fatalf("assign: %d %s", saved.code, saved.raw)
	}
	m := f.manifest(t, f.acmeDeviceID)
	if m.Default.Kind != devicewire.TargetNone || m.Outputs["HDMI-A-2"].Ref != pl || len(m.Playlists[pl].Items) != 1 {
		t.Fatalf("assignment did not bring its program into the manifest: %+v", m)
	}
	if res := f.acmeIf(t, http.MethodPatch, path, strconv.FormatInt(version, 10), idle); res.code != http.StatusPreconditionFailed {
		t.Fatalf("stale HDMI edit accepted: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodDelete, "/v1/playlists/"+pl, ""); res.code != http.StatusConflict {
		t.Fatalf("deleted the assigned program: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPost, path+"/commands", `{"name":"key","args":{"key":"left","output":"HDMI-A-2"}}`); res.code != http.StatusAccepted ||
		!strings.Contains(res.raw, `"output":"HDMI-A-2"`) {
		t.Fatalf("key target dropped: %d %s", res.code, res.raw)
	}
	if res := f.acmeIf(t, http.MethodPatch, path, strconv.FormatInt(version+1, 10), `{"output_assignments":null}`); res.code != http.StatusOK {
		t.Fatalf("clear: %d %s", res.code, res.raw)
	}
	if m := f.manifest(t, f.acmeDeviceID); len(m.Outputs) != 0 {
		t.Fatalf("cleared output retained: %+v", m.Outputs)
	}
}

func TestClaimByCodeTellsTheScreen(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	id, code, _ := pendingDevice(t, f.store)
	link.online[id] = true

	// Typed the way people type it off a TV.
	typed := strings.ToLower(strings.ReplaceAll(code, "-", " "))
	res := f.acme(t, http.MethodPost, "/v1/devices/claim", `{"pairing_code":"`+typed+`","name":"Kitchen"}`)
	if res.code != http.StatusOK || res.body["id"] != id || res.body["name"] != "Kitchen" {
		t.Fatalf("claim: %d %s", res.code, res.raw)
	}
	msgs := link.messages(devicewire.TypeClaimed)
	if len(msgs) != 1 || msgs[0].device != id {
		t.Fatalf("claimed: %+v", msgs)
	}
	if res := f.acme(t, http.MethodPost, "/v1/devices/claim", `{"pairing_code":"`+code+`"}`); res.code != http.StatusNotFound {
		t.Fatalf("second claim: %d %s", res.code, res.raw)
	}
}

// A screen that is not connected can still be claimed: it learns it when it
// connects.
func TestClaimByLinkWhileTheScreenIsOffline(t *testing.T) {
	f := newAPIFixture(t, newFakeLink())
	id, _, token := pendingDevice(t, f.store)
	res := f.acme(t, http.MethodPost, "/v1/devices/claim", `{"claim_token":"`+token+`"}`)
	if res.code != http.StatusOK || res.body["id"] != id {
		t.Fatalf("claim: %d %s", res.code, res.raw)
	}
}

func TestClaimWithAnUnknownCode(t *testing.T) {
	f := newAPIFixture(t, newFakeLink())
	res := f.acme(t, http.MethodPost, "/v1/devices/claim", `{"pairing_code":"7KQ4-M2XP"}`)
	if res.code != http.StatusNotFound || res.problem(t) != "pairing_code_invalid" {
		t.Fatalf("%d %s", res.code, res.raw)
	}
	for _, body := range []string{`{"pairing_code":"7KQ4/M2XP"}`, `{"claim_token":"a b"}`} {
		if res := f.acme(t, http.MethodPost, "/v1/devices/claim", body); res.code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d, want 422", body, res.code)
		}
	}
	for _, body := range []string{`{}`, `{"pairing_code":"7KQ4-M2XP","claim_token":"abc"}`} {
		if res := f.acme(t, http.MethodPost, "/v1/devices/claim", body); res.code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", body, res.code)
		}
	}
}

func TestClaimAttemptsAreRateLimited(t *testing.T) {
	f := newAPIFixture(t, newFakeLink())
	var res response
	for range 15 {
		res = f.acme(t, http.MethodPost, "/v1/devices/claim", `{"pairing_code":"00000000"}`)
	}
	if res.code != http.StatusTooManyRequests || res.problem(t) != "rate_limited" || res.header.Get("Retry-After") == "" {
		t.Fatalf("15th guess: %d %v %s", res.code, res.header, res.raw)
	}
}

func TestIdentifyTargetsOnlySupportedHDMIOutputs(t *testing.T) {
	f := newAPIFixture(t, newFakeLink())
	path := "/v1/devices/" + f.acmeDeviceID + "/commands"
	const targeted = `{"name":"identify","args":{"output":"HDMI-A-2"}}`
	if res := f.acme(t, http.MethodPost, path, targeted); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("legacy device accepted an output target: %d %s", res.code, res.raw)
	}
	if _, err := f.platform.Exec(context.Background(),
		`UPDATE devices SET capabilities = ARRAY['identify.output'] WHERE id = $1`, f.acmeDeviceID); err != nil {
		t.Fatal(err)
	}
	if res := f.acme(t, http.MethodPost, path, targeted); res.code != http.StatusAccepted ||
		!strings.Contains(res.raw, `"output":"HDMI-A-2"`) {
		t.Fatalf("output target was dropped: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPost, path, `{"name":"reboot","args":{"output":"HDMI-A-2"}}`); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("non-Identify action accepted an output target: %d %s", res.code, res.raw)
	}
}

func TestCommandsQueueForTheScreen(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	path := "/v1/devices/" + f.acmeDeviceID + "/commands"

	// Only the commands operators may send; never arbitrary messages.
	for _, body := range []string{`{"name":"claimed"}`, `{"name":"factory_reset"}`, `{"name":"set_playlist"}`, `{"name":"display_power"}`} {
		if res := f.acme(t, http.MethodPost, path, body); res.code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: %d, want 422 %s", body, res.code, res.raw)
		}
	}
	// An offline screen gets it when it connects: it is queued, not refused.
	res := f.acme(t, http.MethodPost, path, `{"name":"display_power","args":{"on":false},"ttl_s":600}`)
	if res.code != http.StatusAccepted || res.body["status"] != "queued" || res.body["name"] != "display_power" {
		t.Fatalf("display_power: %d %s", res.code, res.raw)
	}
	if args, _ := res.body["args"].(map[string]any); args["on"] != false {
		t.Fatalf("args: %v", res.body["args"])
	}
	// The screen's replica is nudged to hand queued commands over.
	link.online[f.acmeDeviceID] = true
	if res := f.acme(t, http.MethodPost, "/v1/devices/"+f.acmeDeviceID+"/reboot", ""); res.code != http.StatusAccepted || res.body["name"] != "reboot" {
		t.Fatalf("reboot shortcut: %d %s", res.code, res.raw)
	}
	if len(link.messages("_commands")) != 1 {
		t.Fatalf("nudges: %+v", link.sent)
	}
	list := f.acme(t, http.MethodGet, path, "")
	if items := list.items(t); list.code != http.StatusOK || len(items) != 2 || items[0]["name"] != "reboot" {
		t.Fatalf("history: %d %s", list.code, list.raw)
	}
	if res := f.acme(t, http.MethodPost, "/v1/devices/"+f.globexDeviceID+"/commands", `{"name":"reboot"}`); res.code != http.StatusNotFound {
		t.Fatalf("another org's screen: %d", res.code)
	}
	if res := f.acme(t, http.MethodPost, path, `{"name":"key"}`); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("key without a button: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPost, path, `{"name":"key","args":{"key":"up"}}`); res.code != http.StatusAccepted || res.body["name"] != "key" {
		t.Fatalf("key: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodGet, "/v1/devices/"+f.globexDeviceID+"/commands", ""); res.code != http.StatusNotFound {
		t.Fatalf("another org's history: %d", res.code)
	}
}

func TestClaimIntents(t *testing.T) {
	f := newAPIFixture(t, newFakeLink())
	ctx := context.Background()
	ws, err := f.store.CreateWorkspace(ctx, f.acmeID, "Front")
	if err != nil {
		t.Fatal(err)
	}
	res := f.acme(t, http.MethodPost, "/v1/claim-intents", `{"workspace_id":"`+ws.ID+`","name":"Counter"}`)
	intent, _ := res.body["intent"].(string)
	id, _ := res.body["id"].(string)
	if res.code != http.StatusCreated || intent == "" || id == "" {
		t.Fatalf("create: %d %s", res.code, res.raw)
	}
	if got := f.acme(t, http.MethodGet, "/v1/claim-intents/"+id, ""); got.body["status"] != "pending" || strings.Contains(got.raw, intent) {
		t.Fatalf("pending: %s", got.raw)
	}
	// The screen presents it in its hello (the gateway redeems it).
	devID, _, _ := pendingDevice(t, f.store)
	if _, reason, err := f.store.RedeemClaimIntent(ctx, devID, intent); err != nil || reason != "" {
		t.Fatalf("redeem: %q %v", reason, err)
	}
	got := f.acme(t, http.MethodGet, "/v1/claim-intents/"+id, "")
	dev, _ := got.body["device"].(map[string]any)
	if got.body["status"] != "claimed" || dev["id"] != devID || dev["name"] != "Counter" || dev["workspace_id"] != ws.ID {
		t.Fatalf("claimed: %s", got.raw)
	}
	// Another organization can't see it; an unknown workspace is refused.
	globex := mobileSession(t, f.store, "owner@globex.test", "globex")
	if res := do(t, f.h, http.MethodGet, "/v1/claim-intents/"+id, globex, "globex", ""); res.code != http.StatusNotFound {
		t.Fatalf("another org: %d", res.code)
	}
	if res := f.acme(t, http.MethodPost, "/v1/claim-intents", `{"workspace_id":"ws_nope"}`); res.code != http.StatusBadRequest {
		t.Fatalf("unknown workspace: %d %s", res.code, res.raw)
	}
	editor := editorToken(t, f)
	if res := do(t, f.h, http.MethodPost, "/v1/claim-intents", editor, "acme", `{}`); res.code != http.StatusForbidden {
		t.Fatalf("editor: %d", res.code)
	}
}

func TestInventoryRegistersAUnitByItsKey(t *testing.T) {
	f := newAPIFixture(t, nil)
	key, _ := devicewire.NewKey()
	spki, _ := devicewire.PublicDER(key)
	b64 := base64.StdEncoding.EncodeToString(spki)
	res := do(t, f.h, http.MethodPost, "/v1/inventory/devices", f.masterToken, "", `{"serial":"NQ-77","model":"rpi5","public_key":"`+b64+`"}`)
	if res.code != http.StatusOK && res.code != http.StatusCreated {
		t.Fatalf("register: %d %s", res.code, res.raw)
	}
	if res.body["id"] != devicewire.DeviceID(spki) {
		t.Fatalf("id %v, want the key's", res.body["id"])
	}
	again := do(t, f.h, http.MethodPost, "/v1/inventory/devices", f.masterToken, "", `{"serial":"NQ-78","public_key":"`+b64+`"}`)
	if again.code != http.StatusConflict {
		t.Fatalf("same key twice: %d", again.code)
	}
	bad := do(t, f.h, http.MethodPost, "/v1/inventory/devices", f.masterToken, "", `{"serial":"NQ-79","public_key":"AAAA"}`)
	if bad.code != http.StatusBadRequest {
		t.Fatalf("not a key: %d %s", bad.code, bad.raw)
	}
}

func TestOnlyOwnersReturnDevicesToInventory(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	editor := editorToken(t, f)
	path := "/v1/devices/" + f.acmeDeviceID

	if res := do(t, f.h, http.MethodDelete, path, editor, "acme", ""); res.code != http.StatusForbidden || res.problem(t) != "insufficient_role" {
		t.Fatalf("editor delete: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodDelete, path, ""); res.code != http.StatusNoContent {
		t.Fatalf("owner delete: %d %s", res.code, res.raw)
	}
	if len(link.released) != 1 {
		t.Fatalf("released = %v, want the socket closed", link.released)
	}
	got, err := f.store.DeviceByID(context.Background(), "", f.acmeDeviceID)
	if err != nil || got.OrgID != "" || got.Status != store.DeviceUnassigned {
		t.Fatalf("after delete: %+v %v", got, err)
	}
}

func TestInventoryIsForMasterAdmins(t *testing.T) {
	f := newAPIFixture(t, nil)
	if res := f.acme(t, http.MethodGet, "/v1/inventory/devices", ""); res.code != http.StatusForbidden {
		t.Fatalf("org owner listing inventory: %d", res.code)
	}

	res := do(t, f.h, http.MethodPost, "/v1/inventory/devices", f.masterToken, "", `{"serial":"SN-NEW","model":"raspberry-pi-5"}`)
	if res.code != http.StatusCreated || res.body["status"] != store.DeviceUnassigned || res.body["org_id"] != nil {
		t.Fatalf("register: %d %s", res.code, res.raw)
	}
	id, _ := res.body["id"].(string)
	res = do(t, f.h, http.MethodPost, "/v1/inventory/devices/"+id+"/assign", f.masterToken, "", `{"org_id":"`+f.acmeID+`","ship":true}`)
	if res.code != http.StatusOK || res.body["org_id"] != f.acmeID || res.body["status"] != store.DeviceShipped {
		t.Fatalf("assign: %d %s", res.code, res.raw)
	}
	res = do(t, f.h, http.MethodGet, "/v1/inventory/devices?status=shipped", f.masterToken, "", "")
	if items := res.items(t); len(items) != 1 || items[0]["id"] != id {
		t.Fatalf("list shipped: %s", res.raw)
	}
}

func TestCloneSuspicionIsShownAndCleared(t *testing.T) {
	f := newAPIFixture(t, newFakeLink())
	ctx := context.Background()
	path := "/v1/devices/" + f.acmeDeviceID
	if got := f.acme(t, http.MethodGet, path, ""); got.body["clone_suspected_at"] != nil || got.body["manifest_version"] != float64(0) {
		t.Fatalf("a fresh screen: %s", got.raw)
	}
	// The screen is connected, and two units take turns with its key:
	// strikes, then suspicion.
	for _, q := range []string{
		`INSERT INTO gateway_instances (instance_id) VALUES ('gw') ON CONFLICT DO NOTHING`,
		`INSERT INTO device_sessions (device_id, session_id, instance_id) VALUES ('` + f.acmeDeviceID + `', 's', 'gw')`,
	} {
		if _, err := f.platform.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	suspected := false
	for i := 0; i < 8 && !suspected; i++ {
		start, err := f.store.BeginSession(ctx, f.acmeDeviceID, []string{"boot-a", "boot-b"}[i%2])
		if err != nil {
			t.Fatal(err)
		}
		suspected = start.Suspected
	}
	if !suspected {
		t.Fatal("alternating boots never raised a suspicion")
	}
	if got := f.acme(t, http.MethodGet, path, ""); got.body["clone_suspected_at"] == nil {
		t.Fatalf("suspicion not shown: %s", got.raw)
	}
	if res := f.acme(t, http.MethodDelete, "/v1/devices/"+f.globexDeviceID+"/clone-suspicion", ""); res.code != http.StatusNotFound {
		t.Fatalf("another org's screen: %d", res.code)
	}
	res := f.acme(t, http.MethodDelete, path+"/clone-suspicion", "")
	if res.code != http.StatusOK || res.body["clone_suspected_at"] != nil {
		t.Fatalf("clear: %d %s", res.code, res.raw)
	}
}

func TestRecoveryCommandRequiresAdmin(t *testing.T) {
	f := newAPIFixture(t, newFakeLink())
	path := "/v1/devices/" + f.acmeDeviceID + "/commands"
	publisher := f.member(t, "publisher@acme.test", store.RolePublisher)
	if res := do(t, f.h, http.MethodPost, path, publisher, "acme", `{"name":"boot_recovery"}`); res.code != http.StatusForbidden {
		t.Fatalf("publisher recovery %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPost, path, `{"name":"boot_recovery"}`); res.code != http.StatusAccepted {
		t.Fatalf("owner recovery %d %s", res.code, res.raw)
	}
}

func TestDisplayAndFactoryResetAreProtectedAndValidateIntent(t *testing.T) {
	f := newAPIFixture(t, newFakeLink())
	path := "/v1/devices/" + f.acmeDeviceID + "/commands"
	publisher := f.member(t, "mode-publisher@acme.test", store.RolePublisher)
	for _, body := range []string{`{"name":"display_mode","args":{"action":"test","output":"HDMI-A-1","mode":"720p"}}`, `{"name":"factory_reset","args":{"confirm":"erase-display"}}`} {
		if res := do(t, f.h, http.MethodPost, path, publisher, "acme", body); res.code != http.StatusForbidden {
			t.Fatalf("publisher protected control: %d %s", res.code, res.raw)
		}
	}
	for _, body := range []string{`{"name":"factory_reset"}`, `{"name":"display_mode","args":{"action":"test"}}`, `{"name":"display_mode","args":{"action":"keep"}}`} {
		if res := f.acme(t, http.MethodPost, path, body); res.code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid control: %d %s", res.code, res.raw)
		}
	}
	if res := f.acme(t, http.MethodPost, path, `{"name":"display_mode","args":{"action":"test","output":"HDMI-A-1","mode":"720p"}}`); res.code != http.StatusConflict {
		t.Fatalf("offline mode queued: %d %s", res.code, res.raw)
	}
}
