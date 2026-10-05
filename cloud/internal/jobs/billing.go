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
	// BillingEventRetention is how long processed webhook events are kept.
	BillingEventRetention = 90 * 24 * time.Hour
	// SignupRetention is how long an expired, unverified signup is kept.
	SignupRetention = 7 * 24 * time.Hour
)

// BillingEventArgs processes one stored webhook event from a provider.
type BillingEventArgs struct {
	Provider string `json:"provider"`
	EventID  string `json:"event_id"`
}

// Kind implements river.JobArgs.
func (BillingEventArgs) Kind() string { return "billing_event" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (BillingEventArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: queueBilling, MaxAttempts: 20}
}

// StripeEventArgs is the previous release's job for a Stripe event, still
// worked so none queued during an upgrade is lost.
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

// BillingEvent schedules processing a stored webhook event, in tx's
// transaction: the event and its job commit together.
func (q *Queue) BillingEvent(ctx context.Context, tx *store.Store, provider, eventID string) error {
	return q.insert(ctx, tx, BillingEventArgs{Provider: provider, EventID: eventID})
}

// Billing does billing's background work against the installation's
// provider.
type Billing struct {
	Store *store.Store
	// Provider is nil when online payment is not set up.
	Provider billing.Provider
	Log      *slog.Logger
	// Now is the clock, for tests; nil is time.Now.
	Now func() time.Time
}

func (b *Billing) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

// errNoProvider: the event's provider is not configured, so nothing can be
// fetched (yet: the job retries after a configuration fix).
var errNoProvider = errors.New("jobs: that billing provider is not configured")

// ProcessEvent applies one webhook event. The payload is only a hint: the
// subscription it names is fetched from the provider and applied as it is
// now, so duplicates and events arriving out of order change nothing.
func (b *Billing) ProcessEvent(ctx context.Context, provider, eventID string) error {
	stored, err := b.Store.BillingEventByID(ctx, provider, eventID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if stored.ProcessedAt != nil {
		return nil
	}
	if b.Provider == nil || b.Provider.Name() != provider {
		return errNoProvider
	}
	finish := func(problem string) error { return b.Store.FinishBillingEvent(ctx, provider, eventID, problem) }
	e, err := b.Provider.ParseEvent(stored.Payload)
	if err != nil {
		return finish(err.Error())
	}
	id, checkout := e.SubscriptionOf()
	if id == "" {
		return finish("")
	}
	var linkOrg string
	if checkout {
		if id, linkOrg, err = b.Provider.CheckoutSubscription(ctx, id); err != nil {
			return fmt.Errorf("checkout session: %w", err)
		}
		if id == "" {
			// A checkout without a subscription (none should exist).
			return finish("")
		}
	}
	problem, err := b.syncSubscription(ctx, id, linkOrg)
	if err != nil {
		return err
	}
	if problem != "" {
		b.Log.WarnContext(ctx, "billing event not applied", "provider", provider, "event_id", eventID, "type", e.Type,
			"problem", problem)
	}
	return finish(problem)
}

// syncSubscription fetches a subscription and applies it to the
// organization whose customer it belongs to. linkOrg, from a checkout,
// names the organization it is expected to be. A non-empty problem is a
// reason it was not applied that retrying cannot fix.
func (b *Billing) syncSubscription(ctx context.Context, subID, linkOrg string) (string, error) {
	provider := b.Provider.Name()
	sub, err := b.Provider.Subscription(ctx, subID)
	if errors.Is(err, billing.ErrNotFound) {
		return "subscription " + subID + " does not exist", nil
	}
	if err != nil {
		return "", fmt.Errorf("fetch subscription: %w", err)
	}
	org, err := b.Store.OrgByBillingCustomer(ctx, provider, sub.CustomerID)
	if errors.Is(err, store.ErrNotFound) {
		return "no organization is " + provider + " customer " + sub.CustomerID, nil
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
	res, err := b.Store.ApplySubscription(ctx, org.ID, provider, sub, b.now())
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

// SyncQuantity bills an organization on a per-screen plan for the screens
// it has (at least one, since a subscription's quantity cannot be zero),
// and cancels the subscription of one that was closed.
func (b *Billing) SyncQuantity(ctx context.Context, orgID string) error {
	if b.Provider == nil {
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
		ob := org.Billing
		if ob.SubscriptionID == "" || ob.Provider != b.Provider.Name() ||
			ob.Status == billing.StatusCanceled || ob.Status == billing.StatusNone || ob.Status == billing.StatusPending {
			return nil
		}
		if org.DeletedAt != nil {
			// Closed (its last member deleted their account): nothing more is
			// charged. The provider's webhook records the cancellation.
			if err := b.Provider.CancelSubscription(ctx, ob.SubscriptionID); err != nil && !errors.Is(err, billing.ErrNotFound) {
				return fmt.Errorf("cancel subscription: %w", err)
			}
			return nil
		}
		plan, err := b.Store.PlanByID(ctx, org.Plan)
		if err != nil {
			return err
		}
		item := ob.ItemID
		if plan.Pricing != billing.PerScreen || item == "" {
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
		if err := b.Provider.SetQuantity(ctx, item, want); err != nil {
			return fmt.Errorf("set quantity: %w", err)
		}
		if _, err := b.syncSubscription(ctx, ob.SubscriptionID, ""); err != nil {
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
	events, err := b.Store.PurgeBillingEvents(ctx, now.Add(-BillingEventRetention))
	if err != nil {
		return fmt.Errorf("purge billing events: %w", err)
	}
	signups, err := b.Store.PurgeSignups(ctx, now.Add(-SignupRetention))
	if err != nil {
		return fmt.Errorf("purge signups: %w", err)
	}
	b.Log.InfoContext(ctx, "billing reconciled", "trials_ended", len(expired), "quantity_syncs", len(drift),
		"billing_events_purged", events, "signups_purged", signups)
	return nil
}

// BillingEvent works BillingEventArgs.
type BillingEvent struct {
	river.WorkerDefaults[BillingEventArgs]
	Billing *Billing
}

// Work implements river.Worker.
func (w *BillingEvent) Work(ctx context.Context, job *river.Job[BillingEventArgs]) error {
	return w.Billing.ProcessEvent(ctx, job.Args.Provider, job.Args.EventID)
}

// StripeEvent works StripeEventArgs: the event was copied to
// billing_events by the migration, or the next reconcile finds it.
type StripeEvent struct {
	river.WorkerDefaults[StripeEventArgs]
	Billing *Billing
}

// Work implements river.Worker.
func (w *StripeEvent) Work(ctx context.Context, job *river.Job[StripeEventArgs]) error {
	return w.Billing.ProcessEvent(ctx, billing.Stripe, job.Args.EventID)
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
