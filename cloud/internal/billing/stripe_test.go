package billing_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/billing"
)

func TestVerifySignature(t *testing.T) {
	payload := []byte(`{"id":"evt_1","object":"event"}`)
	now := time.Unix(1_800_000_000, 0)
	good := billing.SignatureHeader(payload, "whsec_a", now)
	if err := billing.VerifySignature(payload, good, "whsec_a", now.Add(time.Minute)); err != nil {
		t.Fatalf("good: %v", err)
	}
	// Rolling the secret: Stripe signs with both, one v1 each.
	both := good + ",v1=" + strings.Repeat("ab", 32)
	if err := billing.VerifySignature(payload, both, "whsec_a", now); err != nil {
		t.Fatalf("two signatures: %v", err)
	}
	for name, c := range map[string]struct {
		payload []byte
		header  string
		secret  string
		at      time.Time
	}{
		"tampered":        {[]byte(`{"id":"evt_2","object":"event"}`), good, "whsec_a", now},
		"wrong secret":    {payload, good, "whsec_b", now},
		"replayed":        {payload, good, "whsec_a", now.Add(10 * time.Minute)},
		"from the future": {payload, good, "whsec_a", now.Add(-10 * time.Minute)},
		"no secret":       {payload, good, "", now},
		"garbage":         {payload, "t=x,v1=zz", "whsec_a", now},
		"no v1":           {payload, "t=1800000000", "whsec_a", now},
	} {
		if err := billing.VerifySignature(c.payload, c.header, c.secret, c.at); !errors.Is(err, billing.ErrBadSignature) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParseEventAndItsSubscription(t *testing.T) {
	for _, c := range []struct {
		object   string
		want     string
		checkout bool
	}{
		{`{"id":"sub_1","object":"subscription"}`, "sub_1", false},
		{`{"id":"cs_1","object":"checkout.session","subscription":"sub_9"}`, "cs_1", true},
		{`{"id":"in_1","object":"invoice","subscription":"sub_2"}`, "sub_2", false},
		{`{"id":"in_1","object":"invoice","parent":{"subscription_details":{"subscription":"sub_3"}}}`, "sub_3", false},
		{`{"id":"in_1","object":"invoice","subscription":{"id":"sub_4"}}`, "sub_4", false},
		{`{"id":"cus_1","object":"customer"}`, "", false},
	} {
		e, err := billing.ParseEvent([]byte(`{"id":"evt_1","object":"event","type":"x","created":1800000000,"data":{"object":` + c.object + `}}`))
		if err != nil {
			t.Fatal(err)
		}
		if id, co := e.SubscriptionOf(); id != c.want || co != c.checkout {
			t.Errorf("%s: %q %v", c.object, id, co)
		}
	}
	if _, err := billing.ParseEvent([]byte(`{"id":"x","object":"customer"}`)); err == nil {
		t.Error("parsed a customer as an event")
	}
}

// Both shapes of a subscription: the billing period on the subscription
// (before 2025-03-31) or on its item (since).
func TestParseSubscription(t *testing.T) {
	old := `{"id":"sub_1","customer":"cus_1","status":"past_due","metadata":{"org_id":"org_1"},
		"current_period_end":1800000000,"trial_end":null,"cancel_at_period_end":true,
		"items":{"data":[{"id":"si_1","quantity":3,"price":{"id":"price_1","unit_amount":2000,"recurring":{"interval":"month"}}}]}}`
	s, err := billing.ParseSubscription([]byte(old))
	if err != nil {
		t.Fatal(err)
	}
	if s.CustomerID != "cus_1" || s.OrgID != "org_1" || s.ItemID != "si_1" || s.Quantity != 3 || s.UnitAmountCents != 2000 ||
		s.Interval != "month" || !s.CancelAtPeriodEnd || s.CurrentPeriodEnd.Unix() != 1800000000 || s.TrialEnd != nil {
		t.Fatalf("old shape: %+v", s)
	}
	basil := `{"id":"sub_1","customer":{"id":"cus_2"},"status":"trialing","trial_end":1800000500,
		"items":{"data":[{"id":"si_1","quantity":1,"current_period_end":1800000900,"price":{"id":"price_2","unit_amount":24000,"recurring":{"interval":"year"}}}]}}`
	s, err = billing.ParseSubscription([]byte(basil))
	if err != nil {
		t.Fatal(err)
	}
	if s.CustomerID != "cus_2" || s.CurrentPeriodEnd.Unix() != 1800000900 || s.TrialEnd.Unix() != 1800000500 || s.Interval != "year" {
		t.Fatalf("basil shape: %+v", s)
	}
}

// The real client against stripe-mock, which checks every request against
// Stripe's OpenAPI description. It runs where NEXIQ_TEST_STRIPE_URL names
// one (CI, and `docker compose up stripe-mock`: http://localhost:12111).
func TestClientAgainstStripeMock(t *testing.T) {
	base := os.Getenv("NEXIQ_TEST_STRIPE_URL")
	if base == "" {
		t.Skip("NEXIQ_TEST_STRIPE_URL is not set (docker compose up -d stripe-mock)")
	}
	ctx := context.Background()
	c := billing.NewClient("sk_test_123", base)
	cus, err := c.CreateCustomer(ctx, billing.Customer{OrgID: "org_1", Name: "Acme", Email: "owner@acme.test"})
	if err != nil || !strings.HasPrefix(cus, "cus_") {
		t.Fatalf("customer: %q %v", cus, err)
	}
	trial := time.Now().Add(10 * 24 * time.Hour)
	u, err := c.CreateCheckout(ctx, billing.Checkout{
		OrgID: "org_1", CustomerID: cus, PriceID: "price_123", Quantity: 3, TrialEnd: &trial,
		SuccessURL: "https://acme.nexiq.test/billing?checkout=success", CancelURL: "https://acme.nexiq.test/billing", Tax: true,
	})
	if err != nil || u.URL == "" {
		t.Fatalf("checkout: %+v %v", u, err)
	}
	if p, err := c.CreatePortal(ctx, cus, "https://acme.nexiq.test/billing"); err != nil || p == "" {
		t.Fatalf("portal: %q %v", p, err)
	}
	sub, err := c.Subscription(ctx, "sub_123")
	if err != nil || sub.ID == "" || sub.ItemID == "" {
		t.Fatalf("subscription: %+v %v", sub, err)
	}
	if _, _, err := c.CheckoutSubscription(ctx, "cs_123"); err != nil {
		t.Fatalf("checkout session: %v", err)
	}
	if err := c.SetQuantity(ctx, sub.ItemID, 3); err != nil {
		t.Fatalf("quantity: %v", err)
	}
	if err := c.CancelSubscription(ctx, sub.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}
}
