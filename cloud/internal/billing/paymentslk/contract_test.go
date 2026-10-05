package paymentslk

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/billing"
)

// TestSandboxContract runs the client against payments.lk's sandbox with a
// test key (NEXIQ_TEST_PAYMENTSLK_KEY=sk_test_…): what the cloud sends must
// be what the real API accepts, and what it reads must be there. The parts
// that need a person at the hosted checkout (saving a card, paying) are the
// drill in docs/runbooks/billing.md.
func TestSandboxContract(t *testing.T) {
	key := os.Getenv("NEXIQ_TEST_PAYMENTSLK_KEY")
	if key == "" {
		t.Skip("NEXIQ_TEST_PAYMENTSLK_KEY is not set: the sandbox contract is not checked")
	}
	if !strings.HasPrefix(key, "sk_test_") {
		t.Fatal("NEXIQ_TEST_PAYMENTSLK_KEY must be a sandbox key (sk_test_…)")
	}
	c := New(key, os.Getenv("NEXIQ_TEST_PAYMENTSLK_URL"))
	ctx := context.Background()
	run := fmt.Sprintf("contract-%d", time.Now().UnixNano())

	cus, err := c.CreateCustomer(ctx, billing.Customer{OrgID: run, Name: "NEXIQ contract test", Email: run + "@example.com"})
	if err != nil || !strings.HasPrefix(cus, "cus_") {
		t.Fatalf("customer %q %v", cus, err)
	}
	price, err := c.CreatePrice(ctx, billing.PriceSpec{Key: run, ProductName: "NEXIQ contract test", UnitAmountCents: 145000, Interval: "month"})
	if err != nil || !strings.HasPrefix(price, "price_") {
		t.Fatalf("price %q %v", price, err)
	}
	started, err := c.CreateCheckout(ctx, billing.Checkout{
		OrgID: run, CustomerID: cus, PriceID: price, Quantity: 1, TrialDays: 7,
		SuccessURL: "nexiq://billing/return?checkout=done", CancelURL: "nexiq://billing/return?checkout=canceled",
	})
	if err != nil || started.SubscriptionID == "" || started.URL == "" {
		t.Fatalf("checkout %+v %v", started, err)
	}
	t.Logf("checkout to finish by hand, with test card expiry 01/39: %s", started.URL)

	sub, err := c.Subscription(ctx, started.SubscriptionID)
	if err != nil || sub.OrgID != run || sub.CustomerID != cus || sub.PriceID != price || sub.HasCard == nil {
		t.Fatalf("subscription %+v %v", sub, err)
	}
	if _, ok := billing.StatusFrom(sub.Status); ok && *sub.HasCard {
		t.Logf("status %s with a card before checkout: payments.lk lends trials without a card", sub.Status)
	}
	if u, err := c.CreatePortal(ctx, cus, "nexiq://billing/return"); err != nil || u == "" {
		t.Fatalf("portal %q %v", u, err)
	}
	if _, err := c.Invoices(ctx, cus, 5); err != nil {
		t.Fatalf("invoices %v", err)
	}
	if _, err := c.EventsSince(ctx, time.Now().Add(-time.Hour)); err != nil {
		t.Fatalf("events %v", err)
	}
	if err := c.CancelSubscription(ctx, started.SubscriptionID); err != nil {
		t.Fatalf("cancel %v", err)
	}
}
