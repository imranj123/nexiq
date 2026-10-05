package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/billing"
)

// BillingUpdate sets an organization's billing state. Nil fields are left
// as they are; ClearPastDue ends dunning.
type BillingUpdate struct {
	Status       *string
	PastDueSince *time.Time
	ClearPastDue bool
	MRRCents     *int64
	Note         *string
}

// SetBilling applies staff's changes to an organization's billing (manual
// plans, or a correction). A status that owes money starts the dunning
// clock now unless a date is given; one that does not ends it.
func (s *Store) SetBilling(ctx context.Context, id string, u BillingUpdate) (*Organization, error) {
	var out *Organization
	err := s.InTx(ctx, func(tx *Store) error {
		o, err := tx.lockOrg(ctx, id)
		if err != nil {
			return err
		}
		b := o.Billing
		if u.Status != nil {
			b.Status = *u.Status
			if !billing.Owes(b.Status) {
				b.PastDueSince = nil
			} else if b.PastDueSince == nil {
				now := time.Now()
				b.PastDueSince = &now
			}
		}
		if u.PastDueSince != nil {
			b.PastDueSince = u.PastDueSince
		}
		if u.ClearPastDue {
			b.PastDueSince = nil
		}
		if u.MRRCents != nil {
			b.MRRCents = *u.MRRCents
		}
		if u.Note != nil {
			b.Note = *u.Note
		}
		out, err = scanOrg(tx.db.QueryRow(ctx,
			`UPDATE organizations SET billing_status = $2, past_due_since = $3, mrr_cents = $4, billing_note = $5,
			   updated_at = now()
			 WHERE id = $1 RETURNING `+orgColumns, id, b.Status, b.PastDueSince, b.MRRCents, b.Note))
		return err
	})
	return out, err
}

// BillingStats are the platform's revenue numbers.
type BillingStats struct {
	MRRCents  int64 `json:"mrr_cents"`
	Paying    int   `json:"paying"`
	Trialing  int   `json:"trialing"`
	PastDue   int   `json:"past_due"`
	Manual    int   `json:"manual"`
	Customers int   `json:"customers"`
}

// BillingStats sums revenue across organizations that are not deleted.
// Organizations in dunning still count toward MRR until canceled.
func (s *Store) BillingStats(ctx context.Context) (BillingStats, error) {
	var b BillingStats
	err := s.db.QueryRow(ctx,
		`SELECT coalesce(sum(o.mrr_cents) FILTER (WHERE o.billing_status IN ('active', 'past_due')
		                                        OR (p.billing = 'manual' AND o.billing_status <> 'canceled')), 0),
		        count(*) FILTER (WHERE o.billing_status = 'active' AND o.mrr_cents > 0),
		        count(*) FILTER (WHERE o.billing_status = 'trialing'),
		        count(*) FILTER (WHERE o.past_due_since IS NOT NULL),
		        count(*) FILTER (WHERE p.billing = 'manual'),
		        count(*) FILTER (WHERE o.billing_status <> 'none' OR p.billing = 'manual')
		   FROM organizations o JOIN plans p ON p.id = o.plan
		  WHERE o.deleted_at IS NULL`,
	).Scan(&b.MRRCents, &b.Paying, &b.Trialing, &b.PastDue, &b.Manual, &b.Customers)
	return b, err
}

// ── Providers ────────────────────────────────────────────────────────

// SetBillingCustomer records an organization's customer at a provider,
// unless it already has one (a concurrent checkout made it first): the
// organization as it is now is returned either way.
func (s *Store) SetBillingCustomer(ctx context.Context, orgID, provider, customerID string) (*Organization, error) {
	o, err := scanOrg(s.db.QueryRow(ctx,
		`UPDATE organizations SET billing_provider = $2, billing_customer_id = $3, updated_at = now()
		 WHERE id = $1 AND billing_customer_id IS NULL RETURNING `+orgColumns, orgID, provider, customerID))
	if errors.Is(err, ErrNotFound) {
		return s.OrgByID(ctx, orgID)
	}
	return o, err
}

