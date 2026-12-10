package api_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/jobs"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/storage/storagetest"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

type recOTA struct {
	mu       sync.Mutex
	verified []string
}

func (r *recOTA) VerifyRelease(_ context.Context, _ *store.Store, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.verified = append(r.verified, id)
	return nil
}

type otaFixture struct {
	*apiFixture
	objects *storage.Store
	jobs    *recOTA
	link    *fakeLink
	engine  *jobs.OTA
}

const rpi4 = "nexiq-signage-rpi4_64"

func newOTAFixture(t *testing.T) *otaFixture {
	t.Helper()
	link := newFakeLink()
	f := &otaFixture{apiFixture: newAPIFixture(t, link), objects: storagetest.New(t), jobs: &recOTA{}, link: link}
	f.h = httpx.Chain(api.New(api.Deps{
		Store: f.store, Link: link, Box: testBox(), Mail: &recMail{}, Objects: f.objects, OTA: f.jobs,
	}), httpx.RequestIDs())
	f.engine = &jobs.OTA{Store: f.store, Devices: link, Objects: f.objects, Log: slog.New(slog.DiscardHandler)}
	// acme's screen can update, and runs an older release.
	if _, err := f.platform.Exec(context.Background(),
		`UPDATE devices SET compatible = $2, capabilities = '{ota}', versions = '{"os":"2026.9.0"}', slot = 'A'
		 WHERE id = $1`, f.acmeDeviceID, rpi4); err != nil {
		t.Fatal(err)
	}
	return f
}

