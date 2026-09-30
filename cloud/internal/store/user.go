package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nexiq/signage/cloud/internal/ids"
)

// NewAccount describes an account to create.
type NewAccount struct {
	Email        string
	PasswordHash string
	Name         string
	// PlatformRole makes the account platform staff; empty for members.
	PlatformRole string
	// EmailVerified: the address is already proven (an accepted invitation
	// was mailed to it, or an operator vouches for it).
	EmailVerified bool
}

// CreateAccount inserts an account. Emails are unique regardless of case.
func (s *Store) CreateAccount(ctx context.Context, a NewAccount) (*User, error) {
	var role, verified any
	if a.PlatformRole != "" {
		role = a.PlatformRole
	}
	if a.EmailVerified {
		verified = time.Now()
	}
	u, err := s.scanUser(s.db.QueryRow(ctx,
		`INSERT INTO users (id, email, password_hash, name, platform_role, email_verified_at)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING `+userColumns,
		ids.New("user"), strings.ToLower(strings.TrimSpace(a.Email)), a.PasswordHash, a.Name, role, verified))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return nil, ErrEmailTaken
	}
	return u, err
}

const userColumns = `id, email, password_hash, name, status, platform_role, email_verified_at,
	mfa_secret, mfa_enabled_at, password_changed_at, last_login_at, created_at`

