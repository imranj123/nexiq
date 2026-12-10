package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/blegrant"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

func TestManagementApprovalRequiresOwnerRoleAndBindsTheLiveChallenge(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	signer, _ := blegrant.NewSigner("management-test", make([]byte, 32))
	h := api.New(api.Deps{Store: f.store, Box: testBox(), BLEGrants: signer, Link: link})
	path := "/v1/devices/" + f.acmeDeviceID + "/management-approvals"
	// A canonical base64url challenge has zero padding bits in its last digit.
	body := `{"nonce":"` + strings.Repeat("A", 43) + `"}`
	for _, role := range []string{store.RoleViewer, store.RoleEditor, store.RolePublisher} {
		email := role + "@acme.test"
		f.member(t, email, role)
		token := mobileSession(t, f.store, email, "acme")
		if r := do(t, h, http.MethodPost, path, token, "", body); r.code != 403 {
			t.Fatalf("%s approval: %d %s", role, r.code, r.raw)
		}
	}
	if r := do(t, h, http.MethodPost, path, f.acmeToken, "", body); r.code != 409 {
		t.Fatalf("offline: %d %s", r.code, r.raw)
	}
	link.online[f.acmeDeviceID] = true
	if r := do(t, h, http.MethodPost, path, f.acmeToken, "", `{"nonce":"bad"}`); r.code != 422 {
		t.Fatalf("bad challenge: %d", r.code)
	}
	if r := do(t, h, http.MethodPost, "/v1/devices/"+f.globexDeviceID+"/management-approvals", f.acmeToken, "", body); r.code != 404 {
		t.Fatalf("other organization: %d", r.code)
	}
	r := do(t, h, http.MethodPost, path, f.acmeToken, "", body)
	if r.code != 202 {
		t.Fatalf("approval: %d %s", r.code, r.raw)
	}
	messages := link.messages(devicewire.TypeCommand)
	if len(messages) != 1 {
		t.Fatalf("delivery: %+v", messages)
	}
	raw, _ := json.Marshal(messages[0].payload)
	var command devicewire.Command
	if err := json.Unmarshal(raw, &command); err != nil {
		t.Fatal(err)
	}
	var args struct {
		Grant string `json:"grant"`
	}
	if err := json.Unmarshal(command.Args, &args); err != nil {
		t.Fatal(err)
	}
	grant := decodeGrant(t, args.Grant, signer)
	if grant.Type != "management" || grant.Role != store.RoleOwner || grant.Device != f.acmeDeviceID || grant.Nonce != strings.Repeat("A", 43) || grant.Org != f.acmeID {
		t.Fatalf("binding: %+v", grant)
	}
	if ttl := time.Until(time.Unix(grant.Expires, 0)); ttl <= 0 || ttl > 2*time.Minute {
		t.Fatalf("expiry %v", ttl)
	}
	if strings.Contains(r.raw, args.Grant) {
		t.Fatal("approval response leaked signed grant")
	}
	history := do(t, h, http.MethodGet, "/v1/devices/"+f.acmeDeviceID+"/commands", f.acmeToken, "", "")
	if strings.Contains(history.raw, args.Grant) {
		t.Fatal("history leaked signed grant")
	}
	commands, err := f.store.DeviceCommands(context.Background(), f.acmeID, f.acmeDeviceID, 10)
	if err != nil || len(commands) != 1 {
		t.Fatalf("commands: %+v %v", commands, err)
	}
}

func TestLocalManagementGrantWorksForAnOfflineScreenButStillRequiresAnOwner(t *testing.T) {
	f := newAPIFixture(t, nil)
	signer, _ := blegrant.NewSigner("test", make([]byte, 32))
	h := api.New(api.Deps{Store: f.store, Box: testBox(), BLEGrants: signer})
	path := "/v1/devices/" + f.acmeDeviceID + "/management-grants"
	body := `{"nonce":"` + strings.Repeat("A", 43) + `"}`
	f.member(t, "publisher@acme.test", store.RolePublisher)
	publisher := mobileSession(t, f.store, "publisher@acme.test", "acme")
	if r := do(t, h, http.MethodPost, path, publisher, "", body); r.code != 403 {
		t.Fatalf("publisher: %d", r.code)
	}
	r := do(t, h, http.MethodPost, path, f.acmeToken, "", body)
	if r.code != 200 {
		t.Fatalf("local grant: %d %s", r.code, r.raw)
	}
	grant := decodeGrant(t, r.body["grant"].(string), signer)
	if grant.Type != "management" || grant.Role != "owner" || grant.Org != f.acmeID {
		t.Fatalf("scope: %+v", grant)
	}
}
