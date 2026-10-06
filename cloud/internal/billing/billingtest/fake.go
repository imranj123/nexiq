// Package billingtest is an in-memory payment provider for tests: it
// remembers the customers, checkouts and subscriptions the cloud makes, lets
// a test play the customer (complete a checkout, fail a payment) and
// produces the signed webhooks the provider would send. It plays Stripe, or
// payments.lk with Kind set to billing.PaymentsLK.
package billingtest

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/billing/paymentslk"
)

// Secret signs the fake's webhooks.
const Secret = "whsec_test_fake" //nolint:gosec // G101: the fake's own test secret, not a credential

// Fake implements billing.Provider.
type Fake struct {
	mu        sync.Mutex
	n         int
	customers map[string]billing.Customer // by id
	byKey     map[string]string           // idempotency: org → customer
	checkouts map[string]*Checkout
	last      string
	subs      map[string]*billing.Subscription
	// Prices maps price ids to their unit amount and interval.
	Prices map[string]Price
	// Quantities records every SetQuantity, in order.
	Quantities []QuantityChange
	// Cancelled records every CancelSubscription, in order.
	Cancelled []string
	// Fail makes the next calls fail with this error, for retry tests.
	Fail error
	// Kind is the provider it plays (billing.Stripe when empty).
	Kind string
	// MadePrices records every CreatePrice, in order.
	MadePrices []billing.PriceSpec
	// PriceChanges records every ChangePrice as "sub→price".
	PriceChanges []string
	// InvoiceList is what Invoices answers, by customer.
	InvoiceList map[string][]billing.Invoice
	// Log is every event it produced, oldest first (EventsSince).
	Log []LoggedEvent
}

// LoggedEvent is an event the fake produced.
type LoggedEvent struct {
	At   time.Time
	Body []byte
}

func (f *Fake) lk() bool { return f.Kind == billing.PaymentsLK }

// Price is a fake Stripe price.
type Price struct {
	UnitAmountCents int64
	Interval        string
}

// Checkout is a Checkout Session the cloud created.
type Checkout struct {
	ID     string
	Params billing.Checkout
	// Subscription is set once the customer completed it.
	Subscription string
}

// QuantityChange is one SetQuantity call.
type QuantityChange struct {
	ItemID   string
	Quantity int
}

// New returns an empty fake.
func New() *Fake {
	return &Fake{
		customers: map[string]billing.Customer{}, byKey: map[string]string{},
		checkouts: map[string]*Checkout{}, subs: map[string]*billing.Subscription{},
		Prices: map[string]Price{},
	}
}

var _ billing.Provider = (*Fake)(nil)

// VerifyWebhook implements billing.Provider, as Stripe signs.
func (f *Fake) VerifyWebhook(payload []byte, header, secret string, now time.Time) error {
	return billing.VerifySignature(payload, header, secret, now)
}

// ParseEvent implements billing.Provider, as the provider's events read.
func (f *Fake) ParseEvent(payload []byte) (*billing.Event, error) {
	if f.lk() {
		return paymentslk.ParseEvent(payload)
	}
	return billing.ParseEvent(payload)
}

// CreatePrice implements billing.PriceMaker.
func (f *Fake) CreatePrice(_ context.Context, p billing.PriceSpec) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failing(); err != nil {
		return "", err
	}
	id := f.id("price")
	f.Prices[id] = Price{UnitAmountCents: p.UnitAmountCents, Interval: p.Interval}
	f.MadePrices = append(f.MadePrices, p)
	return id, nil
}

// ChangePrice implements billing.PlanChanger.
func (f *Fake) ChangePrice(_ context.Context, subID, priceID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failing(); err != nil {
		return err
	}
	s, ok := f.subs[subID]
	if !ok {
		return billing.ErrNotFound
	}
	s.PriceID = priceID
	if p, ok := f.Prices[priceID]; ok {
		s.UnitAmountCents, s.Interval = p.UnitAmountCents, p.Interval
	}
	f.PriceChanges = append(f.PriceChanges, subID+"→"+priceID)
	return nil
}

// Invoices implements billing.InvoiceLister.
func (f *Fake) Invoices(_ context.Context, customerID string, limit int) ([]billing.Invoice, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failing(); err != nil {
		return nil, err
	}
	list := f.InvoiceList[customerID]
	return list[:min(len(list), limit)], nil
}

// EventsSince implements billing.EventLister.
func (f *Fake) EventsSince(_ context.Context, since time.Time) ([][]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out [][]byte
	for _, e := range f.Log {
		if !e.At.Before(since) {
			out = append(out, e.Body)
		}
	}
	return out, nil
}

// Name implements billing.Provider.
func (f *Fake) Name() string {
	if f.Kind == "" {
		return billing.Stripe
	}
	return f.Kind
}

func (f *Fake) id(prefix string) string {
	f.n++
	return fmt.Sprintf("%s_fake%d", prefix, f.n)
}

