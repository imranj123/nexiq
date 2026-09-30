package db_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

var quiet = slog.New(slog.DiscardHandler)

// Replicas, the Helm migration hook and an operator may all migrate at once.
func TestMigrateIsSafeToRunConcurrently(t *testing.T) {
	url := testdb.NewEmpty(t)
	ctx := context.Background()

	pools := make([]interface{ Close() }, 0, 4)
	defer func() {
		for _, p := range pools {
			p.Close()
		}
	}()

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		pool, err := db.Open(ctx, url, db.Options{MaxConns: 4, Platform: true})
		if err != nil {
			t.Fatal(err)
		}
		pools = append(pools, pool)
		wg.Go(func() { errs[i] = db.Migrate(ctx, pool, quiet) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("migrator %d: %v", i, err)
		}
	}

	pool, err := db.Open(ctx, url, db.Options{Platform: true})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.CheckSchema(ctx, pool); err != nil {
		t.Fatalf("schema after concurrent migrations: %v", err)
	}
	var dupes int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM (
		SELECT version_id FROM goose_db_version GROUP BY version_id HAVING count(*) > 1) d`).Scan(&dupes); err != nil {
		t.Fatal(err)
	}
	if dupes != 0 {
		t.Fatalf("%d migrations were recorded more than once", dupes)
	}
}

func TestCheckSchema(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, testdb.NewEmpty(t), db.Options{Platform: true})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if err := db.CheckSchema(ctx, pool); !errors.Is(err, db.ErrSchemaBehind) {
		t.Fatalf("unmigrated database: got %v, want ErrSchemaBehind", err)
	}
	if err := db.Migrate(ctx, pool, quiet); err != nil {
		t.Fatal(err)
	}
	if err := db.CheckSchema(ctx, pool); err != nil {
		t.Fatalf("migrated database: %v", err)
	}
	// Migrating again is a no-op.
	if err := db.Migrate(ctx, pool, quiet); err != nil {
		t.Fatalf("second migration: %v", err)
	}

	// A newer release migrated the database and this one is the rollback
	// target: it must still start.
	if _, err := pool.Exec(ctx,
		`INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, true)`); err != nil {
		t.Fatal(err)
	}
	if err := db.CheckSchema(ctx, pool); err != nil {
		t.Fatalf("database ahead of this release: %v", err)
	}
	// Rolling back by deploying the previous release runs its migrate hook
	// against the newer schema, which must change nothing and succeed.
	if err := db.Migrate(ctx, pool, quiet); err != nil {
		t.Fatalf("migrating a database ahead of this release: %v", err)
	}

	// A missing migration is caught.
	if _, err := pool.Exec(ctx, `DELETE FROM goose_db_version WHERE version_id > 1`); err != nil {
		t.Fatal(err)
	}
	if err := db.CheckSchema(ctx, pool); !errors.Is(err, db.ErrSchemaBehind) {
		t.Fatalf("database behind: got %v, want ErrSchemaBehind", err)
	}
}

func TestFingerprintIsStable(t *testing.T) {
	a, b := db.Fingerprint(), db.Fingerprint()
	if a != b || len(a) != 64 {
		t.Fatalf("fingerprint %q / %q", a, b)
	}
}
