package jobs_test

import (
	"context"
	"testing"

	"github.com/nexiq/signage/cloud/internal/jobs"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

// A burst of claims schedules one quantity sync per organization.
func TestBillingSyncsCoalesce(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q, err := jobs.NewQueue(pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, org := range []string{"org_a", "org_a", "org_a", "org_b"} {
		if err := q.SyncBilling(ctx, org); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE kind = 'billing_sync' AND queue = 'billing'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("%d sync jobs, want one per organization", n)
	}
}