// upload publishes a release through the API, as the platform console does,
// and lets the worker read it back.
func (f *otaFixture) upload(t *testing.T, version, channel string, body []byte) map[string]any {
	t.Helper()
	res := do(t, f.h, http.MethodPost, "/v1/platform/os-releases", f.masterToken, "",
		fmt.Sprintf(`{"version":%q,"compatible":%q,"channel":%q,"size":%d,"notes":"fixes"}`, version, rpi4, channel, len(body)))
	if res.code != http.StatusCreated {
		t.Fatalf("create release: %d %s", res.code, res.raw)
	}
	rel := res.body["release"].(map[string]any)
	id := rel["id"].(string)
	part := res.body["parts"].([]any)[0].(map[string]any)
	etag := putPart(t, part["url"].(string), body)
	done := do(t, f.h, http.MethodPost, "/v1/platform/os-releases/"+id+"/complete", f.masterToken, "",
		fmt.Sprintf(`{"parts":[{"number":1,"etag":%q}]}`, etag))
	if done.code != http.StatusOK || done.body["status"] != "verifying" {
		t.Fatalf("complete: %d %s", done.code, done.raw)
	}
	if err := f.engine.VerifyReleaseBundle(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	list := do(t, f.h, http.MethodGet, "/v1/platform/os-releases?compatible="+rpi4, f.masterToken, "", "")
	for _, r := range decodeArray(t, list.raw) {
		if r.(map[string]any)["id"] == id {
			return r.(map[string]any)
		}
	}
	t.Fatalf("release %s not listed: %s", id, list.raw)
	return nil
}

func TestReleasesAreUploadedVerifiedAndRolledOut(t *testing.T) {
	f := newOTAFixture(t)
	body := bytes.Repeat([]byte("bundle"), 1000)
	rel := f.upload(t, "2026.10.0", "stable", body)
	sum := sha256.Sum256(body)
	if rel["status"] != "ready" || rel["sha256"] != hex.EncodeToString(sum[:]) || rel["size"] != float64(len(body)) {
		t.Fatalf("release: %v", rel)
	}
	if len(f.jobs.verified) != 1 {
		t.Fatalf("verify jobs: %v", f.jobs.verified)
	}
	dup := do(t, f.h, http.MethodPost, "/v1/platform/os-releases", f.masterToken, "",
		fmt.Sprintf(`{"version":"2026.10.0","compatible":%q,"channel":"stable","size":10}`, rpi4))
	if dup.code != http.StatusConflict {
		t.Fatalf("same version again: %d %s", dup.code, dup.raw)
	}
	support := addAccount(t, f.store, "help@nexiq.app", store.PlatformSupport)
	helper := mobileSession(t, f.store, support.Email, "")
	if r := do(t, f.h, http.MethodPost, "/v1/platform/rollouts", helper, "", `{"release_id":"x"}`); r.code != http.StatusForbidden {
		t.Fatalf("support starting a rollout: %d", r.code)
	}
	bad := do(t, f.h, http.MethodPost, "/v1/platform/rollouts", f.masterToken, "",
		`{"release_id":"`+rel["id"].(string)+`","stages":[10,5]}`)
	if bad.code != http.StatusUnprocessableEntity {
		t.Fatalf("falling stages: %d %s", bad.code, bad.raw)
	}
	res := do(t, f.h, http.MethodPost, "/v1/platform/rollouts", f.masterToken, "",
		`{"release_id":"`+rel["id"].(string)+`","stages":[100],"min_sample":1}`)
	if res.code != http.StatusCreated || res.body["status"] != "running" || res.body["percent"] != 100.0 {
		t.Fatalf("rollout: %d %s", res.code, res.raw)
	}
	rolloutID := res.body["id"].(string)
	if again := do(t, f.h, http.MethodPost, "/v1/platform/rollouts", f.masterToken, "",
		`{"release_id":"`+rel["id"].(string)+`"}`); again.code != http.StatusConflict {
		t.Fatalf("second active rollout: %d", again.code)
	}

	// The engine offers it to acme's connected screen.
	f.connect(t, f.acmeDeviceID)
	if err := f.engine.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	offers := f.link.messages(devicewire.TypeOtaOffer)
	if len(offers) != 1 || offers[0].device != f.acmeDeviceID {
		t.Fatalf("offers: %+v", offers)
	}
	for _, verb := range []string{"pause", "resume"} {
		if r := do(t, f.h, http.MethodPost, "/v1/platform/rollouts/"+rolloutID+"/"+verb, f.masterToken, "", ""); r.code != http.StatusOK {
			t.Fatalf("%s: %d %s", verb, r.code, r.raw)
		}
	}
	// Withdrawing the release stops the rollout and the open offer.
	if r := do(t, f.h, http.MethodPost, "/v1/platform/os-releases/"+rel["id"].(string)+"/yank", f.masterToken, "", ""); r.code != http.StatusOK || r.body["status"] != "yanked" {
		t.Fatalf("yank: %d %s", r.code, r.raw)
	}
	got := do(t, f.h, http.MethodGet, "/v1/platform/rollouts/"+rolloutID, helper, "", "")
	counts, _ := got.body["counts"].(map[string]any)
	if got.body["status"] != "cancelled" || counts["cancelled"] != 1.0 || len(f.link.messages(devicewire.TypeOtaCancel)) != 1 {
		t.Fatalf("after yank: %s", got.raw)
	}
	hist := do(t, f.h, http.MethodGet, "/v1/platform/devices/"+f.acmeDeviceID+"/updates", helper, "", "")
	if list := decodeArray(t, hist.raw); len(list) != 1 || list[0].(map[string]any)["phase"] != "cancelled" {
		t.Fatalf("history: %s", hist.raw)
	}
}

func TestAnOrganizationSetsItsPolicyAndUpdatesAScreen(t *testing.T) {
	f := newOTAFixture(t)
	res := f.acme(t, http.MethodGet, "/v1/org/updates", "")
	if res.code != http.StatusOK || res.body["channel"] != "stable" || res.body["auto_update"] != true {
		t.Fatalf("policy: %d %s", res.code, res.raw)
	}
	if r := f.acme(t, http.MethodPatch, "/v1/org/updates", `{"window_start":"02:00"}`); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("half a window: %d %s", r.code, r.raw)
	}
	if r := f.acme(t, http.MethodPatch, "/v1/org/updates", `{"channel":"dev"}`); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("a customer choosing dev: %d", r.code)
	}
	res = f.acme(t, http.MethodPatch, "/v1/org/updates", `{"window_start":"02:00","window_end":"05:00","auto_update":false}`)
	if res.code != http.StatusOK || res.body["window_end"] != "05:00" || res.body["auto_update"] != false {
		t.Fatalf("set policy: %d %s", res.code, res.raw)
	}

	path := "/v1/devices/" + f.acmeDeviceID + "/update"
	if r := f.acme(t, http.MethodGet, path, ""); r.code != http.StatusOK || r.body["available"] != nil || r.body["can_update"] != true {
		t.Fatalf("nothing released yet: %d %s", r.code, r.raw)
	}
	f.upload(t, "2026.10.0", "stable", []byte("a stable bundle"))
	f.upload(t, "2026.11.0", "beta", []byte("a beta bundle"))
	res = f.acme(t, http.MethodGet, path, "")
	avail, _ := res.body["available"].(map[string]any)
	if res.code != http.StatusOK || avail["version"] != "2026.10.0" || !strings.HasPrefix(res.body["download_url"].(string), "http") {
		t.Fatalf("stable screen: %d %s", res.code, res.raw)
	}
	viewer := f.member(t, "viewer@acme.test", store.RoleViewer)
	if r := do(t, f.h, http.MethodGet, path, viewer, "acme", ""); r.body["download_url"] != nil {
		t.Fatalf("a viewer got the download link: %s", r.raw)
	}
	if r := do(t, f.h, http.MethodPost, path, viewer, "acme", ""); r.code != http.StatusForbidden {
		t.Fatalf("a viewer updating: %d", r.code)
	}

	// Offline: update from the phone instead.
	if r := f.acme(t, http.MethodPost, path, ""); r.code != http.StatusConflict || r.problem(t) != "device_offline" {
		t.Fatalf("offline: %d %s", r.code, r.raw)
	}
	f.link.online[f.acmeDeviceID] = true
	res = f.acme(t, http.MethodPost, path, "")
	if res.code != http.StatusAccepted || res.body["version"] != "2026.10.0" || res.body["phase"] != "offered" {
		t.Fatalf("update now: %d %s", res.code, res.raw)
	}
	var offer devicewire.OtaOffer
	msgs := f.link.messages(devicewire.TypeOtaOffer)
	if len(msgs) != 1 {
		t.Fatalf("offers %+v", msgs)
	}
	payloadInto(t, msgs[0].payload, &offer)
	if !offer.Mandatory || offer.Window == nil || offer.Window.Start != "02:00" {
		t.Fatalf("offer %+v", offer)
	}
	if r := f.acme(t, http.MethodPost, path, ""); r.code != http.StatusConflict {
		t.Fatalf("a second update: %d", r.code)
	}
	if r := f.acme(t, http.MethodGet, path, ""); r.body["in_progress"] == nil {
		t.Fatalf("in progress: %s", r.raw)
	}
	// Beta organizations see the beta release.
	if r := f.acme(t, http.MethodPatch, "/v1/org/updates", `{"channel":"beta"}`); r.code != http.StatusOK {
		t.Fatal(r.raw)
	}
	res = f.acme(t, http.MethodGet, path, "")
	if avail, _ := res.body["available"].(map[string]any); avail["version"] != "2026.11.0" {
		t.Fatalf("beta screen: %s", res.raw)
	}
	hist := f.acme(t, http.MethodGet, "/v1/devices/"+f.acmeDeviceID+"/updates", "")
	if list := decodeArray(t, hist.raw); len(list) != 1 {
		t.Fatalf("history: %s", hist.raw)
	}
	// Another organization's screen is not found.
	if r := f.acme(t, http.MethodGet, "/v1/devices/"+f.globexDeviceID+"/update", ""); r.code != http.StatusNotFound {
		t.Fatalf("another org's screen: %d", r.code)
	}
}

