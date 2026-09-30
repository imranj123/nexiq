package api

import (
	"context"
	"time"

	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/mail"
	"github.com/nexiq/signage/cloud/internal/store"
)

type metaKey struct{}

// reqMeta is what the audit trail notes about a request beyond its caller.
type reqMeta struct {
	userAgent string
}

func requestMeta(ctx context.Context) reqMeta {
	m, _ := ctx.Value(metaKey{}).(reqMeta)
	return m
}

// clientIP is the request's client address, or "" when unknown.
func clientIP(ctx context.Context) string {
	if a := httpx.ClientIP(ctx); a.IsValid() {
		return a.String()
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// entry fills the request's part of an audit entry.
func entry(ctx context.Context, orgID, action, targetType, targetID string, details map[string]any) store.AuditEntry {
	return store.AuditEntry{
		OrgID: orgID, Action: action, TargetType: targetType, TargetID: targetID,
		IP: clientIP(ctx), UserAgent: truncate(requestMeta(ctx).userAgent, 512),
		RequestID: httpx.RequestID(ctx), Details: details,
	}
}

// audit records an action by the caller in the caller's organization (or on
// the platform), failing the request if the trail cannot be written.
func (s *server) audit(ctx context.Context, action, targetType, targetID string, details map[string]any) error {
	return s.auditIn(ctx, s.store, caller(ctx).OrgID(), action, targetType, targetID, details)
}

// auditIn records an action by the caller concerning orgID, through tx.
func (s *server) auditIn(ctx context.Context, tx *store.Store, orgID, action, targetType, targetID string, details map[string]any) error {
	e := entry(ctx, orgID, action, targetType, targetID, details)
	c := caller(ctx)
	if u := c.User(); u != nil {
		e.ActorID, e.ActorEmail, e.ActorType = u.ID, u.Email, store.ActorUser
		if u.IsStaff() {
			e.ActorType = store.ActorStaff
		}
		if c.Support != nil {
			e.SupportSessionID = c.Support.ID
		}
	} else {
		e.ActorType = store.ActorAnonymous
	}
	return tx.Audit(ctx, e)
}

// auditAs records an action by an account that has no session yet (the
// sign-in flows). A failure is logged, not fatal to the sign-in.
func (s *server) auditAs(ctx context.Context, u *store.User, orgID, action, targetType, targetID string, details map[string]any) {
	e := entry(ctx, orgID, action, targetType, targetID, details)
	e.ActorID, e.ActorEmail, e.ActorType = u.ID, u.Email, store.ActorUser
	if u.IsStaff() {
		e.ActorType = store.ActorStaff
	}
	if err := s.store.Audit(ctx, e); err != nil {
		s.log.ErrorContext(ctx, "audit", "action", action, "err", err)
	}
}

// securityNotice tells an account about a change to its security settings.
func (s *server) securityNotice(ctx context.Context, u *store.User, event string) {
	err := s.mail.Enqueue(ctx, s.store, mail.Message{To: u.Email, Template: mail.SecurityNotice, Data: map[string]string{
		"name": displayName(u), "event": event, "when": time.Now().UTC().Format("2 Jan 2006 15:04 MST"),
		"action_url": s.hosts.URL("app", "/forgot-password"),
	}})
	if err != nil {
		s.log.ErrorContext(ctx, "security notice", "err", err)
	}
}

func displayName(u *store.User) string {
	if u.Name != "" {
		return u.Name
	}
	return u.Email
}
