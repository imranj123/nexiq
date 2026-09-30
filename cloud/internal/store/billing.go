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

// ── Stripe ───────────────────────────────────────────────────────────

// SetStripeCustomer records an organization's Stripe customer, unless it
// already has one (a concurrent checkout made it first): the organization
// as it is now is returned either way.
func (s *Store) SetStripeCustomer(ctx context.Context, orgID, customerID string) (*Organization, error) {
	o, err := scanOrg(s.db.QueryRow(ctx,
		`UPDATE organizations SET stripe_customer_id = $2, updated_at = now()
		 WHERE id = $1 AND stripe_customer_id IS NULL RETURNING `+orgColumns, orgID, customerID))
	if errors.Is(err, ErrNotFound) {
		return s.OrgByID(ctx, orgID)
	}
	return o, err
}

// OrgByStripeCustomer returns the organization a Stripe customer is.
func (s *Store) OrgByStripeCustomer(ctx context.Context, customerID string) (*Organization, error) {
	return scanOrg(s.db.QueryRow(ctx, `SELECT `+orgColumns+` FROM organizations WHERE stripe_customer_id = $1`, customerID))
}

// SubscriptionApplied says what ApplySubscription did.
type SubscriptionApplied struct {
	Org *Organization
	// Applied is false when the subscription was not the organization's
	// (an old, canceled one) or says nothing yet (incomplete).
	Applied bool
	// PlanChanged: the subscription's price is another plan's (a change
	// made in the Customer Portal).
	PlanChanged bool
}

// ApplySubscription makes an organization's billing state what its Stripe
// subscription says, as fetched just now. A subscription paying for
// another plan's price moves the organization to that plan.
func (s *Store) ApplySubscription(ctx context.Context, orgID string, sub *billing.Subscription, now time.Time) (SubscriptionApplied, error) {
	var out SubscriptionApplied
	err := s.InTx(ctx, func(tx *Store) error {
		o, err := tx.lockOrg(ctx, orgID)
		if err != nil {
			return err
		}
		out.Org = o
		status, ok := billing.StatusFromStripe(sub.Status)
		if !ok {
			return nil
		}
		cur := o.Billing.StripeSubscriptionID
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
			p, err := tx.PlanByStripePrice(ctx, sub.PriceID)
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
			`UPDATE organizations SET billing_status = $2, stripe_subscription_id = $3, stripe_item_id = $4,
			   trial_ends_at = $5, current_period_end = $6, cancel_at_period_end = $7, past_due_since = $8,
			   billed_quantity = $9, mrr_cents = $10, billing_synced_at = $11, updated_at = now()
			 WHERE id = $1 RETURNING `+orgColumns,
			orgID, status, sub.ID, nullable(sub.ItemID), trialEnd, sub.CurrentPeriodEnd, sub.CancelAtPeriodEnd,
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
		 WHERE billing_status = 'trialing' AND stripe_subscription_id IS NULL AND trial_ends_at <= $1
		 RETURNING id`, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// QuantityDrift lists organizations whose subscription bills a different
// number of screens than they have claimed.
func (s *Store) QuantityDrift(ctx context.Context) ([]string, error) {
	rows, err := s.db.Query(ctx,
		`SELECT o.id FROM organizations o
		  WHERE o.stripe_item_id IS NOT NULL AND o.billing_status IN ('trialing', 'active', 'past_due')
		    AND o.deleted_at IS NULL
		    AND o.billed_quantity IS DISTINCT FROM GREATEST(1, (SELECT count(*) FROM devices d
		          WHERE d.org_id = o.id AND d.status NOT IN ('shipped', 'retired')))`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// StripeEvent is a stored webhook event.
type StripeEvent struct {
	ID          string
	Type        string
	Created     time.Time
	Livemode    bool
	Payload     []byte
	ProcessedAt *time.Time
}

// RecordStripeEvent stores a webhook event once: false when it was already
// stored (Stripe delivers at least once).
func (s *Store) RecordStripeEvent(ctx context.Context, e StripeEvent) (bool, error) {
	tag, err := s.db.Exec(ctx,
		`INSERT INTO stripe_events (id, type, created, livemode, payload) VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (id) DO NOTHING`, e.ID, e.Type, e.Created, e.Livemode, e.Payload)
	return tag.RowsAffected() == 1, err
}

// StripeEventByID returns a stored event.
func (s *Store) StripeEventByID(ctx context.Context, id string) (*StripeEvent, error) {
	e := &StripeEvent{}
	err := s.db.QueryRow(ctx,
		`SELECT id, type, created, livemode, payload, processed_at FROM stripe_events WHERE id = $1`, id,
	).Scan(&e.ID, &e.Type, &e.Created, &e.Livemode, &e.Payload, &e.ProcessedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return e, err
}

// FinishStripeEvent marks an event processed, with what went wrong if
// anything did.
func (s *Store) FinishStripeEvent(ctx context.Context, id, problem string) error {
	_, err := s.db.Exec(ctx,
		`UPDATE stripe_events SET processed_at = now(), error = NULLIF($2, '') WHERE id = $1`, id, problem)
	return err
}

// PurgeStripeEvents drops processed events received before cutoff.
func (s *Store) PurgeStripeEvents(ctx context.Context, cutoff time.Time) (int64, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM stripe_events WHERE processed_at IS NOT NULL AND received_at < $1`, cutoff)
	return tag.RowsAffected(), err
}
