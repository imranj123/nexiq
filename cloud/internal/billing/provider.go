package billing

import (
	"context"
	"time"
)

// Provider is the part of a payment provider the cloud uses. The Stripe
// client implements it against the real API (or stripe-mock), paymentslk's
// client against payments.lk, and billingtest.Fake in memory for tests.
type Provider interface {
	// Name is the provider's billing kind (Stripe, PaymentsLK).
	Name() string
	// CreateCustomer makes a customer for an organization. The same
	// idempotency key returns the same customer.
	CreateCustomer(ctx context.Context, c Customer) (string, error)
	// CreateCheckout starts a checkout for a subscription: where to send
	// the browser, and the subscription when the provider makes it now.
	CreateCheckout(ctx context.Context, c Checkout) (*CheckoutStarted, error)
	// CreatePortal opens the Customer Portal for a customer.
	CreatePortal(ctx context.Context, customerID, returnURL string) (string, error)
	// Subscription fetches a subscription as it is now.
	Subscription(ctx context.Context, id string) (*Subscription, error)
	// CheckoutSubscription returns the subscription a completed checkout
	// created, and the organization it was for. A provider whose checkout
	// is the subscription itself returns sessionID.
	CheckoutSubscription(ctx context.Context, sessionID string) (subscriptionID, orgID string, err error)
	// SetQuantity sets a subscription item's quantity, with prorations
	// (per-screen plans).
	SetQuantity(ctx context.Context, itemID string, quantity int) error
	// CancelSubscription ends a subscription when its paid period does:
	// nothing more is charged, and nothing is refunded.
	CancelSubscription(ctx context.Context, id string) error

	// VerifyWebhook checks a webhook's signature header over its raw body
	// with the endpoint's secret, at now; ErrBadSignature when it fails.
	VerifyWebhook(payload []byte, header, secret string, now time.Time) error
	// ParseEvent reads a verified webhook body.
	ParseEvent(payload []byte) (*Event, error)
}

// Customer is a new customer at the provider.
type Customer struct {
	OrgID, Name, Email string
}

// Checkout describes a subscription checkout.
type Checkout struct {
	OrgID      string
	CustomerID string
	PriceID    string
	Quantity   int
	// TrialEnd carries a trial that is still running into the
	// subscription; nil starts billing at once.
	TrialEnd *time.Time
	// TrialDays starts a trial with the card collected now (payments.lk);
	// 0 is none.
	TrialDays  int
	SuccessURL string
	CancelURL  string
	// Tax turns on Stripe Tax and tax-id collection.
	Tax bool
}

// CheckoutStarted is a checkout to send the customer to.
type CheckoutStarted struct {
	URL string
	// SubscriptionID is set by providers whose checkout is the
	// subscription itself (payments.lk); "" for Stripe, whose
	// subscription exists once the checkout completes.
	SubscriptionID string
}

// Subscription is what the cloud needs of a provider's subscription.
type Subscription struct {
	ID         string
	CustomerID string
	// OrgID is from the subscription's metadata or reference.
	OrgID  string
	Status string
	// The one item: the plan's price.
	ItemID            string
	PriceID           string
	Quantity          int
	UnitAmountCents   int64
	Interval          string
	TrialEnd          *time.Time
	CurrentPeriodEnd  *time.Time
	CancelAtPeriodEnd bool
	// HasCard says whether renewals have a card to charge, when the
	// provider says (payments.lk); nil when it doesn't (Stripe, whose
	// checkout always takes one).
	HasCard *bool
}

// The optional parts of a provider, checked with a type assertion: what
// the platform console and the app use beyond subscribing.

// PriceMaker makes the provider's price for a plan.
type PriceMaker interface {
	CreatePrice(ctx context.Context, p PriceSpec) (string, error)
}

// PriceSpec is a plan's price.
type PriceSpec struct {
	// Key makes a repeat of the same request return the same price.
	Key             string
	ProductName     string
	UnitAmountCents int64
	// Interval is "month" or "year".
	Interval string
}

// PlanChanger moves a subscription to another price from its next period.
type PlanChanger interface {
	ChangePrice(ctx context.Context, subscriptionID, priceID string) error
}

// InvoiceLister lists a customer's invoices, newest first.
type InvoiceLister interface {
	Invoices(ctx context.Context, customerID string, limit int) ([]Invoice, error)
}

// Invoice is what the consoles and the app show of an invoice.
type Invoice struct {
	ID          string
	Number      string
	Status      string
	TotalCents  int64
	Currency    string
	PeriodStart *time.Time
	PeriodEnd   *time.Time
	CreatedAt   time.Time
	// URL is the provider's page for it: to read, download or pay.
	URL string
}

// EventLister reads the provider's own log of events, for webhooks that
// never arrived.
type EventLister interface {
	// EventsSince returns the events created at or after since, oldest
	// first, each as the raw body its webhook would carry.
	EventsSince(ctx context.Context, since time.Time) ([][]byte, error)
}

// Refusal is an error from a provider that turned the request down (a field
// it won't take), as opposed to failing. Refusal says what, or "" if not.
type Refusal interface {
	error
	Refusal() string
}
