package db

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// migrateLockID is the session advisory lock held for a whole migration run
// ("nexiq-mg" in ASCII). Every NEXIQ migrator takes the same key.
const migrateLockID int64 = 0x6e657869712d6d67

// ErrSchemaBehind means the database lacks migrations this build needs.
var ErrSchemaBehind = errors.New("database schema is behind this release")

// Migrate brings the schema up to date: NEXIQ's own migrations, then the
// tables River's job queue needs. A session advisory lock is held for the
// whole run, so replicas, a Helm hook and an operator racing each other apply
// every migration exactly once.
func Migrate(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrate: connect: %w", err)
	}
	// The lock lives on a connection taken out of the pool: closing it
	// releases the lock even if the unlock were never sent.
	lockConn := conn.Hijack()
	defer func() { _ = lockConn.Close(context.WithoutCancel(ctx)) }()
	// Poll rather than block in pg_advisory_lock: a session blocked in a
	// statement holds a snapshot, and CREATE INDEX CONCURRENTLY in the
	// running migration waits for every older snapshot — a deadlock Postgres
	// cannot see. Between polls a waiter is idle and holds none.
	for {
		var locked bool
		if err := lockConn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", migrateLockID).Scan(&locked); err != nil {
			return fmt.Errorf("migrate: take the migration lock: %w", err)
		}
		if locked {
			break
		}
		select {
		case <-time.After(250 * time.Millisecond):
		case <-ctx.Done():
			return fmt.Errorf("migrate: waiting for another migration: %w", ctx.Err())
		}
	}

	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, sub)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	for _, r := range results {
		log.InfoContext(ctx, "applied migration",
			"version", r.Source.Version, "name", path.Base(r.Source.Path), "duration", r.Duration)
	}

	migrator, err := rivermigrate.New(riverpgxv5.New(pool), &rivermigrate.Config{Logger: log})
	if err != nil {
		return fmt.Errorf("migrate river: %w", err)
	}
	res, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil)
	if err != nil {
		return fmt.Errorf("migrate river: %w", err)
	}
	for _, v := range res.Versions {
		log.InfoContext(ctx, "applied river migration", "version", v.Version, "name", v.Name, "duration", v.Duration)
	}
	return nil
}

// CheckSchema returns an ErrSchemaBehind error when the database lacks a
// migration this build needs. A database that is ahead passes: migrations are
// expand/contract, so the previous release keeps running during a rollback.
// It only reads, so readiness probes may call it.
func CheckSchema(ctx context.Context, pool *pgxpool.Pool) error {
	want, err := latestVersion()
	if err != nil {
		return err
	}
	var have int64
	err = pool.QueryRow(ctx,
		`SELECT COALESCE(max(version_id), 0) FROM goose_db_version WHERE is_applied`).Scan(&have)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42P01" { // undefined_table
		return fmt.Errorf("%w: the database has never been migrated; run `nexiq-cloud migrate`", ErrSchemaBehind)
	}
	if err != nil {
		return err
	}
	if have < want {
		return fmt.Errorf("%w: it is at version %d and this release needs %d; run `nexiq-cloud migrate`",
			ErrSchemaBehind, have, want)
	}

	migrator, err := rivermigrate.New(riverpgxv5.New(pool), &rivermigrate.Config{Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		return err
	}
	res, err := migrator.Validate(ctx, nil)
	if err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("%w: river: %s", ErrSchemaBehind, strings.Join(res.Messages, "; "))
	}
	return nil
}

// latestVersion is the highest migration version embedded in this build.
var latestVersion = sync.OnceValues(func() (int64, error) {
	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return 0, err
	}
	var latest int64
	for _, e := range entries {
		v, err := goose.NumericComponent(e.Name())
		if err != nil {
			return 0, fmt.Errorf("migration %s: %w", e.Name(), err)
		}
		latest = max(latest, v)
	}
	return latest, nil
})

// Fingerprint identifies the complete schema this build migrates to: every
// embedded migration plus River's. Tests key their template database on it.
var Fingerprint = sync.OnceValue(func() string {
	h := sha256.New()
	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		panic("db: reading embedded migrations: " + err.Error())
	}
	for _, e := range entries {
		b, err := fs.ReadFile(migrationsFS, "migrations/"+e.Name())
		if err != nil {
			panic("db: reading embedded migrations: " + err.Error())
		}
		h.Write([]byte(e.Name()))
		h.Write(b)
	}
	migrator, err := rivermigrate.New(riverpgxv5.New(nil), nil)
	if err != nil {
		panic("db: river migrator: " + err.Error())
	}
	for _, m := range migrator.AllVersions() {
		h.Write([]byte(strconv.Itoa(m.Version)))
		h.Write([]byte(m.SQLUp))
	}
	return hex.EncodeToString(h.Sum(nil))
})
