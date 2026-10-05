package db_test

import (
	"context"
	"testing"

	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

// Stripe's ids carry over to the provider-neutral columns, its stored
// webhook events with them, and the Stripe columns stay for the previous
// release (expand only).
func TestStripeBillingCarriesOverToTheProviderColumns(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, testdb.NewEmpty(t), db.Options{Platform: true})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.MigrateUpTo(ctx, pool, 29); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `UPDATE plans SET stripe_price_id = 'price_std' WHERE id = 'standard'`)
	mustExec(t, pool, `INSERT INTO organizations (id, name, slug, plan, billing_status, stripe_customer_id,
	                                              stripe_subscription_id, stripe_item_id) VALUES
		('org_paid', 'P', 'org-paid', 'standard', 'active', 'cus_1', 'sub_1', 'si_1'),
		('org_free', 'F', 'org-free', 'standard', 'none', NULL, NULL, NULL)`)
	mustExec(t, pool, `INSERT INTO stripe_events (id, type, created, livemode, payload)
		VALUES ('evt_1', 'invoice.paid', now(), false, '{}')`)
	if err := db.Migrate(ctx, pool, quiet); err != nil {
		t.Fatal(err)
	}

	var price, pricing string
	if err := pool.QueryRow(ctx, `SELECT provider_price_id, pricing FROM plans WHERE id = 'standard'`).Scan(&price, &pricing); err != nil ||
		price != "price_std" || pricing != "per_screen" {
		t.Fatalf("plan: %q %q %v", price, pricing, err)
	}
	var provider, customer, sub, item, stripeCustomer *string
	if err := pool.QueryRow(ctx,
		`SELECT billing_provider, billing_customer_id, billing_subscription_id, billing_item_id, stripe_customer_id
		   FROM organizations WHERE id = 'org_paid'`).Scan(&provider, &customer, &sub, &item, &stripeCustomer); err != nil {
		t.Fatal(err)
	}
	if deref(provider) != "stripe" || deref(customer) != "cus_1" || deref(sub) != "sub_1" || deref(item) != "si_1" ||
		deref(stripeCustomer) != "cus_1" {
		t.Fatalf("org_paid: %v %v %v %v %v", provider, customer, sub, item, stripeCustomer)
	}
	if err := pool.QueryRow(ctx, `SELECT billing_provider FROM organizations WHERE id = 'org_free'`).Scan(&provider); err != nil ||
		provider != nil {
		t.Fatalf("org_free provider %v %v", provider, err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM billing_events WHERE provider = 'stripe' AND id = 'evt_1'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("events carried over: %d %v", n, err)
	}

	// A payments.lk plan can be self-serve, a manual one still cannot, and
	// an organization may wait for its card.
	mustExec(t, pool, `INSERT INTO plans (id, name, billing, self_serve, provider_price_id, pricing)
		VALUES ('lk-basic', 'Basic', 'paymentslk', true, 'price_lk_1', 'flat')`)
	if _, err := pool.Exec(ctx, `INSERT INTO plans (id, name, billing, self_serve) VALUES ('sales', 'S', 'manual', true)`); err == nil {
		t.Error("a self-serve manual plan was accepted")
	}
	mustExec(t, pool, `UPDATE organizations SET billing_status = 'pending' WHERE id = 'org_free'`)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
