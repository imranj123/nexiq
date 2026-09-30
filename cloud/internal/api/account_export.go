package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/store"
)

// exportActivityLimit caps the audit entries in an export. The log keeps
// two years; this is plenty for anyone but a busy robot.
const exportActivityLimit = 5000

// AccountExport is everything NEXIQ holds about an account itself (GDPR
// articles 15 and 20). An organization's content belongs to the
// organization, and its admins export it.
type AccountExport struct {
	ExportedAt       time.Time               `json:"exported_at"`
	Account          ExportAccount           `json:"account"`
	Memberships      []ExportMembership      `json:"memberships"`
	Sessions         []ExportSession         `json:"sessions"`
	TermsAcceptances []store.TermsAcceptance `json:"terms_acceptances"`
	Activity         []ExportActivity        `json:"activity" doc:"What the account did, from the audit log: the last two years, newest first, up to 5,000 entries."`
}

// ExportAccount is the account's own record.
type ExportAccount struct {
	ID                string     `json:"id"`
	Email             string     `json:"email"`
	Name              string     `json:"name"`
	CreatedAt         time.Time  `json:"created_at"`
	EmailVerifiedAt   *time.Time `json:"email_verified_at,omitempty"`
	LastLoginAt       *time.Time `json:"last_login_at,omitempty"`
	PasswordChangedAt time.Time  `json:"password_changed_at"`
	SecondFactor      bool       `json:"second_factor" doc:"Whether an authenticator is set up. The secret itself is never exported."`
}

// ExportMembership is one organization the account belongs to.
type ExportMembership struct {
	OrgID string `json:"org_id"`
	Org   string `json:"org"`
	Slug  string `json:"slug"`
	Role  string `json:"role"`
}

// ExportSession is one signed-in device or browser.
type ExportSession struct {
	Kind       string    `json:"kind"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	IP         string    `json:"ip"`
	UserAgent  string    `json:"user_agent"`
}

// ExportActivity is one thing the account did.
type ExportActivity struct {
	At         time.Time      `json:"at"`
	OrgID      string         `json:"org_id,omitempty"`
	Action     string         `json:"action"`
	TargetType string         `json:"target_type,omitempty"`
	TargetID   string         `json:"target_id,omitempty"`
	IP         string         `json:"ip,omitempty"`
	Details    map[string]any `json:"details,omitempty"`
}

type accountExportOut struct {
	ContentDisposition string `header:"Content-Disposition"`
	Body               AccountExport
}

func (s *server) registerAccountExport(api huma.API) {
	huma.Register(api, operation("export-account", http.MethodGet, "/v1/account/export",
		"Download the account's data", "account",
		withDescription("Everything NEXIQ holds about the account itself, as JSON: the profile, memberships, "+
			"sessions, terms accepted and the account's activity.")), s.exportAccount)
}

func (s *server) exportAccount(ctx context.Context, _ *struct{}) (*accountExportOut, error) {
	u := caller(ctx).User()
	out := AccountExport{
		ExportedAt: time.Now().UTC(),
		Account: ExportAccount{
			ID: u.ID, Email: u.Email, Name: u.Name, CreatedAt: u.CreatedAt, EmailVerifiedAt: u.EmailVerifiedAt,
			LastLoginAt: u.LastLoginAt, PasswordChangedAt: u.PasswordChangedAt, SecondFactor: u.MFAEnabled(),
		},
		Memberships: []ExportMembership{}, Sessions: []ExportSession{}, Activity: []ExportActivity{},
	}
	orgs, err := s.store.OrgsOfUser(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	for _, o := range orgs {
		out.Memberships = append(out.Memberships, ExportMembership{OrgID: o.Org.ID, Org: o.Org.Name, Slug: o.Org.Slug, Role: o.Role})
	}
	sessions, err := s.store.ListUserSessions(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	for _, x := range sessions {
		out.Sessions = append(out.Sessions, ExportSession{
			Kind: x.Kind, CreatedAt: x.CreatedAt, LastSeenAt: x.LastSeenAt, ExpiresAt: x.ExpiresAt, IP: x.IP, UserAgent: x.UserAgent,
		})
	}
	if out.TermsAcceptances, err = s.store.TermsAcceptancesOf(ctx, u.ID); err != nil {
		return nil, err
	}
	var cursor *store.Cursor
	for len(out.Activity) < exportActivityLimit {
		page, next, err := s.store.AuditPage(ctx, store.AuditFilter{ActorID: u.ID}, cursor, min(500, exportActivityLimit-len(out.Activity)))
		if err != nil {
			return nil, err
		}
		for _, e := range page {
			out.Activity = append(out.Activity, ExportActivity{
				At: e.At, OrgID: e.OrgID, Action: e.Action, TargetType: e.TargetType, TargetID: e.TargetID, IP: e.IP, Details: e.Details,
			})
		}
		if next == nil {
			break
		}
		cursor = next
	}
	return &accountExportOut{
		ContentDisposition: `attachment; filename="nexiq-account-` + out.ExportedAt.Format("2006-01-02") + `.json"`,
		Body:               out,
	}, nil
}
