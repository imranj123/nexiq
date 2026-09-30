package authz

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/store"
)

var update = flag.Bool("update", false, "rewrite testdata/policy.golden from the policy")

// render lists the policy, one operation per line, so any change to who
// may do what shows up as a reviewable diff of testdata/policy.golden.
func render() string {
	names := map[Scope]string{Public: "public", Signed: "signed", Session: "session", Account: "account", Org: "org", Platform: "platform"}
	lines := make([]string, 0, len(Policy))
	for id, r := range Policy {
		who := names[r.Scope]
		switch r.Scope {
		case Org:
			who += " " + r.MinRole + "+"
		case Platform:
			who += " " + strings.Join(r.Staff, ",")
		}
		if r.Feature != "" {
			who += " feature:" + r.Feature
		}
		if r.UnpaidFrom != billing.Good {
			who += " unpaid:" + r.UnpaidFrom.String()
		}
		lines = append(lines, fmt.Sprintf("%-28s %s", id, who))
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n") + "\n"
}

func TestPolicyGolden(t *testing.T) {
	path := filepath.Join("testdata", "policy.golden")
	got := render()
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/authz -update)", err)
	}
	if got != string(want) {
		t.Fatalf("the authorization policy changed; review, then run go test ./internal/authz -update:\n%s", got)
	}
}

func TestCheck(t *testing.T) {
	member := func(role string) Caller {
		return Caller{Signed: true, SessionScope: store.ScopeOrg, OrgRole: role}
	}
	for _, c := range []struct {
		op   string
		who  Caller
		want Denial
	}{
		{"login", Caller{}, Allowed},
		{"get-me", Caller{}, NeedSession},
		{"get-me", Caller{Signed: true, SessionScope: store.ScopeOrg, Support: true}, Allowed},
		{"list-sessions", Caller{Signed: true, SessionScope: store.ScopeOrg, Support: true}, Forbidden},
		{"list-devices", member(store.RoleViewer), Allowed},
		{"claim-device", member(store.RoleEditor), Forbidden},
		{"claim-device", member(store.RoleAdmin), Allowed},
		{"import-menu-csv", member(store.RoleViewer), Forbidden},
		{"import-menu-csv", member(store.RoleEditor), Allowed},
		{"import-menu-csv", Caller{Signed: true, SessionScope: store.ScopeOrg, OrgRole: store.RoleEditor, Dunning: billing.Locked}, PaymentRequired},
		{"list-devices", Caller{Signed: true, SessionScope: store.ScopeAccount}, NeedOrg},
		{"list-devices", Caller{Signed: true, SessionScope: store.ScopePlatform, PlatformRole: store.PlatformAdmin}, NeedPlatform},
		{"list-orgs", Caller{Signed: true, SessionScope: store.ScopePlatform, PlatformRole: store.PlatformSupport}, Allowed},
		{"suspend-org", Caller{Signed: true, SessionScope: store.ScopePlatform, PlatformRole: store.PlatformSupport}, Forbidden},
		{"list-orgs", member(store.RoleOwner), Forbidden},
		{"list-my-orgs", Caller{Signed: true, SessionScope: store.ScopePlatform, PlatformRole: store.PlatformAdmin}, Forbidden},
		// Dunning: overdue changes nothing; locked stops editing; frozen
		// stops the rest; reading and releasing screens always work.
		{"update-playlist", Caller{Signed: true, SessionScope: store.ScopeOrg, OrgRole: store.RoleOwner, Dunning: billing.Overdue}, Allowed},
		{"update-playlist", Caller{Signed: true, SessionScope: store.ScopeOrg, OrgRole: store.RoleOwner, Dunning: billing.Locked}, PaymentRequired},
		{"claim-device", Caller{Signed: true, SessionScope: store.ScopeOrg, OrgRole: store.RoleOwner, Dunning: billing.Locked}, PaymentRequired},
		{"update-device", Caller{Signed: true, SessionScope: store.ScopeOrg, OrgRole: store.RoleOwner, Dunning: billing.Locked}, Allowed},
		{"update-device", Caller{Signed: true, SessionScope: store.ScopeOrg, OrgRole: store.RoleOwner, Dunning: billing.Frozen}, PaymentRequired},
		{"list-playlists", Caller{Signed: true, SessionScope: store.ScopeOrg, OrgRole: store.RoleOwner, Dunning: billing.Frozen}, Allowed},
		{"delete-device", Caller{Signed: true, SessionScope: store.ScopeOrg, OrgRole: store.RoleOwner, Dunning: billing.Frozen}, Allowed},
		{"remove-member", Caller{Signed: true, SessionScope: store.ScopeOrg, OrgRole: store.RoleOwner, Dunning: billing.Frozen}, Allowed},
		// The member still needs the role: dunning never grants.
		{"update-playlist", Caller{Signed: true, SessionScope: store.ScopeOrg, OrgRole: store.RoleViewer, Dunning: billing.Frozen}, Forbidden},
	} {
		got, err := Check(c.op, c.who)
		if err != nil || got != c.want {
			t.Errorf("%s as %+v: %v %v, want %v", c.op, c.who, got, err, c.want)
		}
	}
	if _, err := Check("no-such-op", Caller{}); err == nil {
		t.Error("an unknown operation was not an error")
	}
	if !AtLeast("owner", "viewer") || AtLeast("viewer", "editor") || AtLeast("", "viewer") {
		t.Error("AtLeast")
	}
}