// OrgByBillingCustomer returns the organization a provider's customer is.
func (s *Store) OrgByBillingCustomer(ctx context.Context, provider, customerID string) (*Organization, error) {
	return scanOrg(s.db.QueryRow(ctx,
		`SELECT `+orgColumns+` FROM organizations WHERE billing_provider = $1 AND billing_customer_id = $2`,
		provider, customerID))
}

// SetCheckoutSubscription records the subscription a checkout created
// before it is paid (providers whose checkout is the subscription), so its
// events are recognised as the organization's.
func (s *Store) SetCheckoutSubscription(ctx context.Context, orgID, subscriptionID string) error {
	_, err := s.db.Exec(ctx,
		`UPDATE organizations SET billing_subscription_id = $2, updated_at = now() WHERE id = $1`, orgID, subscriptionID)
	return err
}

// SubscriptionApplied says what ApplySubscription did.
type SubscriptionApplied struct {
	Org *Organization
	// Applied is false when the subscription was not the organization's
	// (an old, canceled one) or says nothing yet (incomplete).
	Applied bool
	// PlanChanged: the subscription's price is another plan's (a change
	// made in the provider's portal).
	PlanChanged bool
}

// ApplySubscription makes an organization's billing state what its
// subscription at provider says, as fetched just now. A subscription
// paying for another plan's price moves the organization to that plan.
func (s *Store) ApplySubscription(ctx context.Context, orgID, provider string, sub *billing.Subscription, now time.Time) (SubscriptionApplied, error) {
	var out SubscriptionApplied
	err := s.InTx(ctx, func(tx *Store) error {
		o, err := tx.lockOrg(ctx, orgID)
		if err != nil {
			return err
		}
		out.Org = o
		status, ok := billing.StatusFrom(sub.Status)
		if !ok {
			return nil
		}
		if status == billing.StatusTrialing && sub.HasCard != nil && !*sub.HasCard {
			// A trial with no card behind it lends no screens: the screens
			// are ours, so it waits for the card like a new signup.
			status = billing.StatusPending
		}
		cur := o.Billing.SubscriptionID
		if cur != "" && cur != sub.ID && status == billing.StatusCanceled {
			// A subscription it replaced ended: not news.
			return nil
		}
		out.Applied = true
		pastDue := o.Billing.PastDueSince
		switch {
		case !billing.Owes(status):
			pastDue = nil
		case pastDue == nil:
			pastDue = &now
		}
		trialEnd := o.Billing.TrialEndsAt
		if sub.TrialEnd != nil {
			trialEnd = sub.TrialEnd
		}
		mrr := billing.MonthlyCents(sub.UnitAmountCents, sub.Quantity, sub.Interval)
		if status == billing.StatusTrialing || status == billing.StatusCanceled {
			mrr = 0
		}
		if sub.PriceID != "" {
			p, err := tx.PlanByProviderPrice(ctx, provider, sub.PriceID)
			switch {
			case err == nil && p.ID != o.Plan:
				if _, err := tx.SetOrgPlan(ctx, orgID, p.ID); err != nil {
					return err
				}
				out.PlanChanged = true
			case err != nil && !errors.Is(err, ErrNotFound):
				return err
			}
		}
		out.Org, err = scanOrg(tx.db.QueryRow(ctx,
			`UPDATE organizations SET billing_status = $2, billing_provider = $3, billing_subscription_id = $4,
			   billing_item_id = $5, trial_ends_at = $6, current_period_end = $7, cancel_at_period_end = $8,
			   past_due_since = $9, billed_quantity = $10, mrr_cents = $11, billing_synced_at = $12, updated_at = now()
			 WHERE id = $1 RETURNING `+orgColumns,
			orgID, status, provider, sub.ID, nullable(sub.ItemID), trialEnd, sub.CurrentPeriodEnd, sub.CancelAtPeriodEnd,
			pastDue, sub.Quantity, mrr, now))
		return err
	})
	return out, err
}

