package db_test

import (
	"context"
	"strings"
	"testing"

	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

// Accounts written by the one-org release become memberships and platform
// roles, with nothing lost and no old session surviving.
func TestIdentityMigrationFoldsLegacyAccounts(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, testdb.NewEmpty(t), db.Options{Platform: true})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.MigrateUpTo(ctx, pool, 7); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO organizations (id, name, slug) VALUES ('org_a', 'Acme', 'acme')`,
		`INSERT INTO users (id, org_id, email, password_hash, role) VALUES
			('user_owner', 'org_a', 'owner@acme.test', 'h', 'org_owner'),
			('user_ed', 'org_a', 'ed@acme.test', 'h', 'workspace_editor'),
			('user_boss', NULL, 'boss@nexiq.app', 'h', 'master_admin')`,
		`INSERT INTO users (id, org_id, email, password_hash, role, status) VALUES
			('user_inv', 'org_a', 'inv@acme.test', 'h', 'workspace_editor', 'invited')`,
		`INSERT INTO sessions (id, user_id, token_hash, expires_at) VALUES ('sess_1', 'user_owner', 'x', now() + interval '1 day')`,
	} {
		mustExec(t, pool, q)
	}
	if err := db.Migrate(ctx, pool, quiet); err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	rows, err := pool.Query(ctx, `SELECT user_id, role FROM memberships ORDER BY user_id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var u, r string
		if err := rows.Scan(&u, &r); err != nil {
			t.Fatal(err)
		}
		got[u] = r
	}
	rows.Close()
	want := map[string]string{"user_owner": "owner", "user_ed": "editor", "user_inv": "editor"}
	for u, r := range want {
		if got[u] != r {
			t.Errorf("membership of %s: %q, want %q (all: %v)", u, got[u], r, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("memberships %v, want %v", got, want)
	}

	var role, status string
	if err := pool.QueryRow(ctx, `SELECT platform_role FROM users WHERE id = 'user_boss'`).Scan(&role); err != nil || role != "platform_admin" {
		t.Errorf("master admin became %q (%v)", role, err)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM users WHERE id = 'user_inv'`).Scan(&status); err != nil || status != "disabled" {
		t.Errorf("invited account became %q (%v)", status, err)
	}
	var verified, sessions int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE email_verified_at IS NOT NULL`).Scan(&verified)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&sessions)
	if verified != 4 || sessions != 0 {
		t.Errorf("verified %d (want 4), sessions %d (want 0)", verified, sessions)
	}
}

// Staff and members stay disjoint, the audit log cannot be rewritten, and a
// slug another organization gave up is not free.
func TestIdentityInvariants(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	for _, q := range []string{
		`INSERT INTO organizations (id, name, slug) VALUES ('org_a', 'Acme', 'acme'), ('org_b', 'Beta', 'beta')`,
		`INSERT INTO users (id, email, password_hash) VALUES ('user_m', 'm@acme.test', 'h')`,
		`INSERT INTO users (id, email, password_hash, platform_role) VALUES ('user_s', 's@nexiq.app', 'h', 'platform_support')`,
		`INSERT INTO memberships (org_id, user_id, role) VALUES ('org_a', 'user_m', 'admin')`,
		`INSERT INTO audit_log (actor_type, action) VALUES ('system', 'test')`,
		`INSERT INTO slug_history (slug, org_id) VALUES ('acme-old', 'org_a')`,
	} {
		mustExec(t, pool, q)
	}
	for _, c := range []struct{ name, sql, want string }{
		{"staff joins an org", `INSERT INTO memberships (org_id, user_id, role) VALUES ('org_a', 'user_s', 'viewer')`, "platform staff cannot"},
		{"member becomes staff", `UPDATE users SET platform_role = 'platform_admin' WHERE id = 'user_m'`, "cannot become platform staff"},
		{"audit rewritten", `UPDATE audit_log SET action = 'x'`, "append-only"},
		{"audit deleted", `DELETE FROM audit_log`, "append-only"},
		{"audit truncated", `TRUNCATE audit_log`, "append-only"},
		{"slug taken over", `UPDATE organizations SET slug = 'acme-old' WHERE id = 'org_b'`, "belonged to another"},
		{"org session without org", `INSERT INTO sessions (id, user_id, token_hash, expires_at, scope, kind, host, idle_timeout, idle_expires_at)
			VALUES ('s1', 'user_m', 't1', now(), 'org', 'web', 'acme.nexiq.test', '1h', now())`, "sessions_org_scope"},
		{"web session without host", `INSERT INTO sessions (id, user_id, token_hash, expires_at, scope, kind, idle_timeout, idle_expires_at)
			VALUES ('s2', 'user_m', 't2', now(), 'account', 'web', '1h', now())`, "sessions_web_host"},
	} {
		_, err := pool.Exec(ctx, c.sql)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error containing %q", c.name, err, c.want)
		}
	}
	// The organization may take its own old slug back.
	mustExec(t, pool, `UPDATE organizations SET slug = 'acme-old' WHERE id = 'org_a'`)
	// The retention purge may delete, and only it.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('nexiq.audit_purge', 'on', true)`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM audit_log`); err != nil {
		t.Fatalf("retention purge: %v", err)
	}
}
