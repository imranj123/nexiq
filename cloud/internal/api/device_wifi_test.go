package api_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"slices"
	"testing"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/blegrant"
	"github.com/nexiq/signage/cloud/internal/store"
)

// A sealed string from protocol/wifi-seal/vectors.json: its shape is all
// the cloud checks.
const sealedWifi = "v1.BNZak5d8qj0bCBhS_1ennkZfFmBXcwS66tUF3TpIWJzzUBheiVNy32Ih6joTdVfkc_3bZ1XwW9UHw8Uz_OnJEoU.AAECAwQFBgcICQoL.LoU3wLo6_FzQ98H35TW--sRuxrgMzY1aly8dROK9GIvX_Ep_CPhBEJ6Ng0hDj9WYExGlG2-JOJ8KAVkrAqdstyHSn9ecW6yo"

func TestChangingWifiThroughTheCloud(t *testing.T) {
	f := newAPIFixture(t, nil)
	ctx := context.Background()
	body := `{"ssid":"Venue-5G","sealed":"` + sealedWifi + `"}`
	path := "/v1/devices/" + f.acmeDeviceID + "/wifi"

	// A screen from before P14 has no sealing key.
	if r := do(t, f.h, http.MethodPost, path, f.acmeToken, "", body); r.code != http.StatusConflict {
		t.Fatalf("no sealing key: %d %s", r.code, r.raw)
	}
	if _, err := f.platform.Exec(ctx,
		`UPDATE devices SET sealing_key = 'MFkw...', capabilities = '{key,wifi}' WHERE id = $1`, f.acmeDeviceID); err != nil {
		t.Fatal(err)
	}
	if r := do(t, f.h, http.MethodGet, "/v1/devices/"+f.acmeDeviceID, f.acmeToken, "", ""); r.body["sealing_key"] != "MFkw..." {
		t.Fatalf("device: %s", r.raw)
	}

	// Admins only.
	f.member(t, "pub@acme.test", store.RolePublisher)
	publisher := mobileSession(t, f.store, "pub@acme.test", "acme")
	if r := do(t, f.h, http.MethodPost, path, publisher, "", body); r.code != http.StatusForbidden {
		t.Fatalf("a publisher: %d %s", r.code, r.raw)
	}
	if r := do(t, f.h, http.MethodPost, path, f.acmeToken, "", `{"ssid":"Venue-5G","sealed":"hunter22"}`); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("an unsealed password: %d %s", r.code, r.raw)
	}
	r := do(t, f.h, http.MethodPost, path, f.acmeToken, "", body)
	if r.code != http.StatusAccepted || r.body["name"] != "wifi" {
		t.Fatalf("change: %d %s", r.code, r.raw)
	}
	if _, ok := r.body["args"]; ok {
		t.Fatalf("the sealed credentials came back: %s", r.raw)
	}
	id := r.body["id"].(string)

	// The screen answers; the sealed string is dropped once it's final.
	if err := f.store.CompleteCommand(ctx, f.acmeDeviceID, id, store.CommandSucceeded, "", []byte(`{"accepted":true}`)); err != nil {
		t.Fatal(err)
	}
	var args string
	if err := f.platform.QueryRow(ctx, `SELECT args::text FROM device_commands WHERE id = $1`, id).Scan(&args); err != nil || args != "{}" {
		t.Fatalf("args after completion: %q %v", args, err)
	}
	list := do(t, f.h, http.MethodGet, "/v1/devices/"+f.acmeDeviceID+"/commands", f.acmeToken, "", "")
	if list.code != http.StatusOK {
		t.Fatalf("list: %d", list.code)
	}

	// Another organization's screen looks like none.
	if r := do(t, f.h, http.MethodPost, "/v1/devices/"+f.globexDeviceID+"/wifi", f.acmeToken, "", body); r.code != http.StatusNotFound {
		t.Fatalf("another org's screen: %d", r.code)
	}
}

func TestOwnerGrantScopes(t *testing.T) {
	f := newAPIFixture(t, nil)
	signer, _ := blegrant.NewSigner("test-1", make([]byte, 32))
	h := api.New(api.Deps{Store: f.store, Box: testBox(), BLEGrants: signer})
	nonce := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	path := "/v1/devices/" + f.acmeDeviceID + "/owner-grants"
	f.member(t, "pub@acme.test", store.RolePublisher)
	publisher := mobileSession(t, f.store, "pub@acme.test", "acme")

	scopes := func(tok, body string) ([]string, int) {
		t.Helper()
		r := do(t, h, http.MethodPost, path, tok, "", body)
		if r.code != http.StatusOK {
			return nil, r.code
		}
		return decodeGrant(t, r.body["grant"].(string), signer).Scopes, r.code
	}
	if got, _ := scopes(publisher, `{"setup_nonce":"`+nonce+`"}`); !slices.Equal(got, []string{"remote"}) {
		t.Fatalf("default scopes %v", got)
	}
	if _, code := scopes(publisher, `{"setup_nonce":"`+nonce+`","scopes":["remote","wifi"]}`); code != http.StatusForbidden {
		t.Fatalf("a publisher asked for wifi: %d", code)
	}
	if got, _ := scopes(f.acmeToken, `{"setup_nonce":"`+nonce+`","scopes":["wifi","remote"]}`); !slices.Equal(got, []string{"remote", "wifi"}) {
		t.Fatalf("an admin's scopes %v", got)
	}
}
