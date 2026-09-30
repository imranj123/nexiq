package api_test

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/blegrant"
	"github.com/nexiq/signage/cloud/internal/store"
)

func TestBluetoothGrants(t *testing.T) {
	f := newAPIFixture(t, nil)
	ctx := context.Background()
	seed := make([]byte, 32)
	signer, _ := blegrant.NewSigner("test-1", seed)
	h := api.New(api.Deps{Store: f.store, Box: testBox(), BLEGrants: signer})
	acme, _ := f.store.OrgBySlug(ctx, "acme")
	nonce := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	f.member(t, "ed@acme.test", store.RoleEditor)
	editor := mobileSession(t, f.store, "ed@acme.test", "acme")

	// A screen in inventory, shipped to Acme: its admins get a setup grant.
	shipped, err := f.store.RegisterDevice(ctx, "SN-BLE-1", "rpi4", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.AssignDevice(ctx, shipped.ID, acme.ID, "", true); err != nil {
		t.Fatal(err)
	}
	body := `{"device_id":"` + shipped.ID + `","setup_nonce":"` + nonce + `"}`
	if r := do(t, h, http.MethodPost, "/v1/devices/setup-grants", editor, "", body); r.code != http.StatusForbidden {
		t.Fatalf("an editor: %d %s", r.code, r.raw)
	}
	r := do(t, h, http.MethodPost, "/v1/devices/setup-grants", f.acmeToken, "", body)
	if r.code != http.StatusOK {
		t.Fatalf("grant: %d %s", r.code, r.raw)
	}
	g := decodeGrant(t, r.body["grant"].(string), signer)
	if g.Type != blegrant.Setup || g.Device != shipped.ID || g.Nonce != nonce || g.Org != acme.ID || g.KeyID != "test-1" {
		t.Fatalf("grant %+v", g)
	}
	// Anything else looks like no screen at all: another organization's,
	// one already active, or none.
	globex, _ := f.store.OrgBySlug(ctx, "globex")
	theirs, _ := f.store.RegisterDevice(ctx, "SN-BLE-2", "rpi4", "")
	_, _ = f.store.AssignDevice(ctx, theirs.ID, globex.ID, "", true)
	for name, id := range map[string]string{"another org's": theirs.ID, "active": f.acmeDeviceID, "unknown": "dev_nope"} {
		b := `{"device_id":"` + id + `","setup_nonce":"` + nonce + `"}`
		if r := do(t, h, http.MethodPost, "/v1/devices/setup-grants", f.acmeToken, "", b); r.code != http.StatusNotFound {
			t.Errorf("%s: %d %s", name, r.code, r.raw)
		}
	}
	if r := do(t, h, http.MethodPost, "/v1/devices/setup-grants", f.acmeToken, "", `{"device_id":"x","setup_nonce":"short"}`); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("bad nonce: %d", r.code)
	}

	// Owner grants for the organization's own screens.
	r = do(t, h, http.MethodPost, "/v1/devices/"+f.acmeDeviceID+"/owner-grants", f.acmeToken, "", `{"setup_nonce":"`+nonce+`"}`)
	if r.code != http.StatusOK {
		t.Fatalf("owner grant: %d %s", r.code, r.raw)
	}
	if g := decodeGrant(t, r.body["grant"].(string), signer); g.Type != blegrant.Owner || g.Device != f.acmeDeviceID {
		t.Fatalf("owner grant %+v", g)
	}
	if r := do(t, h, http.MethodPost, "/v1/devices/"+f.globexDeviceID+"/owner-grants", f.acmeToken, "", `{"setup_nonce":"`+nonce+`"}`); r.code != http.StatusNotFound {
		t.Fatalf("another org's screen: %d", r.code)
	}

	// The beacon key is made once, and stays.
	first := do(t, h, http.MethodGet, "/v1/org/ble", f.acmeToken, "", "")
	second := do(t, h, http.MethodGet, "/v1/org/ble", f.acmeToken, "", "")
	key, _ := base64.StdEncoding.DecodeString(first.body["beacon_key"].(string))
	if first.code != http.StatusOK || len(key) != 32 || first.body["beacon_key"] != second.body["beacon_key"] || first.body["owner_service"] != true {
		t.Fatalf("beacon key: %s %s", first.raw, second.raw)
	}
	if r := do(t, h, http.MethodGet, "/v1/org/ble", editor, "", ""); r.code != http.StatusForbidden {
		t.Fatalf("an editor reads the beacon key: %d", r.code)
	}

	// Without a signing key, grants are off and the phone uses the code.
	off := api.New(api.Deps{Store: f.store, Box: testBox()})
	if r := do(t, off, http.MethodPost, "/v1/devices/setup-grants", f.acmeToken, "", body); r.code != http.StatusServiceUnavailable {
		t.Fatalf("no key: %d", r.code)
	}
}

func decodeGrant(t *testing.T, tok string, s *blegrant.Signer) blegrant.Grant {
	t.Helper()
	p64, s64, _ := strings.Cut(tok, ".")
	payload, _ := base64.RawURLEncoding.DecodeString(p64)
	sig, _ := base64.RawURLEncoding.DecodeString(s64)
	pub, _ := base64.StdEncoding.DecodeString(s.PublicKey())
	if !ed25519.Verify(pub, payload, sig) {
		t.Fatal("the grant's signature doesn't verify")
	}
	var g blegrant.Grant
	if err := json.Unmarshal(payload, &g); err != nil {
		t.Fatal(err)
	}
	return g
}
