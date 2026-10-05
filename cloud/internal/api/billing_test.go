package api_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/store"
)

func intPtr(n int) *int { return &n }

// setLimits gives acme its own limits.
func (f *apiFixture) setLimits(t *testing.T, devices, seats *int) {
	t.Helper()
	ctx := context.Background()
	o, err := f.store.OrgByID(ctx, f.acmeID)
	if err != nil {
		t.Fatal(err)
	}
	e := o.Entitlements
	e.DeviceLimit, e.SeatLimit = devices, seats
	if _, err := f.store.SetEntitlements(ctx, f.acmeID, e); err != nil {
		t.Fatal(err)
	}
}

// overdue starts acme's dunning clock days ago.
func (f *apiFixture) overdue(t *testing.T, days int) {
	t.Helper()
	since := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	if _, err := f.store.SetBilling(context.Background(), f.acmeID, store.BillingUpdate{PastDueSince: &since}); err != nil {
		t.Fatal(err)
	}
}

func TestClaimsAndInvitesStopAtThePlansLimits(t *testing.T) {
	f := newAPIFixture(t, newFakeLink())
	// acme has one screen already.
	f.setLimits(t, intPtr(2), intPtr(2))
	_, code, _ := pendingDevice(t, f.store)
	if res := f.acme(t, http.MethodPost, "/v1/devices/claim", `{"pairing_code":"`+code+`"}`); res.code != http.StatusOK {
		t.Fatalf("first screen: %d %s", res.code, res.raw)
	}
	_, code, _ = pendingDevice(t, f.store)
	res := f.acme(t, http.MethodPost, "/v1/devices/claim", `{"pairing_code":"`+code+`"}`)
	if res.code != http.StatusPaymentRequired || res.problem(t) != "plan_limit" {
		t.Fatalf("second screen: %d %s", res.code, res.raw)
	}
	// A phone is told before the screen would refuse the intent.
	if res := f.acme(t, http.MethodPost, "/v1/claim-intents", `{}`); res.code != http.StatusPaymentRequired || res.problem(t) != "plan_limit" {
		t.Fatalf("claim intent: %d %s", res.code, res.raw)
	}
	// The owner is one seat; one invitation takes the other.
	if res := f.acme(t, http.MethodPost, "/v1/org/invites", `{"email":"a@acme.test","role":"editor"}`); res.code != http.StatusCreated {
		t.Fatalf("invite: %d %s", res.code, res.raw)
	}
	res = f.acme(t, http.MethodPost, "/v1/org/invites", `{"email":"b@acme.test","role":"editor"}`)
	if res.code != http.StatusPaymentRequired || res.problem(t) != "plan_limit" {
		t.Fatalf("invite past the seats: %d %s", res.code, res.raw)
	}
	// Billing shows what is used of what.
	res = f.acme(t, http.MethodGet, "/v1/billing", "")
	usage, _ := res.body["usage"].(map[string]any)
	ent, _ := res.body["entitlements"].(map[string]any)
	if res.code != http.StatusOK || usage["devices"] != 2.0 || usage["seats"] != 2.0 || ent["device_limit"] != 2.0 {
		t.Fatalf("billing: %d %s", res.code, res.raw)
	}
}

