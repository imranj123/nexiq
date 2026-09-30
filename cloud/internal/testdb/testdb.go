// Package testdb provisions isolated, migrated PostgreSQL databases for tests.
package testdb

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/ids"
)

const envVar = "NEXIQ_TEST_DATABASE_URL"

// templateLockID serialises template builds across the test binaries `go
// test ./...` runs in parallel ("nexiq-tm" in ASCII).
const templateLockID int64 = 0x6e657869712d746d

// New creates a fresh database for one test and returns a platform pool for
// it: its connections see every organization's rows, as fixtures need. The
// database is cloned from a template that already holds every migration, and
// it is dropped when the test finishes.
//
// It FAILS the test when NEXIQ_TEST_DATABASE_URL is unset — these tests guard
// tenant isolation and must never silently skip — or names a superuser, for
// whom Postgres skips row-level security.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	_, pool := NewWithURL(t)
	return pool
}

// NewPools is New plus a tenant pool on the same database: what store.New
// takes, so a test's store runs organization work under row-level security
// as production does (store.New(testdb.NewPools(t))).
func NewPools(t *testing.T) (platform, tenant *pgxpool.Pool) {
	t.Helper()
	testURL, platform := NewWithURL(t)
	tenant, err := db.Open(context.Background(), testURL, db.Options{MaxConns: 8})
	if err != nil {
		t.Fatalf("connect the tenant pool: %v", err)
	}
	// Registered after NewWithURL's cleanup, so it runs first: the pool
	// closes before the database is dropped.
	t.Cleanup(tenant.Close)
	return platform, tenant
}

// NewWithURL is New, also returning the database's connection string for
// tests that open their own connections (migrations, LISTEN).
func NewWithURL(t *testing.T) (string, *pgxpool.Pool) {
	t.Helper()
	adminURL := AdminURL(t)
	tmpl, err := template(adminURL)
	if err != nil {
		t.Fatalf("prepare the template database: %v", err)
	}

	ctx := context.Background()
	name := ids.New("nexiq_test")
	if err := createDatabase(ctx, adminURL, name, tmpl); err != nil {
		t.Fatalf("create test database %s: %v", name, err)
	}
	testURL := withDBName(adminURL, name)
	pool, err := db.Open(ctx, testURL, db.Options{MaxConns: 8, Platform: true})
	if err != nil {
		t.Fatalf("connect to test database %s: %v", name, err)
	}
	t.Cleanup(func() {
		pool.Close()
		if err := dropDatabase(context.Background(), adminURL, name); err != nil {
			t.Logf("drop %s: %v", name, err)
		}
	})
	return testURL, pool
}

// NewEmpty creates an empty, unmigrated database and returns its connection
// string, for tests of the migrator itself.
func NewEmpty(t *testing.T) string {
	t.Helper()
	adminURL := AdminURL(t)
	ctx := context.Background()
	name := ids.New("nexiq_test")
	if err := createDatabase(ctx, adminURL, name, ""); err != nil {
		t.Fatalf("create test database %s: %v", name, err)
	}
	t.Cleanup(func() {
		if err := dropDatabase(context.Background(), adminURL, name); err != nil {
			t.Logf("drop %s: %v", name, err)
		}
	})
	return withDBName(adminURL, name)
}

// AdminURL returns NEXIQ_TEST_DATABASE_URL, failing the test when it is unset.
func AdminURL(t *testing.T) string {
	t.Helper()
	adminURL := os.Getenv(envVar)
	if adminURL == "" {
		t.Fatalf("%s is not set.\nStart the dev database and export it:\n"+
			"  docker compose up -d postgres        # from the repo root\n"+
			"  export %s=postgres://nexiq:nexiq@localhost:5433/nexiq?sslmode=disable\n"+
			"(or run `task test:cloud`, which sets it)",
			envVar, envVar)
	}
	return adminURL
}

var (
	templateOnce sync.Once
	templateName string
	templateErr  error
)

// template returns the name of a database migrated to this build's schema,
// building it once per schema fingerprint.
func template(adminURL string) (string, error) {
	templateOnce.Do(func() {
		templateName, templateErr = ensureTemplate(context.Background(), adminURL)
	})
	return templateName, templateErr
}

func ensureTemplate(ctx context.Context, adminURL string) (string, error) {
	name := "nexiq_tmpl_" + db.Fingerprint()[:16]
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return "", err
	}
	defer func() { _ = admin.Close(context.WithoutCancel(ctx)) }()
	var super, bypass bool
	if err := admin.QueryRow(ctx,
		`SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&super, &bypass); err != nil {
		return "", err
	}
	if super || bypass {
		return "", fmt.Errorf("%s connects as a superuser (or a BYPASSRLS role), for whom Postgres skips "+
			"row-level security — the isolation these tests check. Use an ordinary role:\n"+
			"  CREATE ROLE nexiq LOGIN CREATEDB PASSWORD 'nexiq';", envVar)
	}
	// Closing the connection releases the lock.
	if _, err := admin.Exec(ctx, "SELECT pg_advisory_lock($1)", templateLockID); err != nil {
		return "", err
	}

	var exists bool
	if err := admin.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil {
		return "", err
	}
	if exists {
		return name, nil
	}

	// Build under a scratch name and rename at the end, so a run that died
	// half way never leaves a half-migrated template behind.
	scratch := name + "_build"
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+scratch+" WITH (FORCE)"); err != nil {
		return "", err
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+scratch); err != nil {
		return "", err
	}
	pool, err := db.Open(ctx, withDBName(adminURL, scratch), db.Options{MaxConns: 4, Platform: true})
	if err != nil {
		return "", err
	}

	err = db.Migrate(ctx, pool, slog.New(slog.DiscardHandler))
	pool.Close()
	if err != nil {
		return "", err
	}
	if _, err := admin.Exec(ctx, "ALTER DATABASE "+scratch+" RENAME TO "+name); err != nil {
		return "", err
	}
	// Templates for older schemas are no longer needed.
	rows, err := admin.Query(ctx,
		`SELECT datname FROM pg_database WHERE datname LIKE 'nexiq\_tmpl\_%' AND datname <> $1`, name)
	if err != nil {
		return "", err
	}
	stale, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", err
	}
	for _, old := range stale {
		_, _ = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{old}.Sanitize()+" WITH (FORCE)")
	}
	return name, nil
}

// createDatabase creates name, cloned from template when one is given. A
// clone fails while anything (autovacuum, say) is connected to the template,
// so that case is retried briefly.
func createDatabase(ctx context.Context, adminURL, name, template string) error {
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return err
	}
	defer func() { _ = admin.Close(context.WithoutCancel(ctx)) }()
	stmt := "CREATE DATABASE " + name
	if template != "" {
		stmt += " TEMPLATE " + template
	}
	for attempt := 0; ; attempt++ {
		_, err = admin.Exec(ctx, stmt)
		var pgErr *pgconn.PgError
		if err == nil || attempt == 20 || !errors.As(err, &pgErr) || pgErr.Code != "55006" { // object_in_use
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func dropDatabase(ctx context.Context, adminURL, name string) error {
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return fmt.Errorf("reconnect: %w", err)
	}
	defer func() { _ = admin.Close(context.WithoutCancel(ctx)) }()
	_, err = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	return err
}

func withDBName(raw, name string) string {
	u, err := url.Parse(raw)
	if err != nil {
		panic(fmt.Sprintf("parse %s: %v", envVar, err))
	}
	u.Path = "/" + name
	return u.String()
}
