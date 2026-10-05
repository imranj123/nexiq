package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/billing"
)

// Plan is something an organization can be on: a self-serve plan sold
// through a provider (Billing names it), or a sales-led manual one.
type Plan struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Billing     string `json:"billing"`
	SelfServe   bool   `json:"self_serve"`
	// ProviderPriceID is the price it is sold with at its provider.
	ProviderPriceID string `json:"provider_price_id,omitempty"`
	// Pricing is billing.PerScreen or billing.Flat.
	Pricing         string     `json:"pricing"`
	UnitAmountCents int64      `json:"unit_amount_cents"`
	Currency        string     `json:"currency"`
	Interval        string     `json:"interval"`
	DeviceLimit     *int       `json:"device_limit"`
	SeatLimit       *int       `json:"seat_limit"`
	StorageBytes    *int64     `json:"storage_bytes"`
	Features        []string   `json:"features"`
	TrialDays       int        `json:"trial_days"`
	Sort            int        `json:"sort"`
	ArchivedAt      *time.Time `json:"archived_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

const planColumns = `id, name, description, billing, self_serve, provider_price_id, pricing, unit_amount_cents,
	currency, billing_interval, device_limit, seat_limit, storage_bytes, features, trial_days, sort, archived_at,
	created_at, updated_at`

func scanPlan(row rowScanner) (*Plan, error) {
	p := &Plan{}
	var price *string
	err := row.Scan(&p.ID, &p.Name, &p.Description, &p.Billing, &p.SelfServe, &price, &p.Pricing, &p.UnitAmountCents,
		&p.Currency, &p.Interval, &p.DeviceLimit, &p.SeatLimit, &p.StorageBytes, &p.Features, &p.TrialDays,
		&p.Sort, &p.ArchivedAt, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.ProviderPriceID = deref(price)
	return p, nil
}

// ErrPlanPriceTaken: another plan already uses that provider price.
var ErrPlanPriceTaken = errors.New("store: another plan uses that price")

func planError(err error) error {
	switch {
	case isUniqueViolation(err) && constraintOf(err) == "plans_pkey":
		return ErrPlanExists
	case isUniqueViolation(err):
		return ErrPlanPriceTaken
	}
	return err
}

// ErrPlanExists: a plan with that id exists.
var ErrPlanExists = errors.New("store: a plan with that id exists")

// Plans lists plans in display order; archived ones only when asked.
func (s *Store) Plans(ctx context.Context, withArchived bool) ([]*Plan, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+planColumns+` FROM plans WHERE $1 OR archived_at IS NULL ORDER BY sort, id`, withArchived)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Plan, error) { return scanPlan(r) })
}

// PlanByID returns one plan, archived or not.
func (s *Store) PlanByID(ctx context.Context, id string) (*Plan, error) {
	return scanPlan(s.db.QueryRow(ctx, `SELECT `+planColumns+` FROM plans WHERE id = $1`, id))
}

// PlanByProviderPrice returns the plan sold with a provider's price.
func (s *Store) PlanByProviderPrice(ctx context.Context, provider, priceID string) (*Plan, error) {
	return scanPlan(s.db.QueryRow(ctx,
		`SELECT `+planColumns+` FROM plans WHERE billing = $1 AND provider_price_id = $2`, provider, priceID))
}

// CreatePlan inserts a plan.
func (s *Store) CreatePlan(ctx context.Context, p Plan) (*Plan, error) {
	if p.Features == nil {
		p.Features = []string{}
	}
	if p.Pricing == "" {
		p.Pricing = billing.PerScreen
	}
	out, err := scanPlan(s.db.QueryRow(ctx,
		`INSERT INTO plans (id, name, description, billing, self_serve, provider_price_id, pricing, unit_amount_cents,
		                    currency, billing_interval, device_limit, seat_limit, storage_bytes, features, trial_days, sort)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		 RETURNING `+planColumns,
		p.ID, p.Name, p.Description, p.Billing, p.SelfServe, nullable(p.ProviderPriceID), p.Pricing, p.UnitAmountCents,
		p.Currency, p.Interval, p.DeviceLimit, p.SeatLimit, p.StorageBytes, p.Features, p.TrialDays, p.Sort))
	return out, planError(err)
}

// UpdatePlan replaces a plan's fields (all but its id and billing kind).
// Organizations on it keep the entitlements they were given until the
// platform re-applies the plan to them.
func (s *Store) UpdatePlan(ctx context.Context, p Plan) (*Plan, error) {
	if p.Features == nil {
		p.Features = []string{}
	}
	out, err := scanPlan(s.db.QueryRow(ctx,
		`UPDATE plans SET name = $2, description = $3, self_serve = $4, provider_price_id = $5, unit_amount_cents = $6,
		   currency = $7, billing_interval = $8, device_limit = $9, seat_limit = $10, storage_bytes = $11,
		   features = $12, trial_days = $13, sort = $14, archived_at = $15, pricing = $16, updated_at = now()
		 WHERE id = $1 RETURNING `+planColumns,
		p.ID, p.Name, p.Description, p.SelfServe, nullable(p.ProviderPriceID), p.UnitAmountCents, p.Currency,
		p.Interval, p.DeviceLimit, p.SeatLimit, p.StorageBytes, p.Features, p.TrialDays, p.Sort, p.ArchivedAt,
		p.Pricing))
	return out, planError(err)
}

// PlanOrgCount counts the organizations on a plan.
func (s *Store) PlanOrgCount(ctx context.Context, id string) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `SELECT count(*) FROM organizations WHERE plan = $1 AND deleted_at IS NULL`, id).Scan(&n)
	return n, err
}

// ── Limits ───────────────────────────────────────────────────────────

// LimitError says an organization has used all of something its plan
// allows.
type LimitError struct {
	// What: "screens" or "seats".
	What  string
	Limit int
	// Trial: the limit is the trial's, lifted when the trial becomes a
	// paid subscription.
	Trial bool
	// CardRequired: nothing may be claimed until a card is on file.
	CardRequired bool
}

func isLimit(err error) bool {
	var l *LimitError
	return errors.As(err, &l)
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("store: the plan allows %d %s", e.Limit, e.What)
}

// lockOrg locks an organization's row for a limit check, in the caller's
// transaction: two transactions adding screens or seats to it take turns.
// NO KEY UPDATE leaves foreign-key checks from other tables unblocked.
func (s *Store) lockOrg(ctx context.Context, orgID string) (*Organization, error) {
	return scanOrg(s.db.QueryRow(ctx, `SELECT `+orgColumns+` FROM organizations WHERE id = $1 FOR NO KEY UPDATE`, orgID))
}

// ClaimedDevices counts an organization's screens in service: claimed, not
// merely shipped to it.
func (s *Store) ClaimedDevices(ctx context.Context, orgID string) (int, error) {
	var n int
	err := s.db.QueryRow(ctx,
		`SELECT count(*) FROM devices WHERE org_id = $1 AND status NOT IN ('shipped', 'retired')`, orgID).Scan(&n)
	return n, err
}

// checkDeviceRoom fails with a *LimitError when the organization has no
// room for another screen. It locks the organization's row: call it in
// the transaction that adds the screen.
func (s *Store) checkDeviceRoom(ctx context.Context, orgID string) error {
	o, err := s.lockOrg(ctx, orgID)
	if err != nil {
		return err
	}
	trialScreens, err := s.TrialScreens(ctx)
	if err != nil {
		return err
	}
	limit := o.EffectiveDeviceLimit(trialScreens)
	if limit == nil {
		return nil
	}
	if o.Billing.Status == billing.StatusPending {
		return &LimitError{What: "screens", Limit: 0, CardRequired: true}
	}
	n, err := s.ClaimedDevices(ctx, orgID)
	if err != nil {
		return err
	}
	if n >= *limit {
		trial := o.Entitlements.DeviceLimit == nil || *o.Entitlements.DeviceLimit > *limit
		return &LimitError{What: "screens", Limit: *limit, Trial: trial}
	}
	return nil
}

// DeviceRoom reports whether the organization may claim another screen
// now, without holding a lock (for early refusals, such as minting a claim
// intent the screen could not redeem).
func (s *Store) DeviceRoom(ctx context.Context, orgID string) error {
	return s.InTx(ctx, func(tx *Store) error { return tx.checkDeviceRoom(ctx, orgID) })
}

// Seats counts an organization's members and open invitations.
func (s *Store) Seats(ctx context.Context, orgID string) (int, error) {
	var n int
	err := s.db.QueryRow(ctx,
		`SELECT (SELECT count(*) FROM memberships WHERE org_id = $1)
		      + (SELECT count(*) FROM invites WHERE org_id = $1 AND accepted_at IS NULL AND revoked_at IS NULL
		           AND expires_at > now())`, orgID).Scan(&n)
	return n, err
}

// checkSeatRoom fails with a *LimitError when every seat is taken. It
// locks the organization's row: call it in the transaction that adds the
// member or invitation.
func (s *Store) checkSeatRoom(ctx context.Context, orgID string) error {
	o, err := s.lockOrg(ctx, orgID)
	if err != nil {
		return err
	}
	limit := o.Entitlements.SeatLimit
	if limit == nil {
		return nil
	}
	n, err := s.Seats(ctx, orgID)
	if err != nil {
		return err
	}
	if n >= *limit {
		return &LimitError{What: "seats", Limit: *limit}
	}
	return nil
}
