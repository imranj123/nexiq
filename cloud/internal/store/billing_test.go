package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

func intp(n int) *int { return &n }

// An organization gets its plan's entitlements when it joins the plan, and
// keeps them when the plan is edited later: the plan is re-applied on
// purpose.
func TestEntitlementsAreCopiedFromThePlan(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	if f.org.Plan != "standard" || f.org.Entitlements.DeviceLimit == nil || *f.org.Entitlements.DeviceLimit != 50 ||
		*f.org.Entitlements.SeatLimit != 10 || *f.org.Entitlements.StorageBytes != 20<<30 {
		t.Fatalf("standard entitlements: %+v", f.org.Entitlements)
	}
	p, err := f.s.PlanByID(ctx, "standard")
	if err != nil {
		t.Fatal(err)
	}
	p.DeviceLimit = intp(5)
	p.Features = []string{"walls"}
	if _, err := f.s.UpdatePlan(ctx, *p); err != nil {
		t.Fatal(err)
	}
	o, _ := f.s.OrgByID(ctx, f.org.ID)
	if *o.Entitlements.DeviceLimit != 50 || len(o.Entitlements.Features) != 0 {
		t.Fatalf("editing the plan changed a customer: %+v", o.Entitlements)
	}
	o, err = f.s.SetOrgPlan(ctx, f.org.ID, "standard")
	if err != nil || *o.Entitlements.DeviceLimit != 5 || o.Entitlements.Features[0] != "walls" {
		t.Fatalf("re-applied: %+v %v", o, err)
	}
	o, err = f.s.SetOrgPlan(ctx, f.org.ID, "enterprise")
	if err != nil || o.Entitlements.DeviceLimit != nil || o.Entitlements.SeatLimit != nil {
		t.Fatalf("enterprise is unlimited: %+v %v", o, err)
	}
	if _, err := f.s.SetOrgPlan(ctx, f.org.ID, "nope"); !errors.Is(err, store.ErrUnknownPlan) {
		t.Fatalf("unknown plan: %v", err)
	}
	if _, err := f.s.CreateOrgWithPlan(ctx, "X", "xco", "nope"); !errors.Is(err, store.ErrUnknownPlan) {
		t.Fatalf("create on an unknown plan: %v", err)
	}

	// Archived plans cannot be joined, but those on one may stay on it.
	p, _ = f.s.PlanByID(ctx, "pro")
	now := time.Now()
	p.ArchivedAt = &now
	if _, err := f.s.UpdatePlan(ctx, *p); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.SetOrgPlan(ctx, f.other.ID, "pro"); !errors.Is(err, store.ErrUnknownPlan) {
		t.Fatalf("archived plan: %v", err)
	}
	if plans, _ := f.s.Plans(ctx, false); len(plans) != 2 {
		t.Fatalf("current plans: %d", len(plans))
	}
}

func TestPlanCRUD(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	p, err := f.s.CreatePlan(ctx, store.Plan{
		ID: "acme-2027", Name: "Acme contract", Billing: billing.Manual, Currency: "usd", Interval: "month",
		DeviceLimit: intp(400), Features: []string{"walls"},
	})
	if err != nil || p.SeatLimit != nil || p.Features[0] != "walls" {
		t.Fatalf("create: %+v %v", p, err)
	}
	if _, err := f.s.CreatePlan(ctx, *p); !errors.Is(err, store.ErrPlanExists) {
		t.Fatalf("duplicate: %v", err)
	}
	std, _ := f.s.PlanByID(ctx, "standard")
	std.ProviderPriceID = "price_std"
	if _, err := f.s.UpdatePlan(ctx, *std); err != nil {
		t.Fatal(err)
	}
	pro, _ := f.s.PlanByID(ctx, "pro")
	pro.ProviderPriceID = "price_std"
	if _, err := f.s.UpdatePlan(ctx, *pro); !errors.Is(err, store.ErrPlanPriceTaken) {
		t.Fatalf("shared price: %v", err)
	}
	if got, err := f.s.PlanByProviderPrice(ctx, billing.Stripe, "price_std"); err != nil || got.ID != "standard" {
		t.Fatalf("by price: %+v %v", got, err)
	}
	o, err := f.s.SetOrgPlan(ctx, f.org.ID, "acme-2027")
	if err != nil || *o.Entitlements.DeviceLimit != 400 {
		t.Fatalf("contract plan: %+v %v", o, err)
	}
	if n, _ := f.s.PlanOrgCount(ctx, "acme-2027"); n != 1 {
		t.Fatalf("count %d", n)
	}
}

