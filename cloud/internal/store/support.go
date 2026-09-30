package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/ids"
)

// SupportSession is a staff member's time-boxed, audited access to one
// organization.
type SupportSession struct {
	ID         string     `json:"id"`
	OrgID      string     `json:"org_id"`
	StaffID    string     `json:"staff_id"`
	StaffEmail string     `json:"staff_email,omitempty"`
	Reason     string     `json:"reason"`
	Access     string     `json:"access"` // an org role: admin or viewer
	StartedAt  time.Time  `json:"started_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	EndedAt    *time.Time `json:"ended_at,omitempty"`
}

// Active reports whether the support session still grants access.
func (x *SupportSession) Active() bool { return x.EndedAt == nil && x.ExpiresAt.After(time.Now()) }

// StartSupportSession opens a support session.
func (s *Store) StartSupportSession(ctx context.Context, orgID, staffID, reason, access string, ttl time.Duration) (*SupportSession, error) {
	return scanSupport(s.db.QueryRow(ctx,
		`WITH ins AS (
		   INSERT INTO support_sessions (id, org_id, staff_id, reason, access, expires_at)
		   VALUES ($1, $2, $3, $4, $5, now() + $6::interval) RETURNING *)
		 SELECT ins.id, ins.org_id, ins.staff_id, u.email, ins.reason, ins.access, ins.started_at, ins.expires_at, ins.ended_at
		 FROM ins JOIN users u ON u.id = ins.staff_id`,
		ids.New("sup"), orgID, staffID, reason, access, ttl))
}

const supportSelect = `SELECT x.id, x.org_id, x.staff_id, u.email, x.reason, x.access, x.started_at, x.expires_at, x.ended_at
	FROM support_sessions x JOIN users u ON u.id = x.staff_id`

func scanSupport(row rowScanner) (*SupportSession, error) {
	x := &SupportSession{}
	err := row.Scan(&x.ID, &x.OrgID, &x.StaffID, &x.StaffEmail, &x.Reason, &x.Access, &x.StartedAt, &x.ExpiresAt, &x.EndedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return x, err
}

// SupportSessionByID returns a support session.
func (s *Store) SupportSessionByID(ctx context.Context, id string) (*SupportSession, error) {
	return scanSupport(s.db.QueryRow(ctx, supportSelect+` WHERE x.id = $1`, id))
}

// EndSupportSession ends a support session early and every tenant session
// opened under it.
func (s *Store) EndSupportSession(ctx context.Context, id string) (*SupportSession, error) {
	var out *SupportSession
	err := s.InTx(ctx, func(tx *Store) error {
		if err := tx.execOne(ctx,
			`UPDATE support_sessions SET ended_at = coalesce(ended_at, now()) WHERE id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.db.Exec(ctx, `DELETE FROM sessions WHERE support_session_id = $1`, id); err != nil {
			return err
		}
		var err error
		out, err = tx.SupportSessionByID(ctx, id)
		return err
	})
	return out, err
}

// ListSupportSessions returns support sessions, newest first: of one
// organization when orgID is set, and only live ones when activeOnly.
func (s *Store) ListSupportSessions(ctx context.Context, orgID string, activeOnly bool, limit int) ([]*SupportSession, error) {
	rows, err := s.db.Query(ctx, supportSelect+`
		WHERE ($1 = '' OR x.org_id = $1) AND (NOT $2 OR (x.ended_at IS NULL AND x.expires_at > now()))
		ORDER BY x.started_at DESC LIMIT $3`, orgID, activeOnly, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*SupportSession, error) { return scanSupport(r) })
}
