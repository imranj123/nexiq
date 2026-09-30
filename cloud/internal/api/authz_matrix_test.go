package api_test

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/authz"
	"github.com/nexiq/signage/cloud/internal/store"
)

// A kind of caller the matrix tries every operation as.
type callerKind struct {
	name  string
	role  string // org role, or the support session's access level
	staff string // platform role
	scope string // session scope; "" anonymous
	sup   bool   // a support session
}

var callerKinds = []callerKind{
	{name: "anonymous"},
	{name: "owner", role: store.RoleOwner, scope: store.ScopeOrg},
	{name: "admin", role: store.RoleAdmin, scope: store.ScopeOrg},
	{name: "publisher", role: store.RolePublisher, scope: store.ScopeOrg},
	{name: "editor", role: store.RoleEditor, scope: store.ScopeOrg},
	{name: "viewer", role: store.RoleViewer, scope: store.ScopeOrg},
	{name: "member account", scope: store.ScopeAccount},
	{name: "platform admin", staff: store.PlatformAdmin, scope: store.ScopePlatform},
	{name: "platform support", staff: store.PlatformSupport, scope: store.ScopePlatform},
	{name: "support session (admin)", role: store.RoleAdmin, staff: store.PlatformAdmin, scope: store.ScopeOrg, sup: true},
	{name: "support session (viewer)", role: store.RoleViewer, staff: store.PlatformSupport, scope: store.ScopeOrg, sup: true},
}

var rank = map[string]int{"viewer": 1, "editor": 2, "publisher": 3, "admin": 4, "owner": 5}

// expected restates the policy's semantics independently of authz.Check.
func expected(r authz.Rule, k callerKind) bool {
	switch r.Scope {
	case authz.Public:
		return true
	case authz.Signed:
		return k.scope != ""
	case authz.Session:
		return k.scope != "" && !k.sup
	case authz.Account:
		return (k.scope == store.ScopeAccount || k.scope == store.ScopeOrg) && k.staff == "" && !k.sup
	case authz.Org:
		return k.scope == store.ScopeOrg && rank[k.role] >= rank[r.MinRole]
	case authz.Platform:
		return k.scope == store.ScopePlatform && slices.Contains(r.Staff, k.staff)
	}
	return false
}

// denied reports whether a response is the middleware's refusal, as
// opposed to anything the handler itself answered.
func denied(res response) bool {
	code, _ := res.body["code"].(string)
	switch code {
	case "unauthorized", "insufficient_role", "organization_required", "platform_console_only":
		return true
	}
	return false
}

// Every operation in the contract has a policy, every policy names an
// operation, and every caller gets exactly what the policy grants.
func TestAuthorizationMatrix(t *testing.T) {
	spec := api.Spec()
	var ops []struct{ id, method, path string }
	for path, item := range spec.Paths {
		for method, op := range map[string]*humaOp{
			http.MethodGet: toOp(item.Get), http.MethodPost: toOp(item.Post), http.MethodPatch: toOp(item.Patch),
			http.MethodPut: toOp(item.Put), http.MethodDelete: toOp(item.Delete),
		} {
			if op != nil {
				ops = append(ops, struct{ id, method, path string }{op.id, method, path})
			}
		}
	}
	seen := map[string]bool{}
	for _, op := range ops {
		seen[op.id] = true
		if _, ok := authz.Policy[op.id]; !ok {
			t.Errorf("operation %s has no policy", op.id)
		}
	}
	for id := range authz.Policy {
		if !seen[id] {
			t.Errorf("policy for %s names no operation", id)
		}
	}

	f := newAPIFixture(t, newFakeLink())
	ctx := context.Background()
	for _, email := range []string{"admin@acme.test", "publisher@acme.test", "editor@acme.test", "viewer@acme.test"} {
		addMember(t, f.store, f.acmeID, email, strings.Split(email, "@")[0])
	}
	addAccount(t, f.store, "support@nexiq.app", store.PlatformSupport)
	boss, _ := f.store.UserByEmail(ctx, "boss@nexiq.app")
	sup, _ := f.store.UserByEmail(ctx, "support@nexiq.app")
	token := func(k callerKind) string {
		now := time.Now()
		n := store.NewSession{Kind: store.KindMobile, Scope: k.scope, Idle: time.Hour, TTL: time.Hour, MFAAt: &now}
		switch {
		case k.scope == "":
			return ""
		case k.sup:
			staff := boss
			if k.staff == store.PlatformSupport {
				staff = sup
			}
			x, err := f.store.StartSupportSession(ctx, f.acmeID, staff.ID, "matrix", k.role, time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			n.UserID, n.OrgID, n.SupportSessionID = staff.ID, f.acmeID, x.ID
		case k.staff == store.PlatformAdmin:
			n.UserID = boss.ID
		case k.staff == store.PlatformSupport:
			n.UserID = sup.ID
		default:
			email := k.role + "@acme.test"
			if k.role == "" {
				email = "owner@acme.test"
			}
			u, err := f.store.UserByEmail(ctx, email)
			if err != nil {
				t.Fatal(err)
			}
			n.UserID = u.ID
			if k.scope == store.ScopeOrg {
				n.OrgID = f.acmeID
			}
		}
		tok, _, err := f.store.CreateSession(ctx, n)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}

	param := regexp.MustCompile(`\{[^}]+\}`)
	for _, op := range ops {
		rule := authz.Policy[op.id]
		path := param.ReplaceAllString(op.path, "zz-none")
		body := ""
		if op.method == http.MethodPost || op.method == http.MethodPatch || op.method == http.MethodPut {
			body = "{}"
		}
		for _, k := range callerKinds {
			// A fresh session per call: some operations end the session
			// they are called with.
			res := do(t, f.h, op.method, path, token(k), "", body)
			if got, want := !denied(res), expected(rule, k); got != want {
				t.Errorf("%s %s as %s: allowed=%v, want %v (%d %s)", op.method, op.path, k.name, got, want, res.code, res.raw)
			}
		}
	}
}

type humaOp struct{ id string }

func toOp(o *huma.Operation) *humaOp {
	if o == nil {
		return nil
	}
	return &humaOp{id: o.OperationID}
}
