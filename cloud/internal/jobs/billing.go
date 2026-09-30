package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/store"
)

const queueBilling = "billing"

// Billing timing.
const (
	// billingReconcileEvery is how often quantities and trials are checked
	// for anything the event-driven path missed.
	billingReconcileEvery = 15 * time.Minute
	// syncDelay lets a burst of claims settle into one quantity change.
	syncDelay = 10 * time.Second
	// StripeEventRetention is how long processed webhook events are kept.
	StripeEventRetention = 90 * 24 * time.Hour
	// SignupRetention is how long an expired, unverified signup is kept.
	SignupRetention = 7 * 24 * time.Hour
)

// StripeEventArgs processes one stored webhook event.
type StripeEventArgs struct {
	EventID string `json:"event_id"`
}

// Kind implements river.JobArgs.
func (StripeEventArgs) Kind() string { return "stripe_event" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (StripeEventArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: queueBilling, MaxAttempts: 20}
}

// BillingSyncArgs brings an organization's subscription quantity in line
// with its screens.
type BillingSyncArgs struct {
	OrgID string `json:"org_id"`
}

// Kind implements river.JobArgs.
func (BillingSyncArgs) Kind() string { return "billing_sync" }

// InsertOpts implements river.JobArgsWithInsertOpts: one waiting sync per
// organization, a few seconds out, so a burst of claims is one change.
func (BillingSyncArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue: queueBilling, MaxAttempts: 10, ScheduledAt: time.Now().Add(syncDelay),
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateScheduled,
		}},
	}
}

// BillingReconcileArgs is the periodic billing check.
type BillingReconcileArgs struct{}

// Kind implements river.JobArgs.
func (BillingReconcileArgs) Kind() string { return "billing_reconcile" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (BillingReconcileArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: queueBilling}
}

// SyncBilling schedules a quantity sync for an organization.
func (q *Queue) SyncBilling(ctx context.Context, orgID string) error {
	_, err := q.client.Insert(ctx, BillingSyncArgs{OrgID: orgID}, nil)
	return err
}

// StripeEvent schedules processing a stored webhook event, in tx's
// transaction: the event and its job commit together.
func (q *Queue) StripeEvent(ctx context.Context, tx *store.Store, eventID string) error {
	return q.insert(ctx, tx, StripeEventArgs{EventID: eventID})
}

// Billing does billing's background work against Stripe.
type Billing struct {
	Store  *store.Store
	Stripe billing.Provider
	Log    *slog.Logger
	// Now is the clock, for tests; nil is time.Now.
	Now func() time.Time
}

func (b *Billing) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

// errNoStripe: Stripe is not configured, so nothing can be fetched.
var errNoStripe = errors.New("jobs: Stripe is not configured")

