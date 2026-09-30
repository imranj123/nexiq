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
	std.StripePriceID = priceStandard
	if _, err := s.UpdatePlan(ctx, *std); err != nil {
		t.Fatal(err)
	}
	queued := &recBilling{}
	m := &recMail{}
	h := httpx.Chain(api.New(api.Deps{
		Store: s, Box: testBox(), Mail: m, Hosts: tenancy.Resolver{Base: base, Scheme: "https"},
		Stripe: stripe, BillingJobs: queued,
		Billing: api.BillingConfig{TermsVersion: termsVersion, Captcha: fakeCaptcha{}, WebhookSecret: billingtest.Secret},
	}), httpx.RequestIDs())
	worker := &jobs.Billing{Store: s, Stripe: stripe, Log: slog.New(slog.DiscardHandler)}
	work := func() {
		t.Helper()
		syncs, events := queued.take()
		for _, id := range events {
			if err := worker.ProcessEvent(ctx, id); err != nil {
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

	// 3. Subscribe: Checkout, paid by the customer, confirmed by webhook.
	co := tenant.do(http.MethodPost, "/v1/billing/checkout", `{"plan":"standard"}`)
	if co.code != http.StatusOK {
		t.Fatalf("checkout: %d %s", co.code, co.raw)
	}
	if params := stripe.LastCheckout().Params; params.TrialEnd == nil || params.Quantity != 1 {
		t.Fatalf("checkout carries the trial and bills one screen: %+v", params)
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

	// 4. Claim three screens by the codes they show.
	for range 3 {
		_, code, _ := pendingDevice(t, s)
		if r := tenant.do(http.MethodPost, "/v1/devices/claim", `{"pairing_code":"`+code+`"}`); r.code != http.StatusOK {
			t.Fatalf("claim: %d %s", r.code, r.raw)
		}
	}
	work()

	// 5. Stripe bills three screens, and the organization says so.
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
	// The trial's three-screen cap is gone: a fourth claims.
	_, code, _ := pendingDevice(t, s)
	if r := tenant.do(http.MethodPost, "/v1/devices/claim", `{"pairing_code":"`+code+`"}`); r.code != http.StatusOK {
		t.Fatalf("fourth screen: %d %s", r.code, r.raw)
	}
	work()
	if got, _ := stripe.Subscription(ctx, sub.ID); got.Quantity != 4 {
		t.Fatalf("after a fourth screen: %d", got.Quantity)
	}
}
