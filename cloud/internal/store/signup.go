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

// Signup is a self-serve signup waiting for its email to be verified.
type Signup struct {
	ID           string
	Email        string
	Name         string
	PasswordHash string
	OrgName      string
	Slug         string
	Plan         string
	TermsVersion string
	IP           string
	UserAgent    string
	CreatedAt    time.Time
	ExpiresAt    time.Time
}

// CreateSignup records a signup and returns the token its verification
// link carries. It reserves the slug until it expires: ErrSlugTaken if an
// organization has it, had it, or another open signup reserved it. An
// earlier open signup from the same address is replaced.
func (s *Store) CreateSignup(ctx context.Context, in Signup, ttl time.Duration) (string, error) {
	token, hash, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	err = s.InTx(ctx, func(tx *Store) error {
		if _, err := tx.db.Exec(ctx,
			`DELETE FROM signups WHERE expires_at <= now() OR lower(email) = $1`, in.Email); err != nil {
			return err
		}
		ok, err := tx.SlugAvailable(ctx, in.Slug)
		if err != nil {
			return err
		}
		if !ok {
			return ErrSlugTaken
		}
		_, err = tx.db.Exec(ctx,
			`INSERT INTO signups (id, token_hash, email, name, password_hash, org_name, slug, plan, terms_version,
			                      ip, user_agent, expires_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, now() + $12::interval)`,
			ids.New("sgn"), hash, in.Email, in.Name, in.PasswordHash, in.OrgName, in.Slug, in.Plan, in.TermsVersion,
			in.IP, in.UserAgent, ttl)
		if isUniqueViolation(err) {
			return ErrSlugTaken
		}
		return err
	})
	return token, err
}

// TakeSignup spends a signup's verification token: the signup is removed
// and returned, once. ErrNotFound for an unknown, used or expired token.
func (s *Store) TakeSignup(ctx context.Context, token string) (*Signup, error) {
	x := &Signup{}
	err := s.db.QueryRow(ctx,
		`DELETE FROM signups WHERE token_hash = $1 AND expires_at > now()
		 RETURNING id, email, name, password_hash, org_name, slug, plan, terms_version, ip, user_agent,
		           created_at, expires_at`, auth.HashToken(token),
	).Scan(&x.ID, &x.Email, &x.Name, &x.PasswordHash, &x.OrgName, &x.Slug, &x.Plan, &x.TermsVersion, &x.IP,
		&x.UserAgent, &x.CreatedAt, &x.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return x, err
}

// RecordTermsAcceptance keeps evidence that a user accepted a version of
// the terms for an organization.
func (s *Store) RecordTermsAcceptance(ctx context.Context, orgID, userID, version, ip, userAgent string) error {
	_, err := s.db.Exec(ctx,
		`INSERT INTO terms_acceptances (id, org_id, user_id, version, ip, user_agent) VALUES ($1, $2, $3, $4, $5, $6)`,
		ids.New("trm"), orgID, userID, version, ip, userAgent)
	return err
}

// PurgeSignups deletes signups that expired before cutoff, unverified.
func (s *Store) PurgeSignups(ctx context.Context, cutoff time.Time) (int64, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM signups WHERE expires_at < $1`, cutoff)
	return tag.RowsAffected(), err
}