// ProcessEvent applies one webhook event. The payload is only a hint: the
// subscription it names is fetched from Stripe and applied as it is now, so
// duplicates and events arriving out of order change nothing.
func (b *Billing) ProcessEvent(ctx context.Context, eventID string) error {
	stored, err := b.Store.StripeEventByID(ctx, eventID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if stored.ProcessedAt != nil {
		return nil
	}
	e, err := billing.ParseEvent(stored.Payload)
	if err != nil {
		return b.Store.FinishStripeEvent(ctx, eventID, err.Error())
	}
	id, checkout := e.SubscriptionOf()
	if id == "" {
		return b.Store.FinishStripeEvent(ctx, eventID, "")
	}
	if b.Stripe == nil {
		return errNoStripe
	}
	var linkOrg string
	if checkout {
		if id, linkOrg, err = b.Stripe.CheckoutSubscription(ctx, id); err != nil {
			return fmt.Errorf("checkout session: %w", err)
		}
		if id == "" {
			// A checkout without a subscription (none should exist).
			return b.Store.FinishStripeEvent(ctx, eventID, "")
		}
	}
	problem, err := b.syncSubscription(ctx, id, linkOrg)
	if err != nil {
		return err
	}
	if problem != "" {
		b.Log.WarnContext(ctx, "stripe event not applied", "event_id", eventID, "type", e.Type, "problem", problem)
	}
	return b.Store.FinishStripeEvent(ctx, eventID, problem)
}

// syncSubscription fetches a subscription and applies it to the
// organization whose customer it belongs to. linkOrg, from a checkout,
// names the organization it is expected to be. A non-empty problem is a
// reason it was not applied that retrying cannot fix.
func (b *Billing) syncSubscription(ctx context.Context, subID, linkOrg string) (string, error) {
	sub, err := b.Stripe.Subscription(ctx, subID)
	if errors.Is(err, billing.ErrNotFound) {
		return "subscription " + subID + " does not exist", nil
	}
	if err != nil {
		return "", fmt.Errorf("fetch subscription: %w", err)
	}
	org, err := b.Store.OrgByStripeCustomer(ctx, sub.CustomerID)
	if errors.Is(err, store.ErrNotFound) {
		return "no organization is Stripe customer " + sub.CustomerID, nil
	}
	if err != nil {
		return "", err
	}
	// The customer is the authority; metadata that disagrees is a bug or
	// tampering, and the subscription is not applied.
	for _, claimed := range []string{linkOrg, sub.OrgID} {
		if claimed != "" && claimed != org.ID {
			return fmt.Sprintf("subscription %s names organization %s but belongs to %s", subID, claimed, org.ID), nil
		}
	}
	res, err := b.Store.ApplySubscription(ctx, org.ID, sub, b.now())
	if err != nil {
		return "", err
	}
	if res.Applied {
		details := map[string]any{"subscription": sub.ID, "status": res.Org.Billing.Status, "quantity": sub.Quantity}
		if res.PlanChanged {
			details["plan"] = res.Org.Plan
		}
		if err := b.Store.Audit(ctx, store.AuditEntry{
			OrgID: org.ID, ActorType: store.ActorSystem, Action: "billing.synced",
			TargetType: "org", TargetID: org.ID, Details: details,
		}); err != nil {
			return "", err
		}
	}
	return "", nil
}

// SyncQuantity bills an organization for the screens it has: at least one,
// since a subscription's quantity cannot be zero.
func (b *Billing) SyncQuantity(ctx context.Context, orgID string) error {
	if b.Stripe == nil {
		return nil
	}
	// Screens claimed while this runs are counted on the next pass.
	for range 3 {
		org, err := b.Store.OrgByID(ctx, orgID)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		item := org.Billing.StripeItemID
		if item == "" || org.Billing.Status == billing.StatusCanceled || org.Billing.Status == billing.StatusNone {
			return nil
		}
		if org.DeletedAt != nil {
			// Closed (its last member deleted their account): nothing more is
			// charged. Stripe's webhook records the cancellation.
			if err := b.Stripe.CancelSubscription(ctx, org.Billing.StripeSubscriptionID); err != nil && !errors.Is(err, billing.ErrNotFound) {
				return fmt.Errorf("cancel subscription: %w", err)
			}
			return nil
		}
		n, err := b.Store.ClaimedDevices(ctx, orgID)
		if err != nil {
			return err
		}
		want := max(1, n)
		if org.Billing.BilledQuantity != nil && *org.Billing.BilledQuantity == want {
			return nil
		}
		if err := b.Stripe.SetQuantity(ctx, item, want); err != nil {
			return fmt.Errorf("set quantity: %w", err)
		}
		if _, err := b.syncSubscription(ctx, org.Billing.StripeSubscriptionID, ""); err != nil {
			return err
		}
	}
	return nil
}

// Reconcile catches up on what events may have missed: trials that ended
// without a subscription start dunning, and subscriptions billing the wrong
// number of screens get a sync. It also purges old events and signups.
func (b *Billing) Reconcile(ctx context.Context, q interface {
	SyncBilling(context.Context, string) error
},
) error {
	now := b.now()
	expired, err := b.Store.ExpireTrials(ctx, now)
	if err != nil {
		return fmt.Errorf("expire trials: %w", err)
	}
	for _, id := range expired {
		if err := b.Store.Audit(ctx, store.AuditEntry{
			OrgID: id, ActorType: store.ActorSystem, Action: "billing.trial_ended", TargetType: "org", TargetID: id,
		}); err != nil {
			return err
		}
	}
	drift, err := b.Store.QuantityDrift(ctx)
	if err != nil {
		return fmt.Errorf("quantity drift: %w", err)
	}
	for _, id := range drift {
		if err := q.SyncBilling(ctx, id); err != nil {
			return err
		}
	}
	events, err := b.Store.PurgeStripeEvents(ctx, now.Add(-StripeEventRetention))
	if err != nil {
		return fmt.Errorf("purge stripe events: %w", err)
	}
	signups, err := b.Store.PurgeSignups(ctx, now.Add(-SignupRetention))
	if err != nil {
		return fmt.Errorf("purge signups: %w", err)
	}
	b.Log.InfoContext(ctx, "billing reconciled", "trials_ended", len(expired), "quantity_syncs", len(drift),
		"stripe_events_purged", events, "signups_purged", signups)
	return nil
}

// StripeEvent works StripeEventArgs.
type StripeEvent struct {
	river.WorkerDefaults[StripeEventArgs]
	Billing *Billing
}

// Work implements river.Worker.
func (w *StripeEvent) Work(ctx context.Context, job *river.Job[StripeEventArgs]) error {
	return w.Billing.ProcessEvent(ctx, job.Args.EventID)
}

// BillingSync works BillingSyncArgs.
type BillingSync struct {
	river.WorkerDefaults[BillingSyncArgs]
	Billing *Billing
}

// Work implements river.Worker.
func (w *BillingSync) Work(ctx context.Context, job *river.Job[BillingSyncArgs]) error {
	return w.Billing.SyncQuantity(ctx, job.Args.OrgID)
}

// BillingReconcile works BillingReconcileArgs.
type BillingReconcile struct {
	river.WorkerDefaults[BillingReconcileArgs]
	Billing *Billing
	Queue   *Queue
}

// Work implements river.Worker.
func (w *BillingReconcile) Work(ctx context.Context, _ *river.Job[BillingReconcileArgs]) error {
	return w.Billing.Reconcile(ctx, w.Queue)
}
