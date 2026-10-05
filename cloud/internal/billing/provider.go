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
}
