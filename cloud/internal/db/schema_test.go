package db_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexiq/signage/cloud/internal/testdb"
)

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql); err != nil {
		t.Fatalf("exec %s: %v", sql, err)
	}
}

func TestMigrationsCreateCoreTables(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	for _, table := range []string{"organizations", "users", "sessions", "workspaces"} {
		var exists bool
		err := pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.tables
			                WHERE table_schema = 'public' AND table_name = $1)`,
			table).Scan(&exists)
		if err != nil {
			t.Fatalf("query for table %s: %v", table, err)
		}
		if !exists {
			t.Errorf("table %s was not created by migrations", table)
		}
	}
}

// Memberships only take the five organization roles.
func TestMembershipRoleIsChecked(t *testing.T) {
	pool := testdb.New(t)
	mustExec(t, pool, `INSERT INTO organizations (id, name, slug) VALUES ('org_1', 'Acme', 'acme')`)
	mustExec(t, pool, `INSERT INTO users (id, email, password_hash) VALUES ('user_1', 'a@acme.test', 'x')`)
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO memberships (org_id, user_id, role) VALUES ('org_1', 'user_1', 'master_admin')`); err == nil {
		t.Fatal("expected CHECK violation for an unknown role")
	}
	mustExec(t, pool, `INSERT INTO memberships (org_id, user_id, role) VALUES ('org_1', 'user_1', 'publisher')`)
}

func TestOrgSlugIsUnique(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx,
		`INSERT INTO organizations (id, name, slug) VALUES ('org_1', 'Acme', 'acme')`); err != nil {
		t.Fatalf("insert first org: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO organizations (id, name, slug) VALUES ('org_2', 'Acme Two', 'acme')`); err == nil {
		t.Fatal("expected unique violation on organizations.slug")
	}
}

// Purging an organization removes its memberships and workspaces but not
// the accounts, which may belong elsewhere too.
func TestDeletingOrgCascadesToMembershipsAndWorkspaces(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	mustExec(t, pool, `INSERT INTO organizations (id, name, slug) VALUES ('org_1', 'Acme', 'acme')`)
	mustExec(t, pool, `INSERT INTO users (id, email, password_hash) VALUES ('user_1', 'owner@acme.test', 'x')`)
	mustExec(t, pool, `INSERT INTO memberships (org_id, user_id, role) VALUES ('org_1', 'user_1', 'owner')`)
	mustExec(t, pool, `INSERT INTO workspaces (id, org_id, name) VALUES ('ws_1', 'org_1', 'Lobby')`)
	mustExec(t, pool, `DELETE FROM organizations WHERE id = 'org_1'`)

	var users, memberships, workspaces int
	if err := pool.QueryRow(ctx,
		`SELECT (SELECT count(*) FROM users), (SELECT count(*) FROM memberships), (SELECT count(*) FROM workspaces)`,
	).Scan(&users, &memberships, &workspaces); err != nil {
		t.Fatal(err)
	}
	if users != 1 || memberships != 0 || workspaces != 0 {
		t.Fatalf("after deleting org: users=%d memberships=%d workspaces=%d, want 1, 0, 0", users, memberships, workspaces)
	}
}
