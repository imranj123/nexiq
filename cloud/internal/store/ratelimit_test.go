package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestRateLimitWindow(t *testing.T) {
	pool, tenant := testdb.NewPools(t)
	s := store.New(pool, tenant)
	ctx := context.Background()

	for i := 1; i <= 3; i++ {
		ok, _, err := s.Hit(ctx, "k", 3, time.Minute)
		if err != nil || !ok {
			t.Fatalf("hit %d: %v %v", i, ok, err)
		}
	}
	blocked, _, err := s.Blocked(ctx, "k", 3, time.Minute)
	if err != nil || !blocked {
		t.Fatalf("Blocked after 3 of 3: %v %v", blocked, err)
	}
	ok, retry, err := s.Hit(ctx, "k", 3, time.Minute)
	if err != nil || ok || retry <= 0 || retry > time.Minute {
		t.Fatalf("4th hit: ok=%v retry=%s err=%v", ok, retry, err)
	}
	if ok, _, _ := s.Hit(ctx, "other", 3, time.Minute); !ok {
		t.Fatal("keys are not independent")
	}

	// The window rolls over.
	if _, err := pool.Exec(ctx, `UPDATE rate_limits SET window_start = now() - interval '2 minutes' WHERE key = 'k'`); err != nil {
		t.Fatal(err)
	}
	if blocked, _, _ := s.Blocked(ctx, "k", 3, time.Minute); blocked {
		t.Fatal("still blocked in a new window")
	}
	if ok, _, _ := s.Hit(ctx, "k", 3, time.Minute); !ok {
		t.Fatal("first hit of a new window refused")
	}

	if err := s.ResetLimit(ctx, "k"); err != nil {
		t.Fatal(err)
	}
	if n, err := s.PurgeRateLimits(ctx, 0); err != nil || n != 1 {
		t.Fatalf("purge removed %d (%v), want the one remaining key", n, err)
	}
}
