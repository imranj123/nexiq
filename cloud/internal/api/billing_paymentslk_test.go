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
	if b.code != http.StatusOK || b.body["status"] != "pending" || b.body["provider"] != "paymentslk" ||
		!strings.HasSuffix(b.body["console_url"].(string), "/billing") {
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

	// A trial has nothing to pay, so payments.lk gives no checkout: the card
	// is added in the portal, which returns to the app.
	res := f.acme(t, http.MethodPost, "/v1/billing/checkout", `{"plan":"lk-standard","return":"app"}`)
	if res.code != http.StatusOK || !strings.HasPrefix(res.body["url"].(string), "https://billing.paymentslk.test/") ||
		!strings.HasSuffix(res.body["url"].(string), "?return=nexiq://billing/return?checkout=done") {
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

	// Back without a card, then Add card again: the same trial, not another.
	again := f.acme(t, http.MethodPost, "/v1/billing/checkout", `{"plan":"lk-standard","return":"app"}`)
	if again.code != http.StatusOK || !strings.HasPrefix(again.body["url"].(string), "https://billing.paymentslk.test/") {
		t.Fatalf("checkout again: %d %s", again.code, again.raw)
	}
	if f.lk.LastCheckout().ID != co.ID || f.org(t).Billing.SubscriptionID != co.Subscription {
		t.Fatalf("a second subscription was started: %+v", f.org(t).Billing)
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

// Staff make payments.lk plans from the platform console: the cloud makes
// each price, a new amount is a new price, and subscribers move only when
// staff move them.
func TestPlatformPlansMakeTheirPricesOnPaymentsLK(t *testing.T) {
	f := newLKFixture(t)
	boss := f.masterToken

	body := `{"id":"lk-pro","name":"Pro","billing":"paymentslk","self_serve":true,"unit_amount_cents":900000,` +
		`"currency":"lkr","interval":"month","device_limit":50,"trial_days":7}`
	res := do(t, f.h, http.MethodPost, "/v1/platform/plans", boss, "", body)
	if res.code != http.StatusCreated || res.body["provider_price_id"] == "" || res.body["pricing"] != "flat" {
		t.Fatalf("create: %d %s", res.code, res.raw)
	}
	first := res.body["provider_price_id"].(string)
	if len(f.lk.MadePrices) != 1 || f.lk.MadePrices[0].UnitAmountCents != 900000 || f.lk.MadePrices[0].ProductName != "Pro" {
		t.Fatalf("prices made: %+v", f.lk.MadePrices)
	}
	byHand := `{"id":"lk-x","name":"X","billing":"paymentslk","provider_price_id":"price_mine","unit_amount_cents":100}`
	if res := do(t, f.h, http.MethodPost, "/v1/platform/plans", boss, "", byHand); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("a price given by hand: %d %s", res.code, res.raw)
	}
	perScreen := `{"id":"lk-y","name":"Y","billing":"paymentslk","pricing":"per_screen","unit_amount_cents":100}`
	if res := do(t, f.h, http.MethodPost, "/v1/platform/plans", boss, "", perScreen); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("a per-screen payments.lk plan: %d %s", res.code, res.raw)
	}

	// Renaming makes no price; a new amount does.
	if res := do(t, f.h, http.MethodPatch, "/v1/platform/plans/lk-pro", boss, "", `{"name":"Pro+"}`); res.code != http.StatusOK ||
		res.body["provider_price_id"] != first || len(f.lk.MadePrices) != 1 {
		t.Fatalf("rename: %d %s", res.code, res.raw)
	}

	// Acme subscribes to the first price.
	if _, err := f.platform.Exec(context.Background(), `UPDATE organizations SET plan = 'lk-pro' WHERE id = $1`, f.acmeID); err != nil {
		t.Fatal(err)
	}
	f.acme(t, http.MethodPost, "/v1/billing/checkout", `{"plan":"lk-pro"}`)
	sub, event := f.lk.CompleteCheckout(f.lk.LastCheckout().ID)
	f.deliver(t, event)
	f.work(t)

	res = do(t, f.h, http.MethodPatch, "/v1/platform/plans/lk-pro", boss, "", `{"unit_amount_cents":1000000}`)
	second, _ := res.body["provider_price_id"].(string)
	if res.code != http.StatusOK || second == "" || second == first || len(f.lk.MadePrices) != 2 {
		t.Fatalf("new amount: %d %s", res.code, res.raw)
	}
	if len(f.lk.PriceChanges) != 0 {
		t.Fatal("subscribers moved without being asked")
	}
	support := addAccount(t, f.store, "help@nexiq.app", store.PlatformSupport)
	helper := mobileSession(t, f.store, support.Email, "")
	if res := do(t, f.h, http.MethodPost, "/v1/platform/plans/lk-pro/move-subscribers", helper, "", ""); res.code != http.StatusForbidden {
		t.Fatalf("support moving subscribers: %d", res.code)
	}
	res = do(t, f.h, http.MethodPost, "/v1/platform/plans/lk-pro/move-subscribers", boss, "", "")
	if res.code != http.StatusOK || res.body["moved"] != 1.0 || len(f.lk.PriceChanges) != 1 || f.lk.PriceChanges[0] != sub.ID+"→"+second {
		t.Fatalf("move: %d %s %v", res.code, res.raw, f.lk.PriceChanges)
	}
}

func TestInvoicesAndBillingSettings(t *testing.T) {
	f := newLKFixture(t)
	boss := f.masterToken

	if res := f.acme(t, http.MethodGet, "/v1/billing/invoices", ""); res.code != http.StatusOK || res.body["items"] == nil ||
		len(res.body["items"].([]any)) != 0 {
		t.Fatalf("no customer yet: %d %s", res.code, res.raw)
	}
	f.acme(t, http.MethodPost, "/v1/billing/checkout", `{"plan":"lk-standard"}`)
	cus := f.org(t).Billing.CustomerID
	paid := time.Date(2026, 10, 1, 0, 0, 5, 0, time.UTC)
	f.lk.InvoiceList = map[string][]billing.Invoice{cus: {{
		ID: "in_1", Number: "NX-0001", Status: "paid", TotalCents: 450000, Currency: "lkr", CreatedAt: paid,
		URL: "https://payments.lk/i/in_1",
	}}}
	res := f.acme(t, http.MethodGet, "/v1/billing/invoices", "")
	items, _ := res.body["items"].([]any)
	if res.code != http.StatusOK || len(items) != 1 {
		t.Fatalf("invoices: %d %s", res.code, res.raw)
	}
	if in := items[0].(map[string]any); in["number"] != "NX-0001" || in["total_cents"] != 450000.0 ||
		in["url"] != "https://payments.lk/i/in_1" || in["created_at"] != "2026-10-01T00:00:05Z" {
		t.Fatalf("invoice %v", in)
	}
	editor := editorToken(t, f.apiFixture)
	if res := do(t, f.h, http.MethodGet, "/v1/billing/invoices", editor, "acme", ""); res.code != http.StatusForbidden {
		t.Fatalf("an editor reading invoices: %d", res.code)
	}

	// Defaults, then staff change them.
	res = do(t, f.h, http.MethodGet, "/v1/platform/billing-settings", boss, "", "")
	mc, _ := res.body["mobile_checkout"].(map[string]any)
	if res.code != http.StatusOK || res.body["trial_screens"] != 1.0 || mc["android"] != true || mc["ios"] != false {
		t.Fatalf("defaults: %d %s", res.code, res.raw)
	}
	res = do(t, f.h, http.MethodPatch, "/v1/platform/billing-settings", boss, "",
		`{"trial_screens":2,"mobile_checkout":{"android":true,"ios":true}}`)
	mc, _ = res.body["mobile_checkout"].(map[string]any)
	if res.code != http.StatusOK || res.body["trial_screens"] != 2.0 || mc["ios"] != true {
		t.Fatalf("update: %d %s", res.code, res.raw)
	}
	b := f.acme(t, http.MethodGet, "/v1/billing", "")
	if mc, _ := b.body["mobile_checkout"].(map[string]any); mc["ios"] != true {
		t.Fatalf("billing's mobile checkout: %s", b.raw)
	}
	if res := do(t, f.h, http.MethodPatch, "/v1/platform/billing-settings", boss, "", `{"trial_screens":-1}`); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("negative trial screens: %d", res.code)
	}
}