// connect makes a screen connected, as its gateway records it.
func (f *otaFixture) connect(t *testing.T, deviceID string) {
	t.Helper()
	f.link.online[deviceID] = true
	for _, q := range []string{
		`INSERT INTO gateway_instances (instance_id) VALUES ('gw') ON CONFLICT DO NOTHING`,
		`INSERT INTO device_sessions (device_id, session_id, instance_id) VALUES ($1, 'ses_' || $1, 'gw')
		 ON CONFLICT (device_id) DO NOTHING`,
	} {
		var err error
		if strings.Contains(q, "$1") {
			_, err = f.platform.Exec(context.Background(), q, deviceID)
		} else {
			_, err = f.platform.Exec(context.Background(), q)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// payloadInto reads a message the fake link recorded.
func payloadInto(t *testing.T, payload, dst any) {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, dst); err != nil {
		t.Fatal(err)
	}
}

// Fleet says how many screens can update, from the list it already loads.
func TestTheDeviceListSaysWhichScreensCanUpdate(t *testing.T) {
	f := newOTAFixture(t)
	available := func() any {
		t.Helper()
		res := f.acme(t, http.MethodGet, "/v1/devices", "")
		items, _ := res.body["items"].([]any)
		for _, it := range items {
			if d := it.(map[string]any); d["id"] == f.acmeDeviceID {
				return d["update_available"]
			}
		}
		t.Fatalf("the screen isn't listed: %s", res.raw)
		return nil
	}
	if v := available(); v != nil {
		t.Fatalf("nothing released, yet %v", v)
	}
	f.upload(t, "2026.10.0", "stable", []byte("a stable bundle"))
	f.upload(t, "2026.11.0", "beta", []byte("a beta bundle")) // not on its channel
	if v := available(); v != "2026.10.0" {
		t.Fatalf("update_available %v, want 2026.10.0", v)
	}
}

func TestRescueApprovalIsIndependentAndRestrictedToReleaseStaff(t *testing.T) {
	f := newOTAFixture(t)
	rel := f.upload(t, "2026.10.0", "stable", []byte("signed bundle"))
	path := "/v1/platform/os-releases/" + rel["id"].(string) + "/rescue-approval"
	if res := f.acme(t, http.MethodPost, path, `{"approved":true}`); res.code != http.StatusForbidden {
		t.Fatalf("org approval: %d", res.code)
	}
	res := do(t, f.h, http.MethodPost, path, f.masterToken, "", `{"approved":true}`)
	if res.code != http.StatusOK || res.body["rescue_approved_at"] == nil {
		t.Fatalf("staff approval: %d %s", res.code, res.raw)
	}
	res = do(t, f.h, http.MethodPost, path, f.masterToken, "", `{"approved":false}`)
	if res.code != http.StatusOK || res.body["rescue_approved_at"] != nil {
		t.Fatalf("revoke: %d %s", res.code, res.raw)
	}
}
