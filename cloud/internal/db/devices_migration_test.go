package db_test

import (
	"context"
	"strings"
	"testing"

	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestDevicesTableExists(t *testing.T) {
	pool := testdb.New(t)

	var exists bool
	err := pool.QueryRow(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM information_schema.tables
		                WHERE table_schema = 'public' AND table_name = 'devices')`).Scan(&exists)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if !exists {
		t.Fatal("devices table was not created by migrations")
	}
}

func TestDeviceStatusIsConstrained(t *testing.T) {
	pool := testdb.New(t)

	_, err := pool.Exec(context.Background(),
		`INSERT INTO devices (id, status) VALUES ('dev_1', 'banana')`)
	if err == nil {
		t.Fatal("expected CHECK violation: banana is not a device status")
	}
}

func TestDeviceMayHaveNoOrg(t *testing.T) {
	pool := testdb.New(t)

	if _, err := pool.Exec(context.Background(),
		`INSERT INTO devices (id, status) VALUES ('dev_1', 'unassigned')`); err != nil {
		t.Fatalf("an unassigned device must be allowed to have no org: %v", err)
	}
}

func TestDeletingOrgReturnsDeviceToInventory(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	mustExec(t, pool, `INSERT INTO organizations (id, name, slug) VALUES ('org_1', 'Acme', 'acme')`)
	mustExec(t, pool, `INSERT INTO devices (id, org_id, status) VALUES ('dev_1', 'org_1', 'active')`)
	mustExec(t, pool, `DELETE FROM organizations WHERE id = 'org_1'`)

	var orgID *string
	err := pool.QueryRow(ctx, `SELECT org_id FROM devices WHERE id = 'dev_1'`).Scan(&orgID)
	if err != nil {
		t.Fatalf("device row should survive its org: %v", err)
	}
	if orgID != nil {
		t.Fatalf("org_id = %q, want NULL after the org was deleted", *orgID)
	}
}

// 00017 removes the legacy wire: its columns, and the devices the old
// daemon created under ids it chose, which can never connect again. Units
// enrolled by key and keyless inventory records stay, with what refers to
// them.
func TestLegacyDeviceContract(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, testdb.NewEmpty(t), db.Options{Platform: true})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.MigrateUpTo(ctx, pool, 16); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO organizations (id, name, slug) VALUES ('org_a', 'Acme', 'acme')`,
		// The old daemon's rows: claimed, and waiting with its own code.
		`INSERT INTO devices (id, org_id, status, device_token_hash, online) VALUES ('nexiq-3f2a', 'org_a', 'active', 'h', true)`,
		`INSERT INTO devices (id, status, pairing_code) VALUES ('nexiq-77c1', 'pairing', '482913')`,
		// Inventory by serial, and a unit enrolled by its key.
		`INSERT INTO devices (id, serial, status) VALUES ('dev_inv', 'NQ-1', 'unassigned')`,
		`INSERT INTO devices (id, org_id, status, public_key) VALUES ('k5xq2m7a4bz3cdefgh2j', 'org_a', 'active', '\x01')`,
		`INSERT INTO gateway_instances (instance_id) VALUES ('gw')`,
		`INSERT INTO device_sessions (device_id, instance_id, session_id) VALUES ('nexiq-3f2a', 'gw', 's1')`,
		`INSERT INTO device_groups (org_id, id, name) VALUES ('org_a', 'grp_1', 'Lobby')`,
		`UPDATE devices SET group_id = 'grp_1' WHERE id IN ('nexiq-3f2a', 'k5xq2m7a4bz3cdefgh2j')`,
	} {
		mustExec(t, pool, q)
	}
	if err := db.Migrate(ctx, pool, quiet); err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(ctx, `SELECT id FROM devices ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if strings.Join(ids, ",") != "dev_inv,k5xq2m7a4bz3cdefgh2j" {
		t.Fatalf("devices after 00017: %v", ids)
	}
	var sessions int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM device_sessions`).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("sessions of removed devices: %d %v", sessions, err)
	}
	var left int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM information_schema.columns
		  WHERE table_name = 'devices' AND column_name IN ('device_token_hash', 'pairing_code', 'online')`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("legacy columns left: %d %v", left, err)
	}
}
