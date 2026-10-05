package api_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/billing/billingtest"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/jobs"
	"github.com/nexiq/signage/cloud/internal/store"
)

const priceLKStandard = "price_lk_standard"

type lkFixture struct {
	*apiFixture
	lk      *billingtest.Fake
	jobs    *recBilling
	billing *jobs.Billing
}

// newLKFixture is the API fixture billing through a fake payments.lk, with
// a flat, self-serve plan in rupees (Rs 4,500 a month, a 14-day trial) and
// acme waiting for its card.
func newLKFixture(t *testing.T) *lkFixture {
	t.Helper()
	f := &lkFixture{apiFixture: newAPIFixture(t, newFakeLink()), lk: billingtest.New(), jobs: &recBilling{}}
	f.lk.Kind = billing.PaymentsLK
	f.lk.Prices[priceLKStandard] = billingtest.Price{UnitAmountCents: 450000, Interval: "month"}
	f.h = httpx.Chain(api.New(api.Deps{
		Store: f.store, Box: testBox(), Mail: &recMail{}, Payments: f.lk, BillingJobs: f.jobs,
		Billing: api.BillingConfig{Currency: "lkr", WebhookSecret: billingtest.Secret, AppScheme: "nexiq"},
	}), httpx.RequestIDs())
	f.billing = &jobs.Billing{Store: f.store, Provider: f.lk, Log: slog.New(slog.DiscardHandler)}
	ctx := context.Background()
	if _, err := f.store.CreatePlan(ctx, store.Plan{
		ID: "lk-standard", Name: "Standard", Billing: billing.PaymentsLK, SelfServe: true, ProviderPriceID: priceLKStandard,
		Pricing: billing.Flat, UnitAmountCents: 450000, Currency: "lkr", Interval: "month", DeviceLimit: intPtr(10),
		SeatLimit: intPtr(5), TrialDays: 14,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.platform.Exec(ctx, `UPDATE organizations SET billing_status = 'pending' WHERE id = $1`, f.acmeID); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *lkFixture) deliver(t *testing.T, payload []byte) response {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/billing/paymentslk/webhook", strings.NewReader(string(payload)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Payments-Signature", billingtest.Signed(payload))
	return serve(t, f.h, req)
}

func (f *lkFixture) work(t *testing.T) {
	t.Helper()
	_, events := f.jobs.take()
	for _, id := range events {
		if err := f.billing.ProcessEvent(context.Background(), billing.PaymentsLK, id); err != nil {
			t.Fatalf("event %s: %v", id, err)
		}
	}
}

func (f *lkFixture) org(t *testing.T) *store.Organization {
	t.Helper()
	o, err := f.store.OrgByID(context.Background(), f.acmeID)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// The card comes first: checkout from the app starts the plan's trial with
// the card, and the screens are lent only once payments.lk has it.
func TestPaymentsLKCheckoutFromTheAppStartsTheTrialWithTheCard(t *testing.T) {
	f := newLKFixture(t)

	b := f.acme(t, http.MethodGet, "/v1/billing", "")
	if b.code != http.StatusOK || b.body["status"] != "pending" || b.body["provider"] != "paymentslk" {
		t.Fatalf("billing: %d %s", b.code, b.raw)
	}
	if plans, _ := b.body["plans"].([]any); len(plans) != 1 || plans[0].(map[string]any)["id"] != "lk-standard" {
		t.Fatalf("plans on sale: %v", b.body["plans"])
	}
	// The default plans are Stripe's: not sold here.
	if res := f.acme(t, http.MethodPost, "/v1/billing/checkout", `{"plan":"standard"}`); res.code != http.StatusServiceUnavailable {
		t.Fatalf("a Stripe plan: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPost, "/v1/billing/checkout", `{"plan":"lk-standard","return":"elsewhere"}`); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("an unknown return: %d %s", res.code, res.raw)
	}

	res := f.acme(t, http.MethodPost, "/v1/billing/checkout", `{"plan":"lk-standard","return":"app"}`)
	if res.code != http.StatusOK || !strings.HasPrefix(res.body["url"].(string), "https://checkout.paymentslk.test/") {
		t.Fatalf("checkout: %d %s", res.code, res.raw)
	}
	co := f.lk.LastCheckout()
	if p := co.Params; p.TrialDays != 14 || p.Quantity != 1 || p.PriceID != priceLKStandard ||
		p.SuccessURL != "nexiq://billing/return?checkout=done" || p.CancelURL != "nexiq://billing/return?checkout=canceled" {
		t.Fatalf("checkout params: %+v", p)
	}
	o := f.org(t)
	if o.Billing.Provider != billing.PaymentsLK || o.Billing.CustomerID == "" || o.Billing.SubscriptionID != co.Subscription ||
		o.Billing.Status != billing.StatusPending {
		t.Fatalf("after checkout, before paying: %+v", o.Billing)
	}

	// The customer saves the card: payments.lk reports the trial.
	sub, event := f.lk.CompleteCheckout(co.ID)
	if r := f.deliver(t, event); r.code != http.StatusOK || r.body["received"] != true {
		t.Fatalf("webhook: %d %s", r.code, r.raw)
	}
	f.work(t)
	o = f.org(t)
	if o.Billing.Status != billing.StatusTrialing || o.Billing.SubscriptionID != sub.ID || o.Billing.TrialEndsAt == nil ||
		o.Billing.MRRCents != 0 {
		t.Fatalf("trialing: %+v", o.Billing)
	}
	if l := o.EffectiveDeviceLimit(billing.DefaultTrialScreens); l == nil || *l != 1 {
		t.Fatalf("trial screens: %v", l)
	}

	// Paid when the trial ends: the plan's own limit, and its MRR.
	paid := f.lk.Update(sub.ID, func(s *billing.Subscription) { s.Status, s.TrialEnd = "active", nil })
	f.deliver(t, paid)
	f.work(t)
	o = f.org(t)
	if o.Billing.Status != billing.StatusActive || o.Billing.MRRCents != 450000 {
		t.Fatalf("paying: %+v", o.Billing)
	}
	if l := o.EffectiveDeviceLimit(billing.DefaultTrialScreens); l == nil || *l != 10 {
		t.Fatalf("plan limit: %v", l)
	}

	// The portal returns to the app.
	portal := f.acme(t, http.MethodPost, "/v1/billing/portal", `{"return":"app"}`)
	if portal.code != http.StatusOK || !strings.Contains(portal.body["url"].(string), "return=nexiq://billing/return") {
		t.Fatalf("portal: %d %s", portal.code, portal.raw)
	}
	web := f.acme(t, http.MethodPost, "/v1/billing/portal", "")
	if web.code != http.StatusOK || !strings.Contains(web.body["url"].(string), "/billing") ||
		strings.Contains(web.body["url"].(string), "nexiq://") {
		t.Fatalf("portal from the web: %d %s", web.code, web.raw)
	}
}

func TestPaymentsLKWebhooksAreSignedStoredOnceAndOnlyItsOwn(t *testing.T) {
	f := newLKFixture(t)
	f.acme(t, http.MethodPost, "/v1/billing/checkout", `{"plan":"lk-standard"}`)
	_, event := f.lk.CompleteCheckout(f.lk.LastCheckout().ID)

	if r := f.deliver(t, event); r.code != http.StatusOK || r.body["duplicate"] == true {
		t.Fatalf("first: %d %s", r.code, r.raw)
	}
	if r := f.deliver(t, event); r.code != http.StatusOK || r.body["duplicate"] != true {
		t.Fatalf("again: %d %s", r.code, r.raw)
	}
	if _, events := f.jobs.take(); len(events) != 1 {
		t.Fatalf("queued %v", events)
	}

	bad := httptest.NewRequest(http.MethodPost, "/v1/billing/paymentslk/webhook", strings.NewReader(string(event)))
	bad.Header.Set("Content-Type", "application/json")
	bad.Header.Set("Payments-Signature", "t=1,v1=00")
	if r := serve(t, f.h, bad); r.code != http.StatusBadRequest {
		t.Fatalf("bad signature: %d", r.code)
	}
	// A Stripe webhook is not listened to on a payments.lk installation.
	stripe := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook", strings.NewReader(string(event)))
	stripe.Header.Set("Content-Type", "application/json")
	stripe.Header.Set("Stripe-Signature", billingtest.Signed(event))
	if r := serve(t, f.h, stripe); r.code != http.StatusServiceUnavailable {
		t.Fatalf("the other provider's route: %d", r.code)
	}
}

// A webhook that never arrived is found in payments.lk's event log by the
// reconcile, and applied: the failed renewal starts dunning.
func TestReconcileReadsPaymentsLKsEventLog(t *testing.T) {
	f := newLKFixture(t)
	ctx := context.Background()
	f.acme(t, http.MethodPost, "/v1/billing/checkout", `{"plan":"lk-standard"}`)
	sub, event := f.lk.CompleteCheckout(f.lk.LastCheckout().ID)
	f.deliver(t, event)
	f.work(t)

	// Renewal fails; payments.lk logs it, but the webhook is lost.
	f.lk.Update(sub.ID, func(s *billing.Subscription) { s.Status, s.TrialEnd = "past_due", nil })
	f.lk.InvoiceEvent("invoice.payment_failed", sub.ID)
	if err := f.billing.Reconcile(ctx, f.jobs); err != nil {
		t.Fatal(err)
	}
	_, events := f.jobs.take()
	if len(events) != 2 {
		t.Fatalf("missed events found: %v", events)
	}
	for _, id := range events {
		if err := f.billing.ProcessEvent(ctx, billing.PaymentsLK, id); err != nil {
			t.Fatal(err)
		}
	}
	if o := f.org(t); o.Billing.Status != billing.StatusPastDue || o.Billing.PastDueSince == nil {
		t.Fatalf("after the missed renewal: %+v", o.Billing)
	}
	// The next pass finds nothing new.
	if err := f.billing.Reconcile(ctx, f.jobs); err != nil {
		t.Fatal(err)
	}
	if _, again := f.jobs.take(); len(again) != 0 {
		t.Fatalf("read twice: %v", again)
	}
	if at, err := f.store.BillingEventCursor(ctx, billing.PaymentsLK); err != nil || time.Since(at) > time.Minute {
		t.Fatalf("cursor %v %v", at, err)
	}
}
