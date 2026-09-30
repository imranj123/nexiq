package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// AddMembership gives an account a role in an organization.
func (s *Store) AddMembership(ctx context.Context, orgID, userID, role string, workspaceIDs []string) (*Membership, error) {
	m := &Membership{OrgID: orgID, UserID: userID, Role: role, WorkspaceIDs: workspaceIDs}
	err := s.db.QueryRow(ctx,
		`INSERT INTO memberships (org_id, user_id, role, workspace_ids) VALUES ($1, $2, $3, $4) RETURNING created_at`,
		orgID, userID, role, workspaceIDs).Scan(&m.CreatedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return nil, ErrAlreadyMember
	}
	if err != nil {
		return nil, staffError(err)
	}
	return m, nil
}

// MembershipOf returns an account's membership of an organization.
func (s *Store) MembershipOf(ctx context.Context, orgID, userID string) (*Membership, error) {
	m := &Membership{}
	err := s.db.QueryRow(ctx,
		`SELECT org_id, user_id, role, workspace_ids, created_at FROM memberships WHERE org_id = $1 AND user_id = $2`,
		orgID, userID).Scan(&m.OrgID, &m.UserID, &m.Role, &m.WorkspaceIDs, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return m, err
}

// Member is a membership with the account it belongs to.
type Member struct {
	Membership
	Email       string     `json:"email"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	MFAEnabled  bool       `json:"mfa_enabled"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
}

// listMembers returns an organization's members, owners first.
func (s *Store) listMembers(ctx context.Context, orgID string) ([]*Member, error) {
	rows, err := s.db.Query(ctx,
		`SELECT m.org_id, m.user_id, m.role, m.workspace_ids, m.created_at,
		        u.email, u.name, u.status, u.mfa_enabled_at IS NOT NULL, u.last_login_at
		 FROM memberships m JOIN users u ON u.id = m.user_id
		 WHERE m.org_id = $1
		 ORDER BY array_position(ARRAY['owner','admin','publisher','editor','viewer'], m.role), u.email`, orgID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Member, error) {
		m := &Member{}
		err := r.Scan(&m.OrgID, &m.UserID, &m.Role, &m.WorkspaceIDs, &m.CreatedAt,
			&m.Email, &m.Name, &m.Status, &m.MFAEnabled, &m.LastLoginAt)
		return m, err
	})
}

// updateMembership changes a member's role and workspace scope. An
// organization always keeps an owner.
func (s *Store) updateMembership(ctx context.Context, orgID, userID, role string, workspaceIDs []string) (*Membership, error) {
	var out *Membership
	err := s.InTx(ctx, func(tx *Store) error {
		cur, err := tx.lockMembership(ctx, orgID, userID)
		if err != nil {
			return err
		}
		if cur.Role == RoleOwner && role != RoleOwner {
			if err := tx.keepAnOwner(ctx, orgID); err != nil {
				return err
			}
		}
		out = &Membership{OrgID: orgID, UserID: userID, Role: role, WorkspaceIDs: workspaceIDs, CreatedAt: cur.CreatedAt}
		_, err = tx.db.Exec(ctx,
			`UPDATE memberships SET role = $3, workspace_ids = $4, updated_at = now() WHERE org_id = $1 AND user_id = $2`,
			orgID, userID, role, workspaceIDs)
		return err
	})
	return out, err
}

// removeMembership takes an account out of an organization and ends its
// sessions there. An organization always keeps an owner.
func (s *Store) removeMembership(ctx context.Context, orgID, userID string) error {
	return s.InTx(ctx, func(tx *Store) error {
		cur, err := tx.lockMembership(ctx, orgID, userID)
		if err != nil {
			return err
		}
		if cur.Role == RoleOwner {
			if err := tx.keepAnOwner(ctx, orgID); err != nil {
				return err
			}
		}
		if _, err := tx.db.Exec(ctx, `DELETE FROM memberships WHERE org_id = $1 AND user_id = $2`, orgID, userID); err != nil {
			return err
		}
		_, err = tx.db.Exec(ctx,
			`DELETE FROM sessions WHERE org_id = $1 AND user_id = $2 AND support_session_id IS NULL`, orgID, userID)
		return err
	})
}

func (s *Store) lockMembership(ctx context.Context, orgID, userID string) (*Membership, error) {
	// Lock every owner row too, so two concurrent demotions cannot both see
	// "another owner remains".
	if _, err := s.db.Exec(ctx,
		`SELECT 1 FROM memberships WHERE org_id = $1 AND role = 'owner' FOR UPDATE`, orgID); err != nil {
		return nil, err
	}
	m := &Membership{}
	err := s.db.QueryRow(ctx,
		`SELECT org_id, user_id, role, workspace_ids, created_at FROM memberships
		 WHERE org_id = $1 AND user_id = $2 FOR UPDATE`, orgID, userID).
		Scan(&m.OrgID, &m.UserID, &m.Role, &m.WorkspaceIDs, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return m, err
}

// keepAnOwner fails with ErrLastOwner unless the organization has another
// owner besides the one being changed.
func (s *Store) keepAnOwner(ctx context.Context, orgID string) error {
	var owners int
	if err := s.db.QueryRow(ctx,
		`SELECT count(*) FROM memberships WHERE org_id = $1 AND role = 'owner'`, orgID).Scan(&owners); err != nil {
		return err
	}
	if owners <= 1 {
		return ErrLastOwner
	}
	return nil
}

// AccountOrg is an organization an account belongs to, with its role there.
type AccountOrg struct {
	Org  *Organization
	Role string
}

// OrgsOfUser lists the organizations an account belongs to, by name,
// leaving out deleted ones.
func (s *Store) OrgsOfUser(ctx context.Context, userID string) ([]AccountOrg, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+prefixed("o.", orgColumns)+`, m.role FROM memberships m JOIN organizations o ON o.id = m.org_id
		 WHERE m.user_id = $1 AND o.deleted_at IS NULL ORDER BY o.name`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AccountOrg, error) {
		var role string
		o, err := scanOrg(r, &role)
		return AccountOrg{Org: o, Role: role}, err
	})
}
