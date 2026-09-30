package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/ids"
)

// Session scopes: what a session may be used for.
const (
	// ScopePlatform: staff, on the platform console.
	ScopePlatform = "platform"
	// ScopeAccount: signed in, no organization yet; only enough to pick one.
	ScopeAccount = "account"
	// ScopeOrg: acting in one organization.
	ScopeOrg = "org"
)

// Session kinds: how the token travels.
const (
	KindWeb    = "web"    // a host-only cookie
	KindMobile = "mobile" // a bearer token
)

// Session is a signed-in session. Web sessions are valid only on Host.
type Session struct {
	ID               string        `json:"id"`
	UserID           string        `json:"user_id"`
	Scope            string        `json:"scope"`
	Kind             string        `json:"kind"`
	OrgID            string        `json:"org_id,omitempty"`
	Host             string        `json:"host,omitempty"`
	SupportSessionID string        `json:"support_session_id,omitempty"`
	MFAAt            *time.Time    `json:"mfa_at,omitempty"`
	UserAgent        string        `json:"user_agent"`
	IP               string        `json:"ip"`
	IdleTimeout      time.Duration `json:"-"`
	CreatedAt        time.Time     `json:"created_at"`
	LastSeenAt       time.Time     `json:"last_seen_at"`
	IdleExpiresAt    time.Time     `json:"idle_expires_at"`
	ExpiresAt        time.Time     `json:"expires_at"`
}

