package api_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/billing/billingtest"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/jobs"
	"github.com/nexiq/signage/cloud/internal/store"
)

// recBilling records the billing work the API schedules; the test runs it.
type recBilling struct {
	mu     sync.Mutex
	syncs  []string
	events []string
}

func (r *recBilling) SyncBilling(_ context.Context, orgID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.syncs = append(r.syncs, orgID)
	return nil
}

func (r *recBilling) BillingEvent(_ context.Context, _ *store.Store, _, eventID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, eventID)
	return nil
}

// take returns and forgets what was scheduled.
func (r *recBilling) take() (syncs, events []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	syncs, events = r.syncs, r.events
	r.syncs, r.events = nil, nil
	return syncs, events
}

type stripeFixture struct {
	*apiFixture
	stripe  *billingtest.Fake
	jobs    *recBilling
	billing *jobs.Billing
}

const (
	priceStandard = "price_standard"
	pricePro      = "price_pro"
)

// newStripeFixture is the API fixture with the fake Stripe behind it, and
// both self-serve plans on sale.
func newStripeFixture(t *testing.T) *stripeFixture {
	t.Helper()
	f := &stripeFixture{apiFixture: newAPIFixture(t, newFakeLink()), stripe: billingtest.New(), jobs: &recBilling{}}
	f.stripe.Prices[priceStandard] = billingtest.Price{UnitAmountCents: 2000, Interval: "month"}
	f.stripe.Prices[pricePro] = billingtest.Price{UnitAmountCents: 3500, Interval: "month"}
	f.h = httpx.Chain(api.New(api.Deps{
		Store: f.store, Box: testBox(), Mail: &recMail{}, Payments: f.stripe, BillingJobs: f.jobs,
		Billing: api.BillingConfig{WebhookSecret: billingtest.Secret},
	}), httpx.RequestIDs())
	f.billing = &jobs.Billing{Store: f.store, Provider: f.stripe, Log: slog.New(slog.DiscardHandler)}
	ctx := context.Background()
	for id, price := range map[string]string{"standard": priceStandard, "pro": pricePro} {
		p, err := f.store.PlanByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		p.ProviderPriceID = price
		if _, err := f.store.UpdatePlan(ctx, *p); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// deliver posts a webhook as Stripe signs it.
func (f *stripeFixture) deliver(t *testing.T, payload []byte) response {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook", strings.NewReader(string(payload)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Stripe-Signature", billingtest.Signed(payload))
	return serve(t, f.h, req)
}

// work processes the events the webhook queued, and the syncs.
func (f *stripeFixture) work(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	syncs, events := f.jobs.take()
	for _, id := range events {
		if err := f.billing.ProcessEvent(ctx, billing.Stripe, id); err != nil {
			t.Fatalf("event %s: %v", id, err)
		}
	}
	for _, org := range syncs {
		if err := f.billing.SyncQuantity(ctx, org); err != nil {
			t.Fatalf("sync %s: %v", org, err)
		}
	}
}

func (f *stripeFixture) org(t *testing.T) *store.Organization {
	t.Helper()
	o, err := f.store.OrgByID(context.Background(), f.acmeID)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// subscribe checks acme out on plan and pays, returning its subscription.
func (f *stripeFixture) subscribe(t *testing.T, plan string) *billing.Subscription {
	t.Helper()
	res := f.acme(t, http.MethodPost, "/v1/billing/checkout", `{"plan":"`+plan+`"}`)
	if res.code != http.StatusOK || !strings.HasPrefix(res.body["url"].(string), "https://checkout.stripe.test/") {
		t.Fatalf("checkout: %d %s", res.code, res.raw)
	}
	sub, event := f.stripe.CompleteCheckout(f.stripe.LastCheckout().ID)
	if res := f.deliver(t, event); res.code != http.StatusOK || res.body["received"] != true {
		t.Fatalf("webhook: %d %s", res.code, res.raw)
	}
	f.work(t)
	return sub
}

func TestCheckoutSubscribesAndTheWebhookRecordsIt(t *testing.T) {
	f := newStripeFixture(t)
	// Carry a running trial into Stripe.
	end := time.Now().Add(10 * 24 * time.Hour).UTC().Truncate(time.Second)
	if _, err := f.platform.Exec(context.Background(),
		`UPDATE organizations SET billing_status = 'trialing', trial_ends_at = $2 WHERE id = $1`, f.acmeID, end); err != nil {
		t.Fatal(err)
	}
	if res := f.acme(t, http.MethodPost, "/v1/billing/checkout", `{"plan":"enterprise"}`); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("a sales-led plan: %d %s", res.code, res.raw)
	}
	editor := editorToken(t, f.apiFixture)
	if res := do(t, f.h, http.MethodPost, "/v1/billing/checkout", editor, "acme", `{"plan":"standard"}`); res.code != http.StatusForbidden {
		t.Fatalf("an editor paying: %d", res.code)
	}

	sub := f.subscribe(t, "standard")
	co := f.stripe.LastCheckout().Params
	if co.Quantity != 1 || co.PriceID != priceStandard || co.TrialEnd == nil || !co.TrialEnd.Equal(end) ||
		!strings.Contains(co.SuccessURL, "/billing?checkout=done") {
		t.Fatalf("checkout params: %+v", co)
	}
	o := f.org(t)
	if o.Billing.Status != billing.StatusTrialing || o.Billing.SubscriptionID != sub.ID || o.Billing.ItemID != sub.ItemID ||
		o.Billing.CustomerID != sub.CustomerID || o.Billing.BilledQuantity == nil || *o.Billing.BilledQuantity != 1 {
		t.Fatalf("after checkout: %+v", o.Billing)
	}
	// The trial's cap on screens holds until the trial ends; the plan's
	// own limit applies then.
	if l := o.EffectiveDeviceLimit(billing.DefaultTrialScreens); l == nil || *l != billing.DefaultTrialScreens {
		t.Fatalf("limit while trialing: %v", l)
	}
	o.Billing.Status = billing.StatusActive
	if l := o.EffectiveDeviceLimit(billing.DefaultTrialScreens); l == nil || *l != 50 {
		t.Fatalf("limit once paying: %v", l)
	}
	if res := f.acme(t, http.MethodPost, "/v1/billing/checkout", `{"plan":"pro"}`); res.code != http.StatusConflict || res.problem(t) != "already_subscribed" {
		t.Fatalf("second checkout: %d %s", res.code, res.raw)
	}
	res := f.acme(t, http.MethodPost, "/v1/billing/portal", "")
	if res.code != http.StatusOK || !strings.Contains(res.body["url"].(string), sub.CustomerID) {
		t.Fatalf("portal: %d %s", res.code, res.raw)
	}
	res = f.acme(t, http.MethodGet, "/v1/billing", "")
	if res.code != http.StatusOK || res.body["can_manage"] != true || res.body["status"] != "trialing" {
		t.Fatalf("billing: %d %s", res.code, res.raw)
	}
}

// Stripe delivers at least once and in no particular order. Each event is
// stored once, and the subscription is re-read, so the last word is always
// Stripe's current state.
func TestWebhooksAreIdempotentAndOrderFree(t *testing.T) {
	f := newStripeFixture(t)
	sub := f.subscribe(t, "standard")

	pastDue := f.stripe.Update(sub.ID, func(s *billing.Subscription) { s.Status = "past_due" })
	paid := f.stripe.Update(sub.ID, func(s *billing.Subscription) { s.Status = "active" })
	// The newer event first, then the older, then the newer again.
	for i, ev := range [][]byte{paid, pastDue, paid} {
		res := f.deliver(t, ev)
		if res.code != http.StatusOK || (i == 2) != (res.body["duplicate"] == true) {
			t.Fatalf("delivery %d: %d %s", i, res.code, res.raw)
		}
	}
	if _, events := f.jobs.take(); len(events) != 2 {
		t.Fatalf("queued %d events, want 2", len(events))
	} else {
		// Worked in the order delivered.
		for _, id := range events {
			if err := f.billing.ProcessEvent(context.Background(), billing.Stripe, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	o := f.org(t)
	if o.Billing.Status != billing.StatusActive || o.Billing.PastDueSince != nil || o.Billing.MRRCents != 2000 {
		t.Fatalf("after out-of-order events: %+v", o.Billing)
	}

	// A failed payment starts dunning; the invoice event (2025-03-31 shape)
	// names the subscription under parent.
	f.stripe.Update(sub.ID, func(s *billing.Subscription) { s.Status = "past_due" })
	if res := f.deliver(t, f.stripe.InvoiceEvent("invoice.payment_failed", sub.ID)); res.code != http.StatusOK {
		t.Fatalf("invoice: %d", res.code)
	}
	f.work(t)
	if o := f.org(t); o.Billing.Status != billing.StatusPastDue || o.Dunning(time.Now()).Stage != billing.Overdue {
		t.Fatalf("after a failed payment: %+v", o.Billing)
	}
	// An event about nothing we track is stored and ignored.
	if res := f.deliver(t, []byte(`{"id":"evt_other","object":"event","type":"customer.created","created":1800000000,"data":{"object":{"id":"cus_x","object":"customer"}}}`)); res.code != http.StatusOK {
		t.Fatalf("other event: %d", res.code)
	}
	f.work(t)

	// Unsigned, badly signed or unconfigured: refused.
	req := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook", strings.NewReader(string(paid)))
	req.Header.Set("Stripe-Signature", billing.SignatureHeader(paid, "whsec_wrong", time.Now()))
	if res := serve(t, f.h, req); res.code != http.StatusBadRequest {
		t.Fatalf("bad signature: %d", res.code)
	}
	unconfigured := handler(f.store, nil)
	req = httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook", strings.NewReader(string(paid)))
	req.Header.Set("Stripe-Signature", billingtest.Signed(paid))
	if res := serve(t, unconfigured, req); res.code != http.StatusServiceUnavailable {
		t.Fatalf("no secret: %d", res.code)
	}
}

func TestPlanChangesInThePortalMoveTheOrganization(t *testing.T) {
	f := newStripeFixture(t)
	sub := f.subscribe(t, "standard")
	if res := f.deliver(t, f.stripe.Update(sub.ID, func(s *billing.Subscription) { s.PriceID = pricePro })); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	f.work(t)
	o := f.org(t)
	if o.Plan != "pro" || *o.Entitlements.DeviceLimit != 500 || o.Billing.MRRCents != 3500 {
		t.Fatalf("after the portal change: plan %s %+v %+v", o.Plan, o.Entitlements, o.Billing)
	}
}

// A subscription is applied to the organization that is its customer, and
// not at all when its metadata names another.
func TestASubscriptionNamingAnotherOrganizationIsNotApplied(t *testing.T) {
	f := newStripeFixture(t)
	sub := f.subscribe(t, "standard")
	globex := globexID(t, f.apiFixture)
	ev := f.stripe.Update(sub.ID, func(s *billing.Subscription) { s.OrgID = globex; s.Status = "past_due" })
	if res := f.deliver(t, ev); res.code != http.StatusOK {
		t.Fatal(res.raw)
	}
	f.work(t)
	if o := f.org(t); o.Billing.Status != billing.StatusTrialing && o.Billing.Status != billing.StatusActive {
		t.Fatalf("applied a mismatched subscription: %+v", o.Billing)
	}
	var problem *string
	if err := f.platform.QueryRow(context.Background(),
		`SELECT error FROM billing_events ORDER BY received_at DESC LIMIT 1`).Scan(&problem); err != nil || problem == nil ||
		!strings.Contains(*problem, "belongs to") {
		t.Fatalf("recorded problem: %v %v", problem, err)
	}
}

func TestClaimsAndReleasesSyncTheQuantity(t *testing.T) {
	f := newStripeFixture(t)
	f.subscribe(t, "standard")
	for range 2 {
		_, code, _ := pendingDevice(t, f.store)
		if res := f.acme(t, http.MethodPost, "/v1/devices/claim", `{"pairing_code":"`+code+`"}`); res.code != http.StatusOK {
			t.Fatalf("claim: %d %s", res.code, res.raw)
		}
	}
	syncs, _ := f.jobs.take()
	if len(syncs) != 2 || syncs[0] != f.acmeID {
		t.Fatalf("syncs %v", syncs)
	}
	if err := f.billing.SyncQuantity(context.Background(), f.acmeID); err != nil {
		t.Fatal(err)
	}
	if q := f.stripe.Quantities; len(q) != 1 || q[0].Quantity != 3 {
		t.Fatalf("quantities %+v", q)
	}
	o := f.org(t)
	if *o.Billing.BilledQuantity != 3 || o.Billing.MRRCents != 0 && o.Billing.Status == billing.StatusTrialing {
		t.Fatalf("billed %+v", o.Billing)
	}
	// Syncing again changes nothing; releasing a screen lowers it.
	if err := f.billing.SyncQuantity(context.Background(), f.acmeID); err != nil || len(f.stripe.Quantities) != 1 {
		t.Fatalf("idle sync: %v %+v", err, f.stripe.Quantities)
	}
	if res := f.acme(t, http.MethodDelete, "/v1/devices/"+f.acmeDeviceID, ""); res.code != http.StatusNoContent {
		t.Fatalf("release: %d", res.code)
	}
	f.work(t)
	if q := f.stripe.Quantities; q[len(q)-1].Quantity != 2 {
		t.Fatalf("after a release: %+v", q)
	}
}

func TestReconcileEndsTrialsAndCatchesDrift(t *testing.T) {
	f := newStripeFixture(t)
	ctx := context.Background()
	gone := time.Now().Add(-time.Hour)
	globex := globexID(t, f.apiFixture)
	if _, err := f.platform.Exec(ctx,
		`UPDATE organizations SET billing_status = 'trialing', trial_ends_at = $2 WHERE id = $1`, globex, gone); err != nil {
		t.Fatal(err)
	}
	f.subscribe(t, "standard")
	// A screen claimed where no event said so (by a phone's claim intent,
	// through another replica).
	if _, err := f.platform.Exec(ctx, `UPDATE devices SET org_id = $1, status = 'active' WHERE id = $2`, f.acmeID, f.globexDeviceID); err != nil {
		t.Fatal(err)
	}
	if err := f.billing.Reconcile(ctx, f.jobs); err != nil {
		t.Fatal(err)
	}
	o, _ := f.store.OrgByID(ctx, globex)
	if o.Billing.Status != billing.StatusPastDue || o.Billing.PastDueSince == nil || !o.Billing.PastDueSince.Equal(gone.Truncate(time.Microsecond)) {
		t.Fatalf("expired trial: %+v", o.Billing)
	}
	if syncs, _ := f.jobs.take(); len(syncs) != 1 || syncs[0] != f.acmeID {
		t.Fatalf("drift syncs: %v", syncs)
	}
}

// serve runs one prepared request.
func serve(t *testing.T, h http.Handler, r *http.Request) response {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	out := response{code: rec.Code, header: rec.Header(), raw: rec.Body.String()}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

// An organization closed with its last member's account stops paying: the
// sync ends the subscription with its period.
func TestClosingAnOrganizationWithItsAccountEndsTheSubscription(t *testing.T) {
	f := newStripeFixture(t)
	sub := f.subscribe(t, "standard")
	r := do(t, f.h, http.MethodPost, "/v1/account/delete", f.acmeToken, "", `{"password":"`+testPassword+`"}`)
	if r.code != http.StatusOK || r.body["closed_orgs"].([]any)[0] != "Acme" {
		t.Fatalf("delete: %d %s", r.code, r.raw)
	}
	f.work(t)
	if len(f.stripe.Cancelled) != 1 || f.stripe.Cancelled[0] != sub.ID {
		t.Fatalf("cancelled %v, want %s", f.stripe.Cancelled, sub.ID)
	}
	if got, _ := f.stripe.Subscription(context.Background(), sub.ID); !got.CancelAtPeriodEnd {
		t.Fatal("the subscription goes on")
	}
}