// claimOne enrolls a screen and claims it into org by its code.
func (f *trustFixture) claimOne(t *testing.T, orgID string) error {
	t.Helper()
	d, _ := f.enroll(t)
	p, err := f.s.IssuePairing(context.Background(), d.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.s.ClaimByCode(context.Background(), orgID, "", p.Code, "")
	return err
}

func TestClaimsStopAtTheDeviceLimit(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	o := f.org
	o.Entitlements.DeviceLimit = intp(2)
	if _, err := f.s.SetEntitlements(ctx, o.ID, o.Entitlements); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := f.claimOne(t, o.ID); err != nil {
			t.Fatal(err)
		}
	}
	var l *store.LimitError
	if err := f.claimOne(t, o.ID); !errors.As(err, &l) || l.What != "screens" || l.Limit != 2 || l.Trial {
		t.Fatalf("third claim: %v", err)
	}
	if err := f.s.DeviceRoom(ctx, o.ID); !errors.As(err, &l) {
		t.Fatalf("room: %v", err)
	}
	// A screen that presents a claim intent is refused with a reason it
	// can show.
	intent, token, err := f.s.CreateClaimIntent(ctx, o.ID, "", "Lobby", "")
	if err != nil {
		t.Fatal(err)
	}
	d, _ := f.enroll(t)
	if _, reason, err := f.s.RedeemClaimIntent(ctx, d.ID, token); err != nil || reason != devicewire.RejectPlanLimit {
		t.Fatalf("redeem at the limit: %q %v", reason, err)
	}
	if got, _ := f.s.ClaimIntentByID(ctx, o.ID, intent.ID); got.Rejected != devicewire.RejectPlanLimit {
		t.Fatalf("intent %+v", got)
	}
	// Another organization is unaffected.
	if err := f.claimOne(t, f.other.ID); err != nil {
		t.Fatalf("other org: %v", err)
	}
	if n, _ := f.s.ClaimedDevices(ctx, o.ID); n != 2 {
		t.Fatalf("claimed %d", n)
	}
}

