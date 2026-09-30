package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/store"
)

func TestDeletingAnAccount(t *testing.T) {
	s, pool := seedPools(t)
	ctx := context.Background()
	jobs := &recBilling{}
	h := httpx.Chain(api.New(api.Deps{Store: s, BillingJobs: jobs}), httpx.RequestIDs())
	acme, _ := s.OrgBySlug(ctx, "acme")
	globex, _ := s.OrgBySlug(ctx, "globex")
	addMember(t, s, acme.ID, "ed@acme.test", store.RoleEditor)
	confirm := `{"password":"` + testPassword + `"}`

	// The only owner of an organization with other members can't leave it
	// ownerless.
	owner := mobileSession(t, s, "owner@acme.test", "acme")
	if r := do(t, h, http.MethodPost, "/v1/account/delete", owner, "", `{"password":"not the password"}`); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("wrong password: %d %s", r.code, r.raw)
	}
	r := do(t, h, http.MethodPost, "/v1/account/delete", owner, "", confirm)
	if r.code != http.StatusConflict || r.body["code"] != "last_owner" || !strings.Contains(r.raw, "Acme") {
		t.Fatalf("sole owner: %d %s", r.code, r.raw)
	}

	// With a second owner it can. Its sessions end, its address leaves the
	// audit log, and the organization stays.
	addMember(t, s, acme.ID, "co@acme.test", store.RoleOwner)
	u, _ := s.UserByEmail(ctx, "owner@acme.test")
	if err := s.Audit(ctx, store.AuditEntry{
		OrgID: acme.ID, ActorType: store.ActorUser, ActorID: u.ID, ActorEmail: u.Email, IP: "203.0.113.9",
		UserAgent: "NEXIQ/1.0", Action: "playlist.created",
	}); err != nil {
		t.Fatal(err)
	}
	other := mobileSession(t, s, "owner@acme.test", "")
	r = do(t, h, http.MethodPost, "/v1/account/delete", owner, "", confirm)
	if r.code != http.StatusOK || r.raw == "" || len(r.body["closed_orgs"].([]any)) != 0 {
		t.Fatalf("delete: %d %s", r.code, r.raw)
	}
	for _, tok := range []string{owner, other} {
		if r := do(t, h, http.MethodGet, "/v1/me", tok, "", ""); r.code != http.StatusUnauthorized {
			t.Fatalf("a session outlived its account: %d", r.code)
		}
	}
	if _, err := s.UserByEmail(ctx, "owner@acme.test"); err == nil {
		t.Fatal("the account is still there")
	}
	var withEmail, entries int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FILTER (WHERE actor_email IS NOT NULL OR ip IS NOT NULL OR user_agent IS NOT NULL), count(*)
		   FROM audit_log WHERE actor_id = $1`, u.ID).Scan(&withEmail, &entries); err != nil {
		t.Fatal(err)
	}
	if withEmail != 0 || entries < 2 { // the playlist, and the deletion itself
		t.Fatalf("audit: %d of %d entries still say who", withEmail, entries)
	}
	if got, _ := s.OrgByID(ctx, acme.ID); got.DeletedAt != nil {
		t.Fatal("an organization with other members was deleted")
	}

	// The erasure exception changes nothing else.
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('nexiq.audit_erase', 'on', true)`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE audit_log SET action = 'rewritten' WHERE actor_id = $1`, u.ID)
		return err
	})
	if err == nil {
		t.Fatal("the audit log let an action be rewritten")
	}

	// The only member of an organization takes it along, and its
	// subscription is ended.
	solo := mobileSession(t, s, "owner@globex.test", "globex")
	r = do(t, h, http.MethodPost, "/v1/account/delete", solo, "", confirm)
	if r.code != http.StatusOK || r.body["closed_orgs"].([]any)[0] != "Globex" {
		t.Fatalf("solo: %d %s", r.code, r.raw)
	}
	if got, _ := s.OrgByID(ctx, globex.ID); got.DeletedAt == nil {
		t.Fatal("the organization was left without members")
	}
	if syncs, _ := jobs.take(); len(syncs) != 1 || syncs[0] != globex.ID {
		t.Fatalf("billing syncs %v", syncs)
	}

	// Staff delete accounts from the console, not their own this way.
	staff := mobileSession(t, s, "boss@nexiq.app", "")
	if r := do(t, h, http.MethodPost, "/v1/account/delete", staff, "", confirm); r.code != http.StatusForbidden {
		t.Fatalf("staff: %d %s", r.code, r.raw)
	}
}

func TestMetaTellsTheAppItsVersions(t *testing.T) {
	s := seed(t)
	h := api.New(api.Deps{Store: s, Meta: api.MetaConfig{
		IOS: api.MobileRelease{Minimum: "1.2.0", Latest: "1.4.0", StoreURL: "https://apps.apple.com/app/id1"},
	}})
	r := do(t, h, http.MethodGet, "/v1/meta", "", "", "")
	mobile, _ := r.body["mobile"].(map[string]any)
	ios, _ := mobile["ios"].(map[string]any)
	if r.code != http.StatusOK || r.body["api_version"] != api.Version || ios["minimum"] != "1.2.0" || ios["latest"] != "1.4.0" {
		t.Fatalf("meta: %d %s", r.code, r.raw)
	}
}
