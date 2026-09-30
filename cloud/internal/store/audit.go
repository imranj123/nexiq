package store

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Audit actor types.
const (
	ActorUser      = "user"
	ActorStaff     = "staff"
	ActorSystem    = "system"
	ActorAnonymous = "anonymous"
)

// AuditEntry is one line of the audit trail.
type AuditEntry struct {
	ID               int64          `json:"id"`
	At               time.Time      `json:"at"`
	OrgID            string         `json:"org_id,omitempty"`
	ActorType        string         `json:"actor_type"`
	ActorID          string         `json:"actor_id,omitempty"`
	ActorEmail       string         `json:"actor_email,omitempty"`
	SupportSessionID string         `json:"support_session_id,omitempty"`
	Action           string         `json:"action"`
	TargetType       string         `json:"target_type,omitempty"`
	TargetID         string         `json:"target_id,omitempty"`
	IP               string         `json:"ip,omitempty"`
	UserAgent        string         `json:"user_agent,omitempty"`
	RequestID        string         `json:"request_id,omitempty"`
	Details          map[string]any `json:"details,omitempty"`
}

// Audit appends an entry to the trail.
func (s *Store) Audit(ctx context.Context, e AuditEntry) error {
	details := e.Details
	if details == nil {
		details = map[string]any{}
	}
	b, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx,
		`INSERT INTO audit_log (org_id, actor_type, actor_id, actor_email, support_session_id, action,
		                        target_type, target_id, ip, user_agent, request_id, details)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		nullable(e.OrgID), e.ActorType, nullable(e.ActorID), nullable(e.ActorEmail), nullable(e.SupportSessionID),
		e.Action, nullable(e.TargetType), nullable(e.TargetID), nullable(e.IP), nullable(e.UserAgent),
		nullable(e.RequestID), b)
	return err
}

// AuditFilter narrows an audit search. Every field is optional.
type AuditFilter struct {
	OrgID   string
	ActorID string
	// Action matches exactly, or as a prefix when it ends in ".".
	Action string
	// TargetTypes keeps entries about these kinds of thing; empty keeps all.
	TargetTypes []string
	From        time.Time
	To          time.Time
}

// AuditPage lists entries newest first, after cursor (the last id seen).
func (s *Store) AuditPage(ctx context.Context, f AuditFilter, after *Cursor, limit int) ([]*AuditEntry, *Cursor, error) {
	var before int64 = 1<<63 - 1
	if after != nil {
		n, err := strconv.ParseInt(after.ID, 10, 64)
		if err != nil {
			return nil, nil, ErrBadCursor
		}
		before = n
	}
	var from, to any
	if !f.From.IsZero() {
		from = f.From
	}
	if !f.To.IsZero() {
		to = f.To
	}
	rows, err := s.db.Query(ctx,
		`SELECT id, at, coalesce(org_id, ''), actor_type, coalesce(actor_id, ''), coalesce(actor_email, ''),
		        coalesce(support_session_id, ''), action, coalesce(target_type, ''), coalesce(target_id, ''),
		        coalesce(ip, ''), coalesce(user_agent, ''), coalesce(request_id, ''), details
		 FROM audit_log
		 WHERE id < $1
		   AND ($2 = '' OR org_id = $2)
		   AND ($3 = '' OR actor_id = $3)
		   AND ($4 = '' OR action = $4 OR (right($4, 1) = '.' AND starts_with(action, $4)))
		   AND ($5::timestamptz IS NULL OR at >= $5)
		   AND ($6::timestamptz IS NULL OR at < $6)
		   AND (cardinality($8::text[]) = 0 OR target_type = ANY($8))
		 ORDER BY id DESC LIMIT $7`,
		before, f.OrgID, f.ActorID, f.Action, from, to, limit+1, append([]string{}, f.TargetTypes...))
	if err != nil {
		return nil, nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*AuditEntry, error) {
		e := &AuditEntry{}
		err := r.Scan(&e.ID, &e.At, &e.OrgID, &e.ActorType, &e.ActorID, &e.ActorEmail, &e.SupportSessionID,
			&e.Action, &e.TargetType, &e.TargetID, &e.IP, &e.UserAgent, &e.RequestID, &e.Details)
		return e, err
	})
	if err != nil {
		return nil, nil, err
	}
	all, next := page(all, limit, func(e *AuditEntry) Cursor { return Cursor{ID: strconv.FormatInt(e.ID, 10)} })
	return all, next, nil
}

// PurgeAudit deletes entries older than keep: the retention policy, and the
// only deletion the audit log allows.
func (s *Store) PurgeAudit(ctx context.Context, keep time.Duration) (int64, error) {
	var n int64
	err := s.InTx(ctx, func(tx *Store) error {
		if _, err := tx.db.Exec(ctx, `SELECT set_config('nexiq.audit_purge', 'on', true)`); err != nil {
			return err
		}
		tag, err := tx.db.Exec(ctx, `DELETE FROM audit_log WHERE at < now() - $1::interval`, keep)
		n = tag.RowsAffected()
		return err
	})
	return n, err
}
