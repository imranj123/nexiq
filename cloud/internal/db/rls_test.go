package db_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

// orgTables lists every table that belongs to an organization: the ones
// with an org_id column, plus organizations itself.
func orgTables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		  WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
		    AND (c.relname = 'organizations' OR EXISTS (
		        SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'org_id' AND NOT a.attisdropped))
		  ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(names) < 10 {
		t.Fatalf("found only %d organization tables: %v", len(names), names)
	}
	return names
}

// Every organization table enforces row-level security, for its owner too,
// through the one tenant policy. A new table without it fails here.
func TestEveryOrgTableHasRowLevelSecurity(t *testing.T) {
	pool := testdb.New(t)
	for _, table := range orgTables(t, pool) {
		var enabled, forced bool
		var policies int
		err := pool.QueryRow(context.Background(),
			`SELECT c.relrowsecurity, c.relforcerowsecurity,
			        (SELECT count(*) FROM pg_policies p WHERE p.schemaname = 'public' AND p.tablename = c.relname
			           AND p.policyname = 'tenant_isolation')
			   FROM pg_class c WHERE c.oid = to_regclass($1)`, table).Scan(&enabled, &forced, &policies)
		if err != nil {
			t.Fatal(err)
		}
		if !enabled || !forced || policies != 1 {
			t.Errorf("%s: row-level security enabled=%v forced=%v tenant_isolation policies=%d; "+
				"add it the way migration 00010 does", table, enabled, forced, policies)
		}
	}
}

// A reference from one organization's row to another's carries org_id, so
// the database itself refuses a cross-tenant or dangling link.
func TestReferencesBetweenOrgTablesIncludeTheOrg(t *testing.T) {
	pool := testdb.New(t)
	rows, err := pool.Query(context.Background(),
		`SELECT con.conname, con.conrelid::regclass::text, con.confrelid::regclass::text,
		        (SELECT a.attnum FROM pg_attribute a WHERE a.attrelid = con.conrelid AND a.attname = 'org_id') = ANY(con.conkey),
		        (SELECT a.attnum FROM pg_attribute a WHERE a.attrelid = con.confrelid AND a.attname = 'org_id') = ANY(con.confkey)
		   FROM pg_constraint con
		  WHERE con.contype = 'f' AND con.connamespace = 'public'::regnamespace
		    AND EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = con.conrelid AND a.attname = 'org_id')
		    AND EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = con.confrelid AND a.attname = 'org_id')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name, from, to string
		var fromOrg, toOrg *bool
		if err := rows.Scan(&name, &from, &to, &fromOrg, &toOrg); err != nil {
			t.Fatal(err)
		}
		if fromOrg == nil || toOrg == nil || !*fromOrg || !*toOrg {
			t.Errorf("%s: %s → %s does not include org_id on both sides; make it (org_id, x_id) → (org_id, id)",
				name, from, to)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

// Seeds two organizations with rows in the tables that have fixtures, and
// returns the platform and tenant pools.
func rlsFixture(t *testing.T) (platform, tenant *pgxpool.Pool) {
	t.Helper()
	platform, tenant = testdb.NewPools(t)
	for _, q := range []string{
		`INSERT INTO organizations (id, name, slug) VALUES ('org_a', 'A', 'org-a'), ('org_b', 'B', 'org-b')`,
		`INSERT INTO users (id, email, password_hash) VALUES ('usr_a', 'a@a.test', 'h'), ('usr_b', 'b@b.test', 'h')`,
		`INSERT INTO memberships (org_id, user_id, role) VALUES ('org_a', 'usr_a', 'owner'), ('org_b', 'usr_b', 'owner')`,
		`INSERT INTO workspaces (id, org_id, name) VALUES ('ws_a', 'org_a', 'A'), ('ws_b', 'org_b', 'B')`,
		`INSERT INTO devices (id, org_id, workspace_id) VALUES ('dev_a', 'org_a', 'ws_a'), ('dev_b', 'org_b', 'ws_b'), ('dev_free', NULL, NULL)`,
		`INSERT INTO audit_log (org_id, actor_type, action) VALUES ('org_a', 'system', 'x'), ('org_b', 'system', 'x'), (NULL, 'system', 'x')`,
		`INSERT INTO fleet_snapshots (at, org_id, claimed, online) VALUES (now(), 'org_a', 1, 1), (now(), 'org_b', 1, 1), (now(), NULL, 2, 2)`,
	} {
		if _, err := platform.Exec(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return platform, tenant
}

// inOrg runs fn in a transaction on the tenant pool naming orgID, as
// store.inOrg does ("" names none).
func inOrg(t *testing.T, tenant *pgxpool.Pool, orgID string, fn func(tx pgx.Tx) error) error {
	t.Helper()
	return pgx.BeginFunc(context.Background(), tenant, func(tx pgx.Tx) error {
		if orgID != "" {
			if _, err := tx.Exec(context.Background(), `SELECT set_config('app.org_id', $1, true)`, orgID); err != nil {
				return err
			}
		}
		return fn(tx)
	})
}

func count(t *testing.T, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, query string, args ...any,
) int {
	t.Helper()
	var n int
	if err := q.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// The tenant pool sees nothing until a transaction names an organization,
// then only that organization's rows — in every organization table.
func TestTenantConnectionsSeeOnlyTheirOrganization(t *testing.T) {
	platform, tenant := rlsFixture(t)
	for _, table := range orgTables(t, platform) {
		col := "org_id"
		if table == "organizations" {
			col = "id"
		}
		all := count(t, platform, fmt.Sprintf(`SELECT count(*) FROM %s`, pgx.Identifier{table}.Sanitize()))
		ofA := count(t, platform, fmt.Sprintf(`SELECT count(*) FROM %s WHERE %s = 'org_a'`, pgx.Identifier{table}.Sanitize(), col))

		// No organization named: nothing at all, whatever the query asks.
		if err := inOrg(t, tenant, "", func(tx pgx.Tx) error {
			if n := count(t, tx, fmt.Sprintf(`SELECT count(*) FROM %s`, pgx.Identifier{table}.Sanitize())); n != 0 {
				t.Errorf("%s: %d of %d rows visible with no organization named", table, n, all)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		// Organization A named: exactly A's rows, even without a filter.
		if err := inOrg(t, tenant, "org_a", func(tx pgx.Tx) error {
			if n := count(t, tx, fmt.Sprintf(`SELECT count(*) FROM %s`, pgx.Identifier{table}.Sanitize())); n != ofA {
				t.Errorf("%s: org_a sees %d rows, want its own %d (of %d)", table, n, ofA, all)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// A tenant transaction cannot write into, or move a row to, another
// organization, nor reach its rows to change them.
func TestTenantConnectionsCannotWriteElsewhere(t *testing.T) {
	platform, tenant := rlsFixture(t)
	ctx := context.Background()

	err := inOrg(t, tenant, "org_a", func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO workspaces (id, org_id, name) VALUES ('ws_x', 'org_b', 'X')`)
		return err
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("insert into another organization: %v, want a row-level security violation", err)
	}

	err = inOrg(t, tenant, "org_a", func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE workspaces SET org_id = 'org_b' WHERE id = 'ws_a'`)
		return err
	})
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Errorf("move a row to another organization: %v, want a row-level security violation", err)
	}

	if err := inOrg(t, tenant, "org_a", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE devices SET name = 'taken' WHERE id = 'dev_b'`)
		if err == nil && tag.RowsAffected() != 0 {
			t.Errorf("org_a changed org_b's device")
		}
		tag, err2 := tx.Exec(ctx, `DELETE FROM workspaces WHERE id = 'ws_b'`)
		if err2 == nil && tag.RowsAffected() != 0 {
			t.Errorf("org_a deleted org_b's workspace")
		}
		return errors.Join(err, err2)
	}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, platform, `SELECT count(*) FROM devices WHERE name = 'taken'`); n != 0 {
		t.Errorf("a device was renamed across organizations")
	}
}