func (f *Fake) failing() error {
	err := f.Fail
	f.Fail = nil
	return err
}

// CreateCustomer implements billing.Provider.
func (f *Fake) CreateCustomer(_ context.Context, c billing.Customer) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failing(); err != nil {
		return "", err
	}
	if id, ok := f.byKey[c.OrgID]; ok {
		return id, nil
	}
	id := f.id("cus")
	f.customers[id] = c
	f.byKey[c.OrgID] = id
	return id, nil
}

// CreateCheckout implements billing.Provider.
func (f *Fake) CreateCheckout(_ context.Context, c billing.Checkout) (*billing.CheckoutStarted, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failing(); err != nil {
		return nil, err
	}
	if _, ok := f.customers[c.CustomerID]; !ok {
		return nil, fmt.Errorf("fake: no customer %s", c.CustomerID)
	}
	id := f.id("cs")
	co := &Checkout{ID: id, Params: c}
	f.checkouts[id] = co
	f.last = id
	started := &billing.CheckoutStarted{URL: "https://checkout." + f.Name() + ".test/" + id}
	if f.lk() {
		// payments.lk's checkout is the subscription: incomplete, no card.
		noCard := false
		price := f.Prices[c.PriceID]
		s := &billing.Subscription{
			ID: f.id("sub"), CustomerID: c.CustomerID, OrgID: c.OrgID, Status: "incomplete",
			PriceID: c.PriceID, Quantity: max(1, c.Quantity), UnitAmountCents: price.UnitAmountCents,
			Interval: orMonth(price.Interval), HasCard: &noCard,
		}
		if c.TrialDays > 0 {
			// As the sandbox does: a trial starts at once, with nothing to
			// pay, so no checkout; the card is added in the portal.
			s.Status = "trialing"
			t := time.Now().Add(time.Duration(c.TrialDays) * 24 * time.Hour).UTC().Truncate(time.Second)
			s.TrialEnd = &t
			started.URL = "https://billing." + f.Name() + ".test/" + c.CustomerID + "?return=" + c.SuccessURL
		}
		f.subs[s.ID] = s
		co.Subscription, started.SubscriptionID = s.ID, s.ID
	}
	return started, nil
}

// CreatePortal implements billing.Provider.
func (f *Fake) CreatePortal(_ context.Context, customerID, returnURL string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.customers[customerID]; !ok {
		return "", fmt.Errorf("fake: no customer %s", customerID)
	}
	return "https://billing." + f.Name() + ".test/" + customerID + "?return=" + returnURL, nil
}

// Subscription implements billing.Provider.
func (f *Fake) Subscription(_ context.Context, id string) (*billing.Subscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failing(); err != nil {
		return nil, err
	}
	s, ok := f.subs[id]
	if !ok {
		return nil, billing.ErrNotFound
	}
	c := *s
	return &c, nil
}

// CheckoutSubscription implements billing.Provider.
func (f *Fake) CheckoutSubscription(_ context.Context, sessionID string) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.checkouts[sessionID]
	if !ok {
		return "", "", billing.ErrNotFound
	}
	return c.Subscription, c.Params.OrgID, nil
}

// SetQuantity implements billing.Provider.
func (f *Fake) SetQuantity(_ context.Context, itemID string, quantity int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failing(); err != nil {
		return err
	}
	for _, s := range f.subs {
		if s.ItemID == itemID {
			s.Quantity = quantity
			f.Quantities = append(f.Quantities, QuantityChange{ItemID: itemID, Quantity: quantity})
			return nil
		}
	}
	return billing.ErrNotFound
}

// CancelSubscription implements billing.Provider: the subscription ends
// with its period.
func (f *Fake) CancelSubscription(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failing(); err != nil {
		return err
	}
	sub, ok := f.subs[id]
	if !ok {
		return billing.ErrNotFound
	}
	sub.CancelAtPeriodEnd = true
	f.Cancelled = append(f.Cancelled, id)
	return nil
}

// ── Playing the customer ─────────────────────────────────────────────

// LastCheckout is the most recent Checkout Session.
func (f *Fake) LastCheckout() *Checkout {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.checkouts[f.last]
}