// NewSession describes a session to create.
type NewSession struct {
	UserID           string
	Scope            string
	Kind             string
	OrgID            string
	Host             string
	SupportSessionID string
	MFAAt            *time.Time
	// Idle ends the session after this long unused; TTL ends it regardless.
	Idle, TTL time.Duration
	UserAgent string
	IP        string
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// CreateSession records a session and returns the token for the client,
// which is stored only as a hash.
func (s *Store) CreateSession(ctx context.Context, n NewSession) (string, *Session, error) {
	token, hash, err := auth.NewToken()
	if err != nil {
		return "", nil, err
	}
	if len(n.UserAgent) > 512 {
		n.UserAgent = n.UserAgent[:512]
	}
	sess, err := scanSession(s.db.QueryRow(ctx,
		`INSERT INTO sessions (id, user_id, token_hash, scope, kind, org_id, host, support_session_id, mfa_at,
		                       idle_timeout, idle_expires_at, expires_at, user_agent, ip)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::interval, now() + $10::interval, now() + $11::interval, $12, $13)
		 RETURNING `+sessionColumns,
		ids.New("sess"), n.UserID, hash, n.Scope, n.Kind, nullable(n.OrgID), nullable(n.Host),
		nullable(n.SupportSessionID), n.MFAAt, n.Idle, n.TTL, n.UserAgent, n.IP))
	if err != nil {
		return "", nil, err
	}
	return token, sess, nil
}

const sessionColumns = `id, user_id, scope, kind, coalesce(org_id, ''), coalesce(host, ''),
	coalesce(support_session_id, ''), mfa_at, user_agent, ip, idle_timeout, created_at, last_seen_at,
	idle_expires_at, expires_at`

func scanSession(row rowScanner) (*Session, error) {
	x := &Session{}
	err := row.Scan(&x.ID, &x.UserID, &x.Scope, &x.Kind, &x.OrgID, &x.Host, &x.SupportSessionID, &x.MFAAt,
		&x.UserAgent, &x.IP, &x.IdleTimeout, &x.CreatedAt, &x.LastSeenAt, &x.IdleExpiresAt, &x.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return x, err
}

// Resolved is everything a request needs to know about its session: the
// account, and for an org session the organization and the caller's role
// there — from the membership, or from the support session it runs under.
type Resolved struct {
	Session    *Session
	User       *User
	Org        *Organization   // org sessions only
	Membership *Membership     // a member's org session
	Support    *SupportSession // a support session
}

// Role is the caller's role in the session's organization, "" if none.
func (r *Resolved) Role() string {
	switch {
	case r.Support != nil:
		return r.Support.Access
	case r.Membership != nil:
		return r.Membership.Role
	}
	return ""
}

// sessionSlide limits how often a busy session's idle expiry is written.
const sessionSlide = time.Minute

// ResolveSession looks a live session up by its raw token. A session past
// either expiry, an org session whose membership is gone, and one whose
// support session has ended are all ErrNotFound. Using the session slides
// its idle expiry.
func (s *Store) ResolveSession(ctx context.Context, token string) (*Resolved, error) {
	r := &Resolved{}
	var (
		orgID, supportID                    *string
		mRole                               *string
		mWorkspaces                         []string
		mCreated                            *time.Time
		supStaff, supReason, supAccess      *string
		supStarted, supExpires, supEnded    *time.Time
		sessID, sessUser, sessScope, sessKd string
	)
	sess := &Session{}
	user := &User{}
	var role, secret, host *string
	err := s.db.QueryRow(ctx,
		`SELECT s.id, s.user_id, s.scope, s.kind, s.org_id, s.host, s.support_session_id, s.mfa_at, s.user_agent,
		        s.ip, s.idle_timeout, s.created_at, s.last_seen_at, s.idle_expires_at, s.expires_at,
		        u.id, u.email, u.password_hash, u.name, u.status, u.platform_role, u.email_verified_at,
		        u.mfa_secret, u.mfa_enabled_at, u.password_changed_at, u.last_login_at, u.created_at,
		        m.role, m.workspace_ids, m.created_at,
		        ss.staff_id, ss.reason, ss.access, ss.started_at, ss.expires_at, ss.ended_at
		 FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 LEFT JOIN memberships m ON m.org_id = s.org_id AND m.user_id = s.user_id
		 LEFT JOIN support_sessions ss ON ss.id = s.support_session_id
		 WHERE s.token_hash = $1 AND s.expires_at > now() AND s.idle_expires_at > now()`,
		auth.HashToken(token),
	).Scan(&sessID, &sessUser, &sessScope, &sessKd, &orgID, &host, &supportID, &sess.MFAAt, &sess.UserAgent,
		&sess.IP, &sess.IdleTimeout, &sess.CreatedAt, &sess.LastSeenAt, &sess.IdleExpiresAt, &sess.ExpiresAt,
		&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.Status, &role, &user.EmailVerifiedAt,
		&secret, &user.MFAEnabledAt, &user.PasswordChangedAt, &user.LastLoginAt, &user.CreatedAt,
		&mRole, &mWorkspaces, &mCreated,
		&supStaff, &supReason, &supAccess, &supStarted, &supExpires, &supEnded)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sess.ID, sess.UserID, sess.Scope, sess.Kind = sessID, sessUser, sessScope, sessKd
	sess.OrgID, sess.Host, sess.SupportSessionID = deref(orgID), deref(host), deref(supportID)
	user.PlatformRole, user.MFASecret = deref(role), deref(secret)
	r.Session, r.User = sess, user

	if orgID != nil {
		// Its own lookup, so the organization has every column (billing
		// included) without a nullable copy of each here.
		switch r.Org, err = s.OrgByID(ctx, *orgID); {
		case errors.Is(err, ErrNotFound):
			r.Org = nil
		case err != nil:
			return nil, err
		}
	}
	if supportID != nil {
		if supEnded != nil || supExpires == nil || !supExpires.After(time.Now()) {
			return nil, ErrNotFound
		}
		r.Support = &SupportSession{
			ID: *supportID, OrgID: sess.OrgID, StaffID: deref(supStaff),
			Reason: deref(supReason), Access: deref(supAccess), StartedAt: *supStarted, ExpiresAt: *supExpires,
		}
	} else if mRole != nil {
		r.Membership = &Membership{OrgID: sess.OrgID, UserID: user.ID, Role: *mRole, WorkspaceIDs: mWorkspaces}
		if mCreated != nil {
			r.Membership.CreatedAt = *mCreated
		}
	}
	if sess.Scope == ScopeOrg && r.Support == nil && r.Membership == nil {
		// Removed from the organization since signing in.
		return nil, ErrNotFound
	}

	if time.Since(sess.LastSeenAt) > sessionSlide {
		if _, err := s.db.Exec(ctx,
			`UPDATE sessions SET last_seen_at = now(), idle_expires_at = least(now() + idle_timeout, expires_at)
			 WHERE id = $1`, sess.ID); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// DeleteSession revokes a session by its raw token.
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, auth.HashToken(token))
	return err
}

// DeleteUserSession revokes one of an account's sessions by id.
func (s *Store) DeleteUserSession(ctx context.Context, userID, id string) error {
	return s.execOne(ctx, `DELETE FROM sessions WHERE user_id = $1 AND id = $2`, userID, id)
}

// DeleteUserSessions revokes every session of an account except keepID
// (empty: all of them) and returns how many ended.
func (s *Store) DeleteUserSessions(ctx context.Context, userID, keepID string) (int64, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND id <> $2`, userID, keepID)
	return tag.RowsAffected(), err
}

// ListUserSessions returns an account's live sessions, most recently used
// first.
func (s *Store) ListUserSessions(ctx context.Context, userID string) ([]*Session, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+sessionColumns+` FROM sessions
		 WHERE user_id = $1 AND expires_at > now() AND idle_expires_at > now()
		 ORDER BY last_seen_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Session, error) { return scanSession(r) })
}

// PurgeExpiredSessions deletes sessions past either expiry, and sign-in
// challenges, handoff codes and email tokens past theirs.
func (s *Store) PurgeExpiredSessions(ctx context.Context) (int64, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now() OR idle_expires_at < now()`)
	if err != nil {
		return 0, err
	}
	for _, q := range []string{
		`DELETE FROM login_challenges WHERE expires_at < now()`,
		`DELETE FROM handoff_codes WHERE expires_at < now() - interval '1 day'`,
		`DELETE FROM email_tokens WHERE expires_at < now() - interval '1 day'`,
	} {
		if _, err := s.db.Exec(ctx, q); err != nil {
			return 0, err
		}
	}
	return tag.RowsAffected(), nil
}