// The database refuses a device pointing at another organization's
// workspace, and a device outside every organization holding any of one.
func TestDeviceReferencesStayInTheirOrganization(t *testing.T) {
	platform, _ := rlsFixture(t)
	ctx := context.Background()
	for q, why := range map[string]string{
		`UPDATE devices SET workspace_id = 'ws_b' WHERE id = 'dev_a'`:    "a workspace of another organization",
		`UPDATE devices SET workspace_id = 'ws_a' WHERE id = 'dev_free'`: "a workspace while in inventory",
		`UPDATE devices SET playlist_id = 'pl_1' WHERE id = 'dev_free'`:  "content while in inventory",
	} {
		if _, err := platform.Exec(ctx, q); err == nil {
			t.Errorf("a device took %s", why)
		}
	}
	// Deleting a workspace leaves its screens in the organization.
	if _, err := platform.Exec(ctx, `DELETE FROM workspaces WHERE id = 'ws_a'`); err != nil {
		t.Fatal(err)
	}
	var org string
	var ws *string
	if err := platform.QueryRow(ctx, `SELECT org_id, workspace_id FROM devices WHERE id = 'dev_a'`).Scan(&org, &ws); err != nil {
		t.Fatal(err)
	}
	if org != "org_a" || ws != nil {
		t.Errorf("after its workspace went: org %q workspace %v, want org_a and none", org, ws)
	}
}

// The test login is an ordinary role, as the cloud requires outside
// development.
func TestCheckRoleAcceptsAnOrdinaryLogin(t *testing.T) {
	if err := db.CheckRole(context.Background(), testdb.New(t)); err != nil {
		t.Fatal(err)
	}
}
