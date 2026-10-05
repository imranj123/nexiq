package api_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/billing/billingtest"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/jobs"
	"github.com/nexiq/signage/cloud/internal/mail"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
)

// P9's done-when: a stranger signs up, subscribes through Checkout, claims
// three screens, and is billed for three — every step through the API,
// with Stripe played by the fake and its webhooks signed.
func TestSignupCheckoutClaimThreeScreensBillsThree(t *testing.T) {
	s := seed(t)
	ctx := context.Background()
	stripe := billingtest.New()
	stripe.Prices[priceStandard] = billingtest.Price{UnitAmountCents: 2000, Interval: "month"}
	std, err := s.PlanByID(ctx, "standard")
	if err != nil {
		t.Fatal(err)
	}
	std.ProviderPriceID = priceStandard
	if _, err := s.UpdatePlan(ctx, *std); err != nil {
		t.Fatal(err)
	}
	queued := &recBilling{}
	m := &recMail{}
	h := httpx.Chain(api.New(api.Deps{
		Store: s, Box: testBox(), Mail: m, Hosts: tenancy.Resolver{Base: base, Scheme: "https"},
		Payments: stripe, BillingJobs: queued,
		Billing: api.BillingConfig{TermsVersion: termsVersion, Captcha: fakeCaptcha{}, WebhookSecret: billingtest.Secret},
	}), httpx.RequestIDs())
	worker := &jobs.Billing{Store: s, Provider: stripe, Log: slog.New(slog.DiscardHandler)}
	work := func() {
		t.Helper()
		syncs, events := queued.take()
		for _, id := range events {
			if err := worker.ProcessEvent(ctx, billing.Stripe, id); err != nil {
				t.Fatalf("event: %v", err)
			}
		}
		for _, org := range syncs {
			if err := worker.SyncQuantity(ctx, org); err != nil {
				t.Fatalf("sync: %v", err)
			}
		}
	}

	// 1. Sign up on app. and follow the emailed link.
	app := &browser{t: t, h: h, host: "app." + base}
	if r := app.do(http.MethodPost, "/v1/signup", signupBody("ada@cafe.test", "adas-cafe")); r.code != http.StatusAccepted {
		t.Fatalf("signup: %d %s", r.code, r.raw)
	}
	link := m.last(t, "ada@cafe.test", mail.SignupVerify).Data["action_url"]
	done := app.do(http.MethodPost, "/v1/signup/verify", `{"token":"`+tokenIn(t, link)+`"}`)
	if done.code != http.StatusOK {
		t.Fatalf("verify: %d %s", done.code, done.raw)
	}

	// 2. Arrive on the new host: set up the second factor every owner needs.
	tenant := &browser{t: t, h: h, host: "adas-cafe." + base}
	ho := tenant.do(http.MethodPost, "/v1/auth/handoff", `{"code":"`+tokenIn(t, done.body["url"].(string))+`"}`)
	if sess := session(t, enrollMFA(t, tenant, ho.body["challenge"].(string))); sess["role"] != "owner" {
		t.Fatalf("signed in as %v", sess)
	}

	// 3. No screen before a card: the claim sends the owner to checkout.
	if err := s.SetSetting(ctx, store.SettingTrialScreens, 3, ""); err != nil {
		t.Fatal(err)
	}
	_, first, _ := pendingDevice(t, s)
	if r := tenant.do(http.MethodPost, "/v1/devices/claim", `{"pairing_code":"`+first+`"}`); r.code != http.StatusPaymentRequired ||
		r.problem(t) != "card_required" {
		t.Fatalf("a claim before the card: %d %s", r.code, r.raw)
	}

	// 4. Checkout takes the card and starts the plan's trial; the webhook
	// confirms it.
	co := tenant.do(http.MethodPost, "/v1/billing/checkout", `{"plan":"standard"}`)
	if co.code != http.StatusOK {
		t.Fatalf("checkout: %d %s", co.code, co.raw)
	}
	if params := stripe.LastCheckout().Params; params.TrialDays != 14 || params.Quantity != 1 {
		t.Fatalf("checkout starts the trial and bills one screen: %+v", params)
	}
	sub, event := stripe.CompleteCheckout(stripe.LastCheckout().ID)
	req := httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook", strings.NewReader(string(event)))
	req.Host = "api." + base
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Stripe-Signature", billingtest.Signed(event))
	if r := serve(t, h, req); r.code != http.StatusOK {
		t.Fatalf("webhook: %d %s", r.code, r.raw)
	}
	work()

	// 5. Claim the trial's three screens by the codes they show.
	if r := tenant.do(http.MethodPost, "/v1/devices/claim", `{"pairing_code":"`+first+`"}`); r.code != http.StatusOK {
		t.Fatalf("claim: %d %s", r.code, r.raw)
	}
	for range 2 {
		_, code, _ := pendingDevice(t, s)
		if r := tenant.do(http.MethodPost, "/v1/devices/claim", `{"pairing_code":"`+code+`"}`); r.code != http.StatusOK {
			t.Fatalf("claim: %d %s", r.code, r.raw)
		}
	}
	work()

	// 6. Stripe bills three screens, and the organization says so.
	got, err := stripe.Subscription(ctx, sub.ID)
	if err != nil || got.Quantity != 3 {
		t.Fatalf("Stripe quantity: %+v %v", got, err)
	}
	b := tenant.do(http.MethodGet, "/v1/billing", "")
	subscription, _ := b.body["subscription"].(map[string]any)
	usage, _ := b.body["usage"].(map[string]any)
	if b.code != http.StatusOK || subscription["quantity"] != 3.0 || usage["devices"] != 3.0 ||
		b.body["status"] != billing.StatusTrialing {
		t.Fatalf("billing: %d %s", b.code, b.raw)
	}
	// 7. The trial's cap holds while it runs, and goes when it is paid.
	_, code, _ := pendingDevice(t, s)
	if r := tenant.do(http.MethodPost, "/v1/devices/claim", `{"pairing_code":"`+code+`"}`); r.code != http.StatusPaymentRequired ||
		r.problem(t) != "plan_limit" {
		t.Fatalf("a fourth screen in the trial: %d %s", r.code, r.raw)
	}
	paid := stripe.Update(sub.ID, func(sub *billing.Subscription) { sub.Status, sub.TrialEnd = "active", nil })
	req = httptest.NewRequest(http.MethodPost, "/v1/billing/stripe/webhook", strings.NewReader(string(paid)))
	req.Host = "api." + base
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Stripe-Signature", billingtest.Signed(paid))
	if r := serve(t, h, req); r.code != http.StatusOK {
		t.Fatalf("webhook: %d %s", r.code, r.raw)
	}
	work()
	if r := tenant.do(http.MethodPost, "/v1/devices/claim", `{"pairing_code":"`+code+`"}`); r.code != http.StatusOK {
		t.Fatalf("fourth screen once paying: %d %s", r.code, r.raw)
	}
	work()
	if got, _ := stripe.Subscription(ctx, sub.ID); got.Quantity != 4 {
		t.Fatalf("after a fourth screen: %d", got.Quantity)
	}
}
