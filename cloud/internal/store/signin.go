package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/ids"
)

// Challenge purposes.
const (
	ChallengeVerify = "verify" // prove an existing second factor
	ChallengeEnroll = "enroll" // set one up before the session is granted
)

// MaxChallengeAttempts is how many wrong codes end a challenge.
const MaxChallengeAttempts = 5

// Challenge is a sign-in waiting for its second factor. It carries what the
// session will be once the code checks out.
type Challenge struct {
	ID            string
	UserID        string
	Purpose       string
	Scope         string
	Kind          string
	OrgID         string
	Host          string
	PendingSecret string // sealed; enrollment only
	Attempts      int
	ExpiresAt     time.Time
}

// CreateChallenge records a pending sign-in and returns its token.
func (s *Store) CreateChallenge(ctx context.Context, c Challenge, ttl time.Duration) (string, error) {
	token, hash, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	_, err = s.db.Exec(ctx,
		`INSERT INTO login_challenges (id, token_hash, user_id, purpose, scope, kind, org_id, host, pending_secret, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now() + $10::interval)`,
		ids.New("chal"), hash, c.UserID, c.Purpose, c.Scope, c.Kind, nullable(c.OrgID), nullable(c.Host),
		nullable(c.PendingSecret), ttl)
	return token, err
}

// ChallengeByToken returns a live challenge: unexpired, with attempts left.
func (s *Store) ChallengeByToken(ctx context.Context, token string) (*Challenge, error) {
	c := &Challenge{}
	var org, host, secret *string
	err := s.db.QueryRow(ctx,
		`SELECT id, user_id, purpose, scope, kind, org_id, host, pending_secret, attempts, expires_at
		 FROM login_challenges WHERE token_hash = $1 AND expires_at > now() AND attempts < $2`,
		auth.HashToken(token), MaxChallengeAttempts,
	).Scan(&c.ID, &c.UserID, &c.Purpose, &c.Scope, &c.Kind, &org, &host, &secret, &c.Attempts, &c.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	c.OrgID, c.Host, c.PendingSecret = deref(org), deref(host), deref(secret)
	return c, err
}

// SetChallengeSecret stores the sealed secret an enrollment is confirming.
func (s *Store) SetChallengeSecret(ctx context.Context, id, sealed string) error {
	return s.execOne(ctx, `UPDATE login_challenges SET pending_secret = $2 WHERE id = $1`, id, sealed)
}

// ChallengeFailed counts a wrong code against the challenge.
func (s *Store) ChallengeFailed(ctx context.Context, id string) error {
	_, err := s.db.Exec(ctx, `UPDATE login_challenges SET attempts = attempts + 1 WHERE id = $1`, id)
	return err
}

// DeleteChallenge ends a challenge once it produced a session. false means
// another request completed it first.
func (s *Store) DeleteChallenge(ctx context.Context, id string) (bool, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM login_challenges WHERE id = $1`, id)
	return tag.RowsAffected() == 1, err
}

// Handoff carries a sign-in to another host: from app. to an organization's
// host, or from the platform console into a support session.
type Handoff struct {
	UserID           string
	OrgID            string
	Host             string
	SupportSessionID string
	MFAAt            *time.Time
}

// CreateHandoff records a one-time code, valid on h.Host for ttl.
func (s *Store) CreateHandoff(ctx context.Context, h Handoff, ttl time.Duration) (string, error) {
	code, hash, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	_, err = s.db.Exec(ctx,
		`INSERT INTO handoff_codes (code_hash, user_id, org_id, host, support_session_id, mfa_at, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6, now() + $7::interval)`,
		hash, h.UserID, h.OrgID, h.Host, nullable(h.SupportSessionID), h.MFAAt, ttl)
	return code, err
}

// RedeemHandoff spends a code on the host it was issued for. Each code
// works once.
func (s *Store) RedeemHandoff(ctx context.Context, code, host string) (*Handoff, error) {
	h := &Handoff{}
	var support *string
	err := s.db.QueryRow(ctx,
		`UPDATE handoff_codes SET used_at = now()
		 WHERE code_hash = $1 AND host = $2 AND used_at IS NULL AND expires_at > now()
		 RETURNING user_id, org_id, host, support_session_id, mfa_at`,
		auth.HashToken(code), host).Scan(&h.UserID, &h.OrgID, &h.Host, &support, &h.MFAAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	h.SupportSessionID = deref(support)
	return h, err
}

// Email token purposes.
const (
	TokenVerifyEmail   = "verify_email"
	TokenResetPassword = "reset_password"
)

// EmailToken is a mailed, single-use token.
type EmailToken struct {
	Purpose string
	UserID  string
	Email   string
}

// CreateEmailToken issues a token for purpose, replacing the account's
// earlier unused ones for the same purpose.
func (s *Store) CreateEmailToken(ctx context.Context, purpose, userID, email string, ttl time.Duration) (string, error) {
	token, hash, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	err = s.InTx(ctx, func(tx *Store) error {
		if _, err := tx.db.Exec(ctx,
			`DELETE FROM email_tokens WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL`, userID, purpose); err != nil {
			return err
		}
		_, err := tx.db.Exec(ctx,
			`INSERT INTO email_tokens (token_hash, purpose, user_id, email, expires_at)
			 VALUES ($1, $2, $3, $4, now() + $5::interval)`, hash, purpose, userID, email, ttl)
		return err
	})
	return token, err
}

// UseEmailToken spends a token for purpose. It fails for an unknown,
// expired or used token, or one issued for an address the account no longer
// has.
func (s *Store) UseEmailToken(ctx context.Context, purpose, token string) (*EmailToken, error) {
	t := &EmailToken{Purpose: purpose}
	err := s.db.QueryRow(ctx,
		`UPDATE email_tokens e SET used_at = now()
		 FROM users u
		 WHERE e.token_hash = $1 AND e.purpose = $2 AND e.used_at IS NULL AND e.expires_at > now()
		   AND u.id = e.user_id AND lower(u.email) = lower(e.email)
		 RETURNING e.user_id, e.email`, auth.HashToken(token), purpose).Scan(&t.UserID, &t.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return t, err
}
