// Package db owns the PostgreSQL connection pool and schema migrations.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Options tune a pool. The zero value is fine for tools and tests.
type Options struct {
	// MaxConns caps the pool; 0 means 10.
	MaxConns int32
	// AppName is reported to Postgres as application_name, which shows up in
	// pg_stat_activity and in slow-query logs.
	AppName string
	// Tracer instruments every query (OpenTelemetry in production).
	Tracer pgx.QueryTracer
	// Platform marks every connection with app.scope=platform, which the
	// row-level security policies let see every organization's rows.
	// Without it a connection sees only the organization a transaction
	// names in app.org_id — and nothing when none is named.
	Platform bool
}

// ScopeSetting is the connection setting that makes a pool a platform pool.
const ScopeSetting = "app.scope"

// Open connects a pool to url and verifies the connection.
func Open(ctx context.Context, url string, opts Options) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 10
	if opts.MaxConns > 0 {
		cfg.MaxConns = opts.MaxConns
	}
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnLifetimeJitter = 5 * time.Minute
	cfg.MaxConnIdleTime = 10 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second
	if opts.AppName != "" {
		cfg.ConnConfig.RuntimeParams["application_name"] = opts.AppName
	}
	if opts.Tracer != nil {
		cfg.ConnConfig.Tracer = opts.Tracer
	}
	if opts.Platform {
		cfg.ConnConfig.RuntimeParams[ScopeSetting] = "platform"
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// ErrPrivilegedRole means the database login bypasses row-level security.
var ErrPrivilegedRole = errors.New("the database login bypasses row-level security")

// CheckRole fails with ErrPrivilegedRole when the pool's login is a
// superuser or has BYPASSRLS: Postgres then ignores every tenant policy, and
// the isolation they add is silently gone.
func CheckRole(ctx context.Context, pool *pgxpool.Pool) error {
	var name string
	var super, bypass bool
	err := pool.QueryRow(ctx,
		`SELECT rolname, rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`,
	).Scan(&name, &super, &bypass)
	if err != nil {
		return err
	}
	if super || bypass {
		return fmt.Errorf("%w: connect as a role without SUPERUSER or BYPASSRLS, not %q "+
			"(see deploy/README.md, \"Database roles\")", ErrPrivilegedRole, name)
	}
	return nil
}
