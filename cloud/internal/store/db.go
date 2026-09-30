package store

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// dbtx is what queries run on: the pool, or one transaction.
type dbtx interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// InTx runs fn with a Store whose queries share one transaction, committed
// when fn returns nil. Inside a transaction already, fn joins it.
func (s *Store) InTx(ctx context.Context, fn func(tx *Store) error) error {
	if s.tx != nil {
		return fn(s)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(&Store{pool: s.pool, tenant: s.tenant, db: tx, tx: tx})
	})
}

// inOrg runs fn with a Store whose queries share a transaction that sees
// only orgID's rows: row-level security (migration 00010) filters on the
// transaction-local app.org_id, so a query that forgets its own org filter
// still cannot reach another tenant. Inside a transaction already, fn joins
// it (and the platform scope of that transaction still applies).
func (s *Store) inOrg(ctx context.Context, orgID string, fn func(o *Store) error) error {
	if orgID == "" {
		return ErrNotFound
	}
	scope := func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT set_config('app.org_id', $1, true)`, orgID)
		return err
	}
	if s.tx != nil {
		if err := scope(s.tx); err != nil {
			return err
		}
		return fn(s)
	}
	pool := s.tenant
	if pool == nil {
		pool = s.pool
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := scope(tx); err != nil {
			return err
		}
		return fn(&Store{pool: s.pool, tenant: s.tenant, db: tx, tx: tx})
	})
}

// Tx is the transaction this Store runs in, or nil. Job queues insert jobs
// through it so they commit, or not, with the data they refer to.
func (s *Store) Tx() pgx.Tx { return s.tx }

// prefixed qualifies each column of a comma-separated list with p ("o.").
func prefixed(p, columns string) string {
	parts := strings.Split(columns, ",")
	for i, c := range parts {
		parts[i] = p + strings.TrimSpace(c)
	}
	return strings.Join(parts, ", ")
}
