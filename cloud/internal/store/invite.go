package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/ids"
)

// Invite asks someone to join an organization (Role) or the platform staff
// (PlatformRole).
type Invite struct {
	ID           string     `json:"id"`
	Email        string     `json:"email"`
	OrgID        string     `json:"org_id,omitempty"`
	OrgName      string     `json:"org_name,omitempty"`
	OrgSlug      string     `json:"org_slug,omitempty"`
	Role         string     `json:"role,omitempty"`
	WorkspaceIDs []string   `json:"workspace_ids,omitempty"`
	PlatformRole string     `json:"platform_role,omitempty"`
	InvitedBy    string     `json:"invited_by,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	AcceptedAt   *time.Time `json:"accepted_at,omitempty"`
}

// CreateInvite records an invitation and returns its token. An open
// invitation to the same address and destination is replaced.
func (s *Store) CreateInvite(ctx context.Context, in Invite, ttl time.Duration) (string, *Invite, error) {
	token, hash, err := auth.NewToken()
	if err != nil {
		return "", nil, err
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	var out *Invite
	err = s.InTx(ctx, func(tx *Store) error {
		if _, err := tx.db.Exec(ctx,
			`UPDATE invites SET revoked_at = now()
			 WHERE coalesce(org_id, '') = $1 AND lower(email) = $2 AND accepted_at IS NULL AND revoked_at IS NULL`,
			in.OrgID, in.Email); err != nil {
			return err
		}
		if in.OrgID != "" {
			if err := tx.checkSeatRoom(ctx, in.OrgID); err != nil {
				return err
			}
		}
		id := ids.New("inv")
		if _, err := tx.db.Exec(ctx,
			`INSERT INTO invites (id, token_hash, email, org_id, role, workspace_ids, platform_role, invited_by, expires_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now() + $9::interval)`,
			id, hash, in.Email, nullable(in.OrgID), nullable(in.Role), in.WorkspaceIDs, nullable(in.PlatformRole),
			nullable(in.InvitedBy), ttl); err != nil {
			return err
		}
		var err error
		out, err = tx.inviteWhere(ctx, `i.id = $1`, id)
		return err
	})
	return token, out, err
}

const inviteSelect = `SELECT i.id, i.email, coalesce(i.org_id, ''), coalesce(o.name, ''), coalesce(o.slug, ''),
	coalesce(i.role, ''), i.workspace_ids, coalesce(i.platform_role, ''), coalesce(i.invited_by, ''),
	i.created_at, i.expires_at, i.accepted_at
	FROM invites i LEFT JOIN organizations o ON o.id = i.org_id`

func scanInvite(row rowScanner) (*Invite, error) {
	x := &Invite{}
	err := row.Scan(&x.ID, &x.Email, &x.OrgID, &x.OrgName, &x.OrgSlug, &x.Role, &x.WorkspaceIDs,
		&x.PlatformRole, &x.InvitedBy, &x.CreatedAt, &x.ExpiresAt, &x.AcceptedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return x, err
}

func (s *Store) inviteWhere(ctx context.Context, where string, args ...any) (*Invite, error) {
	return scanInvite(s.db.QueryRow(ctx, inviteSelect+` WHERE `+where, args...))
}

// InviteByToken returns an open, unexpired invitation.
func (s *Store) InviteByToken(ctx context.Context, token string) (*Invite, error) {
	return s.inviteWhere(ctx,
		`i.token_hash = $1 AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()`,
		auth.HashToken(token))
}

// AcceptInvite marks an open invitation accepted. Only one request can.
func (s *Store) AcceptInvite(ctx context.Context, token string) (*Invite, error) {
	var id string
	err := s.db.QueryRow(ctx,
		`UPDATE invites SET accepted_at = now()
		 WHERE token_hash = $1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now()
		 RETURNING id`, auth.HashToken(token)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.inviteWhere(ctx, `i.id = $1`, id)
}

// listInvites returns the open invitations of an organization, or of the
// platform staff when orgID is empty, newest first. Expired ones are
// included so they can be resent.
func (s *Store) listInvites(ctx context.Context, orgID string) ([]*Invite, error) {
	rows, err := s.db.Query(ctx, inviteSelect+
		` WHERE coalesce(i.org_id, '') = $1 AND i.accepted_at IS NULL AND i.revoked_at IS NULL
		  ORDER BY i.created_at DESC`, orgID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Invite, error) { return scanInvite(r) })
}

// revokeInvite withdraws an open invitation of an organization (or of the
// platform staff when orgID is empty).
func (s *Store) revokeInvite(ctx context.Context, orgID, id string) error {
	return s.execOne(ctx,
		`UPDATE invites SET revoked_at = now()
		 WHERE id = $1 AND coalesce(org_id, '') = $2 AND accepted_at IS NULL AND revoked_at IS NULL`, id, orgID)
}

// renewInvite gives an open invitation a new token and expiry, for
// resending. An expired one takes a seat again, so it needs a free one.
func (s *Store) renewInvite(ctx context.Context, orgID, id string, ttl time.Duration) (string, *Invite, error) {
	token, hash, err := auth.NewToken()
	if err != nil {
		return "", nil, err
	}
	var inv *Invite
	err = s.InTx(ctx, func(tx *Store) error {
		cur, err := tx.inviteWhere(ctx, `i.id = $1 AND coalesce(i.org_id, '') = $2 AND i.accepted_at IS NULL
			AND i.revoked_at IS NULL`, id, orgID)
		if err != nil {
			return err
		}
		if orgID != "" && !cur.ExpiresAt.After(time.Now()) {
			if err := tx.checkSeatRoom(ctx, orgID); err != nil {
				return err
			}
		}
		if err := tx.execOne(ctx,
			`UPDATE invites SET token_hash = $3, expires_at = now() + $4::interval
			 WHERE id = $1 AND coalesce(org_id, '') = $2 AND accepted_at IS NULL AND revoked_at IS NULL`,
			id, orgID, hash, ttl); err != nil {
			return err
		}
		inv, err = tx.inviteWhere(ctx, `i.id = $1`, id)
		return err
	})
	return token, inv, err
}