// CompleteCheckout pays a Checkout Session: it creates the subscription
// (trialing when the checkout carried a trial) and returns the
// checkout.session.completed event.
func (f *Fake) CompleteCheckout(sessionID string) (*billing.Subscription, []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.checkouts[sessionID]
	price := f.Prices[c.Params.PriceID]
	price.Interval = orMonth(price.Interval)
	s := &billing.Subscription{
		ID: f.id("sub"), CustomerID: c.Params.CustomerID, OrgID: c.Params.OrgID, Status: "active",
		ItemID: f.id("si"), PriceID: c.Params.PriceID, Quantity: max(1, c.Params.Quantity),
		UnitAmountCents: price.UnitAmountCents, Interval: price.Interval,
	}
	if f.lk() {
		// The subscription made at checkout gets its card.
		s = f.subs[c.Subscription]
		s.Status = "active"
		card := true
		s.HasCard = &card
	}
	end := time.Now().Add(30 * 24 * time.Hour).UTC().Truncate(time.Second)
	s.CurrentPeriodEnd = &end
	if c.Params.TrialEnd != nil {
		s.Status = "trialing"
		t := c.Params.TrialEnd.UTC().Truncate(time.Second)
		s.TrialEnd = &t
	}
	if c.Params.TrialDays > 0 {
		s.Status = "trialing"
		t := time.Now().Add(time.Duration(c.Params.TrialDays) * 24 * time.Hour).UTC().Truncate(time.Second)
		s.TrialEnd = &t
	}
	f.subs[s.ID] = s
	c.Subscription = s.ID
	cp := *s
	if f.lk() {
		return &cp, f.event("customer.subscription.updated", f.subscriptionJSON(s))
	}
	return &cp, f.event("checkout.session.completed", map[string]any{
		"id": c.ID, "object": "checkout.session", "customer": s.CustomerID, "subscription": s.ID,
		"client_reference_id": c.Params.OrgID,
	})
}

func orMonth(interval string) string {
	if interval == "" {
		return "month"
	}
	return interval
}

// Update changes a subscription, as Stripe would after a payment, a
// cancellation or a plan change in the portal, and returns the
// customer.subscription.updated event carrying its state now.
func (f *Fake) Update(subID string, change func(*billing.Subscription)) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.subs[subID]
	change(s)
	if p, ok := f.Prices[s.PriceID]; ok {
		s.UnitAmountCents, s.Interval = p.UnitAmountCents, p.Interval
	}
	return f.event("customer.subscription.updated", f.subscriptionJSON(s))
}

// InvoiceEvent is an invoice event (invoice.paid, invoice.payment_failed)
// for a subscription, in the 2025-03-31 shape.
func (f *Fake) InvoiceEvent(typ, subID string) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.lk() {
		return f.event(typ, map[string]any{"id": f.id("in"), "object": "invoice", "subscriptionId": subID})
	}
	return f.event(typ, map[string]any{
		"id": f.id("in"), "object": "invoice",
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": subID}},
	})
}

// SubscriptionEvent is an event carrying the subscription as it is now.
func (f *Fake) SubscriptionEvent(typ, subID string) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.event(typ, f.subscriptionJSON(f.subs[subID]))
}

func (f *Fake) subscriptionJSON(s *billing.Subscription) map[string]any {
	if f.lk() {
		iso := func(t *time.Time) any {
			if t == nil {
				return nil
			}
			return t.UTC().Format(time.RFC3339)
		}
		var card any
		if s.HasCard != nil && *s.HasCard {
			card = "card_" + s.ID
		}
		return map[string]any{
			"object": "subscription", "id": s.ID, "status": s.Status, "customerId": s.CustomerID, "reference": s.OrgID,
			"quantity": s.Quantity, "cancelAtPeriodEnd": s.CancelAtPeriodEnd, "trialEnd": iso(s.TrialEnd),
			"currentPeriodEnd": iso(s.CurrentPeriodEnd), "cardId": card,
			"price": map[string]any{"id": s.PriceID, "unitAmountCents": s.UnitAmountCents, "interval": s.Interval, "intervalCount": 1},
		}
	}
	unix := func(t *time.Time) any {
		if t == nil {
			return nil
		}
		return t.Unix()
	}
	return map[string]any{
		"id": s.ID, "object": "subscription", "customer": s.CustomerID, "status": s.Status,
		"metadata": map[string]string{"org_id": s.OrgID}, "trial_end": unix(s.TrialEnd),
		"cancel_at_period_end": s.CancelAtPeriodEnd,
		"items": map[string]any{"data": []any{map[string]any{
			"id": s.ItemID, "quantity": s.Quantity, "current_period_end": unix(s.CurrentPeriodEnd),
			"price": map[string]any{
				"id": s.PriceID, "unit_amount": s.UnitAmountCents,
				"recurring": map[string]any{"interval": s.Interval},
			},
		}}},
	}
}

func (f *Fake) event(typ string, object any) []byte {
	now := time.Now()
	body := map[string]any{
		"id": f.id("evt"), "object": "event", "type": typ, "created": now.Unix(), "livemode": false,
		"data": map[string]any{"object": object},
	}
	if f.lk() {
		body = map[string]any{
			"id": f.id("evt"), "object": "event", "type": typ, "mode": "test",
			"created": now.UTC().Format(time.RFC3339Nano), "data": object,
		}
	}
	b, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	f.Log = append(f.Log, LoggedEvent{At: now, Body: b})
	return b
}

// Signed is the signature header for an event payload: Stripe-Signature
// and Payments-Signature are made alike.
func Signed(payload []byte) string {
	return billing.SignatureHeader(payload, Secret, time.Now())
}