// Two claims racing for the last slot: exactly one wins.
func TestConcurrentClaimsTakeTheLastSlotOnce(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	e := f.org.Entitlements
	e.DeviceLimit = intp(1)
	if _, err := f.s.SetEntitlements(ctx, f.org.ID, e); err != nil {
		t.Fatal(err)
	}
	codes := make([]string, 6)
	for i := range codes {
		d, _ := f.enroll(t)
		p, err := f.s.IssuePairing(ctx, d.ID)
		if err != nil {
			t.Fatal(err)
		}
		codes[i] = p.Code
	}
	var wg sync.WaitGroup
	errs := make([]error, len(codes))
	for i, c := range codes {
		wg.Go(func() { _, errs[i] = f.s.ClaimByCode(ctx, f.org.ID, "", c, "") })
	}
	wg.Wait()
	won := 0
	for _, err := range errs {
		var l *store.LimitError
		switch {
		case err == nil:
			won++
		case !errors.As(err, &l):
			t.Errorf("unexpected: %v", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d claims took one slot", won)
	}
}

func TestATrialIsCappedAtTheTrialScreens(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	if n, err := f.s.TrialScreens(ctx); err != nil || n != billing.DefaultTrialScreens {
		t.Fatalf("default trial screens %d %v", n, err)
	}
	// Staff can give trials more screens.
	if err := f.s.SetSetting(ctx, store.SettingTrialScreens, 2, ""); err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(14 * 24 * time.Hour)
	o, err := f.s.CreateOrgWith(ctx, store.NewOrg{
		Name: "Trial", Slug: "trialco", Plan: "standard",
		BillingStatus: billing.StatusTrialing, TrialEndsAt: &end,
	})
	if err != nil {
		t.Fatal(err)
	}
	if l := o.EffectiveDeviceLimit(2); l == nil || *l != 2 {
		t.Fatalf("trial limit %v", l)
	}
	for range 2 {
		if err := f.claimOne(t, o.ID); err != nil {
			t.Fatal(err)
		}
	}
	var l *store.LimitError
	if err := f.claimOne(t, o.ID); !errors.As(err, &l) || !l.Trial || l.Limit != 2 {
		t.Fatalf("past the trial cap: %v", err)
	}
}

// An organization that chose a self-serve plan claims nothing until a card
// is on file: the screens are ours, lent for the trial.
func TestAPendingOrganizationNeedsACardFirst(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	o, err := f.s.CreateOrgWith(ctx, store.NewOrg{
		Name: "Pending", Slug: "pendingco", Plan: "standard", BillingStatus: billing.StatusPending,
	})
	if err != nil {
		t.Fatal(err)
	}
	if l := o.EffectiveDeviceLimit(1); l == nil || *l != 0 {
		t.Fatalf("pending limit %v", l)
	}
	var l *store.LimitError
	if err := f.claimOne(t, o.ID); !errors.As(err, &l) || !l.CardRequired {
		t.Fatalf("a claim without a card: %v", err)
	}
	if billing.Owes(billing.StatusPending) {
		t.Fatal("pending starts dunning")
	}
}

// payments.lk can report a trial before its card is saved: the
// organization stays pending until the card is there.
func TestATrialWithoutACardStaysPending(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	o, err := f.s.CreateOrgWith(ctx, store.NewOrg{
		Name: "Lanka", Slug: "lankaco", Plan: "standard", BillingStatus: billing.StatusPending,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.SetBillingCustomer(ctx, o.ID, billing.PaymentsLK, "cus_lk1"); err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(14 * 24 * time.Hour).UTC().Truncate(time.Second)
	noCard, card := false, true
	sub := &billing.Subscription{
		ID: "sub_lk1", CustomerID: "cus_lk1", Status: "trialing", PriceID: "price_lk1", Quantity: 1,
		UnitAmountCents: 450000, Interval: "month", TrialEnd: &end, HasCard: &noCard,
	}
	res, err := f.s.ApplySubscription(ctx, o.ID, billing.PaymentsLK, sub, time.Now())
	if err != nil || !res.Applied || res.Org.Billing.Status != billing.StatusPending || res.Org.Billing.PastDueSince != nil {
		t.Fatalf("without a card: %+v %v", res.Org.Billing, err)
	}
	sub.HasCard = &card
	res, err = f.s.ApplySubscription(ctx, o.ID, billing.PaymentsLK, sub, time.Now())
	b := res.Org.Billing
	if err != nil || b.Status != billing.StatusTrialing || b.Provider != billing.PaymentsLK || b.SubscriptionID != "sub_lk1" ||
		b.TrialEndsAt == nil || !b.TrialEndsAt.Equal(end) || b.MRRCents != 0 {
		t.Fatalf("with a card: %+v %v", b, err)
	}
	if got, err := f.s.OrgByBillingCustomer(ctx, billing.PaymentsLK, "cus_lk1"); err != nil || got.ID != o.ID {
		t.Fatalf("by customer: %v %v", got, err)
	}
	if _, err := f.s.OrgByBillingCustomer(ctx, billing.Stripe, "cus_lk1"); err == nil {
		t.Fatal("another provider's customer matched")
	}
}

func TestInvitationsStopAtTheSeatLimit(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	e := f.org.Entitlements
	e.SeatLimit = intp(2)
	if _, err := f.s.SetEntitlements(ctx, f.org.ID, e); err != nil {
		t.Fatal(err)
	}
	invite := func(email string) (*store.Invite, error) {
		_, inv, err := f.s.CreateInvite(ctx, store.Invite{Email: email, OrgID: f.org.ID, Role: store.RoleEditor}, time.Hour)
		return inv, err
	}
	if _, err := invite("a@acme.test"); err != nil {
		t.Fatal(err)
	}
	b, err := invite("b@acme.test")
	if err != nil {
		t.Fatal(err)
	}
	var l *store.LimitError
	if _, err := invite("c@acme.test"); !errors.As(err, &l) || l.What != "seats" {
		t.Fatalf("third seat: %v", err)
	}
	// Inviting the same address again replaces its invitation: no new seat.
	if _, err := invite("b@acme.test"); err != nil {
		t.Fatalf("re-invite: %v", err)
	}
	if n, _ := f.s.Seats(ctx, f.org.ID); n != 2 {
		t.Fatalf("seats %d", n)
	}
	// Withdrawing one frees a seat.
	if err := f.s.RevokeInvite(ctx, f.org.ID, b.ID); err == nil {
		t.Fatal("revoked a replaced invitation")
	}
	list, _ := f.s.ListInvites(ctx, f.org.ID)
	if err := f.s.RevokeInvite(ctx, f.org.ID, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := invite("c@acme.test"); err != nil {
		t.Fatalf("after a withdrawal: %v", err)
	}
}

func TestManualBillingAndStats(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	if _, err := f.s.SetOrgPlan(ctx, f.org.ID, "enterprise"); err != nil {
		t.Fatal(err)
	}
	active, mrr := billing.StatusActive, int64(150000)
	o, err := f.s.SetBilling(ctx, f.org.ID, store.BillingUpdate{Status: &active, MRRCents: &mrr})
	if err != nil || o.Billing.Status != active || o.Billing.PastDueSince != nil {
		t.Fatalf("active: %+v %v", o, err)
	}
	st, err := f.s.BillingStats(ctx)
	if err != nil || st.MRRCents != 150000 || st.Manual != 1 || st.PastDue != 0 {
		t.Fatalf("stats %+v %v", st, err)
	}
	late := billing.StatusPastDue
	o, err = f.s.SetBilling(ctx, f.org.ID, store.BillingUpdate{Status: &late})
	if err != nil || o.Billing.PastDueSince == nil || o.Dunning(time.Now()).Stage != billing.Overdue {
		t.Fatalf("past due: %+v %v", o, err)
	}
	since := time.Now().Add(-20 * 24 * time.Hour)
	o, _ = f.s.SetBilling(ctx, f.org.ID, store.BillingUpdate{PastDueSince: &since})
	if o.Dunning(time.Now()).Stage != billing.Locked {
		t.Fatalf("20 days late: %v", o.Dunning(time.Now()))
	}
	if st, _ := f.s.BillingStats(ctx); st.PastDue != 1 || st.MRRCents != 150000 {
		t.Fatalf("stats while late %+v", st)
	}
	o, _ = f.s.SetBilling(ctx, f.org.ID, store.BillingUpdate{Status: &active})
	if o.Billing.PastDueSince != nil {
		t.Fatal("paying ended dunning")
	}
}