// Dunning never touches what screens play; it stops people changing it.
func TestDunningLocksEditingThenFreezesChanges(t *testing.T) {
	f := newAPIFixture(t, newFakeLink())
	pl := f.made(t, "/v1/playlists", `{"name":"Lunch"}`)

	f.overdue(t, 3)
	if res := f.acme(t, http.MethodPatch, "/v1/playlists/"+pl, `{"name":"Brunch"}`); res.code != http.StatusOK {
		t.Fatalf("overdue edit: %d %s", res.code, res.raw)
	}
	me := f.acme(t, http.MethodGet, "/v1/me", "")
	org, _ := me.body["org"].(map[string]any)
	b, _ := org["billing"].(map[string]any)
	if b["dunning"] != "overdue" || b["locks_at"] == nil {
		t.Fatalf("banner state: %s", me.raw)
	}

	f.overdue(t, 15)
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPatch, "/v1/playlists/" + pl, `{"name":"Dinner"}`},
		{http.MethodPost, "/v1/playlists", `{"name":"New"}`},
		{http.MethodPost, "/v1/devices/claim", `{"pairing_code":"7KQ4-M2XP"}`},
	} {
		res := f.acme(t, c.method, c.path, c.body)
		if res.code != http.StatusPaymentRequired || res.problem(t) != "payment_required" {
			t.Fatalf("locked %s %s: %d %s", c.method, c.path, res.code, res.raw)
		}
	}
	if res := f.acme(t, http.MethodGet, "/v1/playlists/"+pl, ""); res.code != http.StatusOK {
		t.Fatalf("reading while locked: %d", res.code)
	}
	if res := f.acme(t, http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, `{"name":"Door"}`); res.code != http.StatusOK {
		t.Fatalf("screen settings while locked: %d %s", res.code, res.raw)
	}

	f.overdue(t, 31)
	if res := f.acme(t, http.MethodPatch, "/v1/devices/"+f.acmeDeviceID, `{"name":"Hall"}`); res.code != http.StatusPaymentRequired {
		t.Fatalf("screen settings while frozen: %d %s", res.code, res.raw)
	}
	path := "/v1/devices/" + f.acmeDeviceID + "/commands"
	if res := f.acme(t, http.MethodPost, path, `{"name":"identify"}`); res.code != http.StatusAccepted {
		t.Fatalf("identify while frozen: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPost, path, `{"name":"refresh"}`); res.code != http.StatusPaymentRequired {
		t.Fatalf("refresh while frozen: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodGet, "/v1/billing", ""); res.code != http.StatusOK || res.body["dunning"] != "frozen" {
		t.Fatalf("billing while frozen: %d %s", res.code, res.raw)
	}
	// The screen still gets its manifest.
	if m := f.manifest(t, f.acmeDeviceID); m == nil {
		t.Fatal("no manifest while frozen")
	}
	// Releasing a screen lowers the bill: always allowed.
	if res := f.acme(t, http.MethodDelete, "/v1/devices/"+f.acmeDeviceID, ""); res.code != http.StatusNoContent {
		t.Fatalf("release while frozen: %d %s", res.code, res.raw)
	}
}

func TestPlatformManagesPlansAndOrgBilling(t *testing.T) {
	f := newAPIFixture(t, newFakeLink())
	boss := f.masterToken
	support := addAccount(t, f.store, "help@nexiq.app", store.PlatformSupport)
	helper := mobileSession(t, f.store, support.Email, "")

	res := do(t, f.h, http.MethodGet, "/v1/platform/plans", helper, "", "")
	if res.code != http.StatusOK || len(decodeArray(t, res.raw)) != 3 {
		t.Fatalf("plans: %d %s", res.code, res.raw)
	}
	body := `{"id":"acme-2027","name":"Acme contract","billing":"manual","device_limit":400}`
	if res := do(t, f.h, http.MethodPost, "/v1/platform/plans", helper, "", body); res.code != http.StatusForbidden {
		t.Fatalf("support creating a plan: %d", res.code)
	}
	if res := do(t, f.h, http.MethodPost, "/v1/platform/plans", boss, "", body); res.code != http.StatusCreated || res.body["currency"] != "usd" {
		t.Fatalf("create: %d %s", res.code, res.raw)
	}
	if res := do(t, f.h, http.MethodPost, "/v1/platform/plans", boss, "", body); res.code != http.StatusConflict || res.problem(t) != "plan_exists" {
		t.Fatalf("duplicate: %d %s", res.code, res.raw)
	}
	bad := `{"id":"bad-plan","name":"Bad","billing":"manual","self_serve":true}`
	if res := do(t, f.h, http.MethodPost, "/v1/platform/plans", boss, "", bad); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("self-serve manual plan: %d %s", res.code, res.raw)
	}
	res = do(t, f.h, http.MethodPatch, "/v1/platform/plans/standard", boss, "", `{"provider_price_id":"price_123","device_limit":null}`)
	if res.code != http.StatusOK || res.body["provider_price_id"] != "price_123" || res.body["device_limit"] != nil {
		t.Fatalf("update: %d %s", res.code, res.raw)
	}

	// Stripe owns a Stripe plan's status; a manual plan's is staff's.
	path := "/v1/platform/orgs/" + f.acmeID + "/billing"
	if res := do(t, f.h, http.MethodPatch, path, boss, "", `{"status":"past_due"}`); res.code != http.StatusConflict {
		t.Fatalf("status on a stripe plan: %d %s", res.code, res.raw)
	}
	res = do(t, f.h, http.MethodPatch, path, boss, "", `{"plan":"acme-2027","seat_limit":3,"status":"active","mrr_cents":90000}`)
	ent, _ := res.body["entitlements"].(map[string]any)
	if res.code != http.StatusOK || res.body["plan"] != "acme-2027" || ent["device_limit"] != 400.0 || ent["seat_limit"] != 3.0 ||
		res.body["status"] != "active" || res.body["mrr_cents"] != 90000.0 {
		t.Fatalf("contract: %d %s", res.code, res.raw)
	}
	stats := do(t, f.h, http.MethodGet, "/v1/platform/stats", helper, "", "")
	rev, _ := stats.body["billing"].(map[string]any)
	if stats.code != http.StatusOK || rev["mrr_cents"] != 90000.0 || rev["arr_cents"] != 1080000.0 || stats.body["organizations"] == nil {
		t.Fatalf("stats: %d %s", stats.code, stats.raw)
	}
	res = do(t, f.h, http.MethodPatch, path, boss, "", `{"past_due_since":"`+time.Now().Add(-20*24*time.Hour).UTC().Format(time.RFC3339)+`"}`)
	if res.code != http.StatusOK || res.body["dunning"] != "locked" {
		t.Fatalf("mark late: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPost, "/v1/playlists", `{"name":"x"}`); res.code != http.StatusPaymentRequired {
		t.Fatalf("the customer is locked: %d", res.code)
	}
	if res := do(t, f.h, http.MethodPatch, path, boss, "", `{"past_due_since":null}`); res.code != http.StatusOK || res.body["dunning"] != "good" {
		t.Fatalf("clear: %d %s", res.code, res.raw)
	}
	if res := do(t, f.h, http.MethodPatch, path, boss, "", `{"plan":"nope"}`); res.code != http.StatusUnprocessableEntity || res.problem(t) != "unknown_plan" {
		t.Fatalf("unknown plan: %d %s", res.code, res.raw)
	}
	if res := do(t, f.h, http.MethodPatch, path, helper, "", `{"note":"x"}`); res.code != http.StatusForbidden {
		t.Fatalf("support changing billing: %d", res.code)
	}
	if res := do(t, f.h, http.MethodGet, path, helper, "", ""); res.code != http.StatusOK || res.body["plan_detail"] == nil {
		t.Fatalf("support reading billing: %d %s", res.code, res.raw)
	}
}
