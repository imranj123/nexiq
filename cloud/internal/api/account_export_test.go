package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/store"
)

func TestExportingAnAccount(t *testing.T) {
	s := seed(t)
	ctx := context.Background()
	h := api.New(api.Deps{Store: s})
	u, _ := s.UserByEmail(ctx, "owner@acme.test")
	acme, _ := s.OrgBySlug(ctx, "acme")
	if err := s.Audit(ctx, store.AuditEntry{OrgID: acme.ID, ActorType: store.ActorUser, ActorID: u.ID, Action: "playlist.created", TargetType: "playlist", TargetID: "pl_1"}); err != nil {
		t.Fatal(err)
	}
	// Someone else's activity isn't in it.
	other, _ := s.UserByEmail(ctx, "owner@globex.test")
	if err := s.Audit(ctx, store.AuditEntry{ActorType: store.ActorUser, ActorID: other.ID, Action: "playlist.created"}); err != nil {
		t.Fatal(err)
	}
	tok := mobileSession(t, s, "owner@acme.test", "acme")

	r := do(t, h, http.MethodGet, "/v1/account/export", tok, "", "")
	if r.code != http.StatusOK || !strings.HasPrefix(r.header.Get("Content-Disposition"), `attachment; filename="nexiq-account-`) {
		t.Fatalf("export: %d %s %v", r.code, r.raw, r.header)
	}
	acct, _ := r.body["account"].(map[string]any)
	members, _ := r.body["memberships"].([]any)
	sessions, _ := r.body["sessions"].([]any)
	activity, _ := r.body["activity"].([]any)
	if acct["email"] != "owner@acme.test" || len(members) != 1 || len(sessions) != 1 || len(activity) != 1 {
		t.Fatalf("export: %s", r.raw)
	}
	if first, _ := activity[0].(map[string]any); first["action"] != "playlist.created" || first["target_id"] != "pl_1" {
		t.Fatalf("activity: %v", activity)
	}
	if strings.Contains(r.raw, "argon2") || strings.Contains(r.raw, "password_hash") {
		t.Fatal("the export carries the password hash")
	}

	staff := mobileSession(t, s, "boss@nexiq.app", "")
	if r := do(t, h, http.MethodGet, "/v1/account/export", staff, "", ""); r.code != http.StatusForbidden {
		t.Fatalf("staff: %d", r.code)
	}
}