// UserByEmail looks an account up by its email address, ignoring case.
func (s *Store) UserByEmail(ctx context.Context, email string) (*User, error) {
	return s.scanUser(s.db.QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE lower(email) = lower($1)`, strings.TrimSpace(email)))
}

// UserByID looks an account up by id.
func (s *Store) UserByID(ctx context.Context, id string) (*User, error) {
	return s.scanUser(s.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Store) scanUser(row rowScanner) (*User, error) {
	u := &User{}
	var role, secret *string
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.Status, &role, &u.EmailVerifiedAt,
		&secret, &u.MFAEnabledAt, &u.PasswordChangedAt, &u.LastLoginAt, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if role != nil {
		u.PlatformRole = *role
	}
	if secret != nil {
		u.MFASecret = *secret
	}
	return u, nil
}

func (s *Store) execOne(ctx context.Context, sql string, args ...any) error {
	tag, err := s.db.Exec(ctx, sql, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetPassword replaces an account's password. Callers revoke its other
// sessions: a changed password must lock out whoever knew the old one.
func (s *Store) SetPassword(ctx context.Context, userID, hash string) error {
	return s.execOne(ctx,
		`UPDATE users SET password_hash = $2, password_changed_at = now(), updated_at = now() WHERE id = $1`,
		userID, hash)
}

// RehashPassword stores a stronger hash of the same password.
func (s *Store) RehashPassword(ctx context.Context, userID, hash string) error {
	return s.execOne(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, userID, hash)
}

// SetUserName changes an account's display name.
func (s *Store) SetUserName(ctx context.Context, userID, name string) error {
	return s.execOne(ctx, `UPDATE users SET name = $2, updated_at = now() WHERE id = $1`, userID, name)
}

// SetUserStatus enables ("active") or disables ("disabled") an account.
func (s *Store) SetUserStatus(ctx context.Context, userID, status string) error {
	return s.execOne(ctx, `UPDATE users SET status = $2, updated_at = now() WHERE id = $1`, userID, status)
}

// SetPlatformRole changes a staff member's role.
func (s *Store) SetPlatformRole(ctx context.Context, userID, role string) error {
	err := s.execOne(ctx,
		`UPDATE users SET platform_role = $2, updated_at = now() WHERE id = $1 AND platform_role IS NOT NULL`,
		userID, role)
	return staffError(err)
}

// MarkEmailVerified records that the account's address is proven.
func (s *Store) MarkEmailVerified(ctx context.Context, userID string) error {
	return s.execOne(ctx,
		`UPDATE users SET email_verified_at = coalesce(email_verified_at, now()), updated_at = now() WHERE id = $1`,
		userID)
}

// TouchLogin records a successful sign-in.
func (s *Store) TouchLogin(ctx context.Context, userID string) error {
	return s.execOne(ctx, `UPDATE users SET last_login_at = now() WHERE id = $1`, userID)
}

// EnableMFA stores a confirmed TOTP secret (sealed) and replaces the
// account's recovery codes with codeHashes.
func (s *Store) EnableMFA(ctx context.Context, userID, sealedSecret string, codeHashes []string) error {
	return s.InTx(ctx, func(tx *Store) error {
		if err := tx.execOne(ctx,
			`UPDATE users SET mfa_secret = $2, mfa_enabled_at = now(), updated_at = now() WHERE id = $1`,
			userID, sealedSecret); err != nil {
			return err
		}
		return tx.ReplaceRecoveryCodes(ctx, userID, codeHashes)
	})
}

// UseTOTPStep records that the code for step was accepted. false means that
// step, or a later one, was already used: a replayed code.
func (s *Store) UseTOTPStep(ctx context.Context, userID string, step int64) (bool, error) {
	tag, err := s.db.Exec(ctx,
		`UPDATE users SET mfa_last_step = $2 WHERE id = $1 AND (mfa_last_step IS NULL OR mfa_last_step < $2)`,
		userID, step)
	return tag.RowsAffected() == 1, err
}

// DisableMFA removes the second factor and its recovery codes.
func (s *Store) DisableMFA(ctx context.Context, userID string) error {
	return s.InTx(ctx, func(tx *Store) error {
		if err := tx.execOne(ctx,
			`UPDATE users SET mfa_secret = NULL, mfa_enabled_at = NULL, mfa_last_step = NULL, updated_at = now() WHERE id = $1`,
			userID); err != nil {
			return err
		}
		_, err := tx.db.Exec(ctx, `DELETE FROM recovery_codes WHERE user_id = $1`, userID)
		return err
	})
}

// ReplaceRecoveryCodes swaps the account's recovery codes for new ones.
func (s *Store) ReplaceRecoveryCodes(ctx context.Context, userID string, codeHashes []string) error {
	return s.InTx(ctx, func(tx *Store) error {
		if _, err := tx.db.Exec(ctx, `DELETE FROM recovery_codes WHERE user_id = $1`, userID); err != nil {
			return err
		}
		_, err := tx.db.Exec(ctx,
			`INSERT INTO recovery_codes (user_id, code_hash) SELECT $1, unnest($2::text[])`, userID, codeHashes)
		return err
	})
}

// UseRecoveryCode spends one recovery code; false means it is unknown or
// already used.
func (s *Store) UseRecoveryCode(ctx context.Context, userID, codeHash string) (bool, error) {
	tag, err := s.db.Exec(ctx,
		`UPDATE recovery_codes SET used_at = now() WHERE user_id = $1 AND code_hash = $2 AND used_at IS NULL`,
		userID, codeHash)
	return tag.RowsAffected() == 1, err
}

// RecoveryCodesLeft counts the account's unused recovery codes.
func (s *Store) RecoveryCodesLeft(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.db.QueryRow(ctx,
		`SELECT count(*) FROM recovery_codes WHERE user_id = $1 AND used_at IS NULL`, userID).Scan(&n)
	return n, err
}

// ListStaff returns every platform staff account, by email.
func (s *Store) ListStaff(ctx context.Context) ([]*User, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+userColumns+` FROM users WHERE platform_role IS NOT NULL ORDER BY email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := s.scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// staffError maps the staff/member disjointness trigger to ErrStaffMember.
func staffError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23514" &&
		(strings.HasPrefix(pgErr.Message, "platform staff cannot") ||
			strings.HasPrefix(pgErr.Message, "an organization member cannot")) {
		return ErrStaffMember
	}
	return err
}

// SoleOwnerError refuses to delete an account that is the only owner of
// organizations other people belong to: they would be left without one.
type SoleOwnerError struct {
	Orgs []*Organization
}

func (e *SoleOwnerError) Error() string {
	return fmt.Sprintf("store: the only owner of %d organizations with other members", len(e.Orgs))
}

// DeleteAccount deletes an account for good: its sessions, factors and
// memberships go with it, the audit log keeps its id but not its address
// or where it acted from,
// and an organization it was the only member of is deleted too (purged
// after the grace period). It returns those organizations. It refuses with
// *SoleOwnerError while others depend on the account as their only owner.
func (s *Store) DeleteAccount(ctx context.Context, userID string) ([]*Organization, error) {
	var closed []*Organization
	err := s.InTx(ctx, func(tx *Store) error {
		// The organizations are locked, so nobody joins or leaves one while
		// this decides what becomes of it.
		rows, err := tx.db.Query(ctx,
			`SELECT `+prefixed("o.", orgColumns)+`, m.role,
			        (SELECT count(*) FROM memberships x WHERE x.org_id = o.id AND x.user_id <> m.user_id),
			        (SELECT count(*) FROM memberships x WHERE x.org_id = o.id AND x.user_id <> m.user_id AND x.role = $2)
			   FROM memberships m JOIN organizations o ON o.id = m.org_id
			  WHERE m.user_id = $1 AND o.deleted_at IS NULL
			  ORDER BY o.name FOR UPDATE OF o`, userID, RoleOwner)
		if err != nil {
			return err
		}
		type held struct {
			org          *Organization
			role         string
			others, owns int
		}
		all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (held, error) {
			var h held
			var err error
			h.org, err = scanOrg(r, &h.role, &h.others, &h.owns)
			return h, err
		})
		if err != nil {
			return err
		}
		refused := &SoleOwnerError{}
		for _, h := range all {
			switch {
			case h.others == 0:
				closed = append(closed, h.org)
			case h.role == RoleOwner && h.owns == 0:
				refused.Orgs = append(refused.Orgs, h.org)
			}
		}
		if len(refused.Orgs) > 0 {
			return refused
		}
		for i, o := range closed {
			if closed[i], err = tx.DeleteOrg(ctx, o.ID); err != nil {
				return err
			}
		}
		// The only change the audit log allows (migration 00021).
		if _, err := tx.db.Exec(ctx, `SELECT set_config('nexiq.audit_erase', 'on', true)`); err != nil {
			return err
		}
		if _, err := tx.db.Exec(ctx,
			`UPDATE audit_log SET actor_email = NULL, ip = NULL, user_agent = NULL
			  WHERE actor_id = $1 AND (actor_email IS NOT NULL OR ip IS NOT NULL OR user_agent IS NOT NULL)`,
			userID); err != nil {
			return err
		}
		return tx.execOne(ctx, `DELETE FROM users WHERE id = $1`, userID)
	})
	if err != nil {
		return nil, err
	}
	return closed, nil
}

// TermsAcceptance is one acceptance of the terms, recorded at signup.
type TermsAcceptance struct {
	OrgID      string    `json:"org_id"`
	Version    string    `json:"version"`
	AcceptedAt time.Time `json:"accepted_at"`
	IP         string    `json:"ip"`
}

// TermsAcceptancesOf lists an account's acceptances of the terms, newest first.
func (s *Store) TermsAcceptancesOf(ctx context.Context, userID string) ([]TermsAcceptance, error) {
	rows, err := s.db.Query(ctx,
		`SELECT org_id, version, accepted_at, ip FROM terms_acceptances WHERE user_id = $1 ORDER BY accepted_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TermsAcceptance, error) {
		var t TermsAcceptance
		err := r.Scan(&t.OrgID, &t.Version, &t.AcceptedAt, &t.IP)
		return t, err
	})
}
