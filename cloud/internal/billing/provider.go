package billing

import (
	"context"
	"time"
)

// Provider is the part of Stripe the cloud uses. The Stripe client
// implements it against the real API (or stripe-mock); billingtest.Fake
// implements it in memory for tests.
type Provider interface {
	// CreateCustomer makes a customer for an organization. The same
	// idempotency key returns the same customer.
	CreateCustomer(ctx context.Context, c Customer) (string, error)
	// CreateCheckout starts a Checkout Session for a subscription and
	// returns where to send the browser.
	CreateCheckout(ctx context.Context, c Checkout) (string, error)
	// CreatePortal opens the Customer Portal for a customer.
	CreatePortal(ctx context.Context, customerID, returnURL string) (string, error)
	// Subscription fetches a subscription as it is now.
	Subscription(ctx context.Context, id string) (*Subscription, error)
	// CheckoutSubscription returns the subscription a completed Checkout
	// Session created, and the organization it was for.
	CheckoutSubscription(ctx context.Context, sessionID string) (subscriptionID, orgID string, err error)
	// SetQuantity sets a subscription item's quantity, with prorations.
	SetQuantity(ctx context.Context, itemID string, quantity int) error
	// CancelSubscription ends a subscription when its paid period does:
	// nothing more is charged, and nothing is refunded.
	CancelSubscription(ctx context.Context, id string) error
}

// Customer is a new Stripe customer.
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
	TrialEnd   *time.Time
	SuccessURL string
	CancelURL  string
	// Tax turns on Stripe Tax and tax-id collection.
	Tax bool
}

// Subscription is what the cloud needs of a Stripe subscription.
type Subscription struct {
	ID         string
	CustomerID string
	// OrgID is from the subscription's metadata.
	OrgID  string
	Status string
	// The one item: the per-screen price.
	ItemID            string
	PriceID           string
	Quantity          int
	UnitAmountCents   int64
	Interval          string
	TrialEnd          *time.Time
	CurrentPeriodEnd  *time.Time
	CancelAtPeriodEnd bool
}