// ExpireTrials starts dunning for trials that ended without a
// subscription, from the day they ended. It returns their organizations.
func (s *Store) ExpireTrials(ctx context.Context, now time.Time) ([]string, error) {
	rows, err := s.db.Query(ctx,
		`UPDATE organizations SET billing_status = 'past_due', past_due_since = trial_ends_at, updated_at = now()
		 WHERE billing_status = 'trialing' AND billing_subscription_id IS NULL AND trial_ends_at <= $1
		 RETURNING id`, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// QuantityDrift lists organizations on per-screen plans whose subscription
// bills a different number of screens than they have claimed.
func (s *Store) QuantityDrift(ctx context.Context) ([]string, error) {
	rows, err := s.db.Query(ctx,
		`SELECT o.id FROM organizations o JOIN plans p ON p.id = o.plan
		  WHERE o.billing_item_id IS NOT NULL AND o.billing_status IN ('trialing', 'active', 'past_due')
		    AND o.deleted_at IS NULL AND p.pricing = 'per_screen'
		    AND o.billed_quantity IS DISTINCT FROM GREATEST(1, (SELECT count(*) FROM devices d
		          WHERE d.org_id = o.id AND d.status NOT IN ('shipped', 'retired')))`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// BillingEvent is a stored webhook event from a provider.
type BillingEvent struct {
	Provider    string
	ID          string
	Type        string
	Created     time.Time
	Livemode    bool
	Payload     []byte
	ProcessedAt *time.Time
}

// RecordBillingEvent stores a webhook event once: false when it was
// already stored (providers deliver at least once).
func (s *Store) RecordBillingEvent(ctx context.Context, e BillingEvent) (bool, error) {
	tag, err := s.db.Exec(ctx,
		`INSERT INTO billing_events (provider, id, type, created, livemode, payload) VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (provider, id) DO NOTHING`, e.Provider, e.ID, e.Type, e.Created, e.Livemode, e.Payload)
	return tag.RowsAffected() == 1, err
}

// BillingEventByID returns a stored event.
func (s *Store) BillingEventByID(ctx context.Context, provider, id string) (*BillingEvent, error) {
	e := &BillingEvent{}
	err := s.db.QueryRow(ctx,
		`SELECT provider, id, type, created, livemode, payload, processed_at FROM billing_events
		  WHERE provider = $1 AND id = $2`, provider, id,
	).Scan(&e.Provider, &e.ID, &e.Type, &e.Created, &e.Livemode, &e.Payload, &e.ProcessedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return e, err
}

// FinishBillingEvent marks an event processed, with what went wrong if
// anything did.
func (s *Store) FinishBillingEvent(ctx context.Context, provider, id, problem string) error {
	_, err := s.db.Exec(ctx,
		`UPDATE billing_events SET processed_at = now(), error = NULLIF($3, '') WHERE provider = $1 AND id = $2`,
		provider, id, problem)
	return err
}

// PurgeBillingEvents drops processed events received before cutoff.
func (s *Store) PurgeBillingEvents(ctx context.Context, cutoff time.Time) (int64, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM billing_events WHERE processed_at IS NOT NULL AND received_at < $1`, cutoff)
	return tag.RowsAffected(), err
}

// BillingEventCursor is how far reconcile has read a provider's event log;
// zero when it never has.
func (s *Store) BillingEventCursor(ctx context.Context, provider string) (time.Time, error) {
	var t time.Time
	err := s.db.QueryRow(ctx, `SELECT seen_until FROM billing_event_cursors WHERE provider = $1`, provider).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	return t, err
}

// SetBillingEventCursor records how far reconcile has read.
func (s *Store) SetBillingEventCursor(ctx context.Context, provider string, seenUntil time.Time) error {
	_, err := s.db.Exec(ctx,
		`INSERT INTO billing_event_cursors (provider, seen_until) VALUES ($1, $2)
		 ON CONFLICT (provider) DO UPDATE SET seen_until = excluded.seen_until, updated_at = now()`, provider, seenUntil)
	return err
}

// OrgsSubscribedTo lists the organizations on a plan with a subscription at
// provider that is still running.
func (s *Store) OrgsSubscribedTo(ctx context.Context, planID, provider string) ([]*Organization, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+orgColumns+` FROM organizations
		  WHERE plan = $1 AND billing_provider = $2 AND billing_subscription_id IS NOT NULL
		    AND billing_status IN ('trialing', 'active', 'past_due') AND deleted_at IS NULL
		  ORDER BY id`, planID, provider)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Organization, error) { return scanOrg(r) })
}
