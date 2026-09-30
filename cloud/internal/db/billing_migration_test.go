package db_test

import (
	"context"
	"testing"

	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

// Organizations from before billing get their plan's entitlements; a
// storage allowance the platform had set is kept, and a plan name the
// catalogue does not know becomes standard.
func TestOrganizationsGetTheirPlansEntitlements(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, testdb.NewEmpty(t), db.Options{Platform: true})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.MigrateUpTo(ctx, pool, 18); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `INSERT INTO organizations (id, name, slug, plan, storage_quota_bytes) VALUES
		('org_std', 'S', 'org-std', 'standard', NULL),
		('org_pro', 'P', 'org-pro', 'pro', 5),
		('org_ent', 'E', 'org-ent', 'enterprise', NULL),
		('org_odd', 'O', 'org-odd', 'gold', NULL)`)
	if err := db.Migrate(ctx, pool, quiet); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		id, plan string
		devices  *int
		storage  int64
	}{
		{"org_std", "standard", ptr(50), 20 << 30},
		{"org_pro", "pro", ptr(500), 5},
		{"org_ent", "enterprise", nil, 2 << 40},
		{"org_odd", "standard", ptr(50), 20 << 30},
	} {
		var plan, status string
		var devices *int
		var storage int64
		if err := pool.QueryRow(ctx,
			`SELECT plan, device_limit, storage_quota_bytes, billing_status FROM organizations WHERE id = $1`, want.id,
		).Scan(&plan, &devices, &storage, &status); err != nil {
			t.Fatal(err)
		}
		if plan != want.plan || storage != want.storage || status != "none" ||
			(devices == nil) != (want.devices == nil) || (devices != nil && *devices != *want.devices) {
			t.Errorf("%s: plan %s, devices %v, storage %d, status %s", want.id, plan, devices, storage, status)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE organizations SET plan = 'gold' WHERE id = 'org_std'`); err == nil {
		t.Error("an organization joined a plan that does not exist")
	}
}

func ptr(n int) *int { return &n }
