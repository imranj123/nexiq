package api

import (
	"context"
	"encoding/base64"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/authz"
	"github.com/nexiq/signage/cloud/internal/blegrant"
	"github.com/nexiq/signage/cloud/internal/store"
)

// grantsPerHour bounds the BLE grants one person asks for.
const grantsPerHour = 60

// SetupGrantRequest asks to set a pre-assigned screen up over Bluetooth.
type SetupGrantRequest struct {
	DeviceID   string `json:"device_id" maxLength:"64" doc:"The screen's id, from its Info characteristic."`
	SetupNonce string `json:"setup_nonce" maxLength:"64" doc:"The screen's setup_nonce, from the same read: the grant is good for that one connection."`
}

// OwnerGrantRequest asks to reach a screen the organization owns over Bluetooth.
type OwnerGrantRequest struct {
	SetupNonce string   `json:"setup_nonce" maxLength:"64" doc:"The screen's setup_nonce, from its Info characteristic."`
	Scopes     []string `json:"scopes,omitempty" maxItems:"2" enum:"remote,wifi" doc:"What the phone may do: remote (the remote's commands and identify) and wifi (change its network, admins only). Default remote."`
}

// BLEGrant lets a phone into one screen over Bluetooth, once.
type BLEGrant struct {
	Grant     string    `json:"grant" doc:"Present it to the screen in the grant operation (protocol/ble-setup.md)."`
	ExpiresAt time.Time `json:"expires_at"`
}

// OrgBLE is what the organization's phones need to recognize its screens.
type OrgBLE struct {
	BeaconKey    string `json:"beacon_key" doc:"32 bytes, base64. Claimed screens advertise HMAC tokens under it (protocol/ble-setup.md, \"Advertising\")."`
	OwnerService bool   `json:"owner_service" doc:"Whether the organization's screens offer the remote, Wi-Fi changes and identify over Bluetooth."`
}

type ownerGrantInput struct {
	ID   string `path:"id" maxLength:"64"`
	Body OwnerGrantRequest
}

func (s *server) registerBLE(api huma.API) {
	huma.Register(api, operation("create-ble-setup-grant", http.MethodPost, "/v1/devices/setup-grants",
		"Let this phone set a pre-assigned screen up", "devices",
		withErrors(http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusTooManyRequests, http.StatusServiceUnavailable),
		withDescription("For a screen assigned to the organization and shipped (in inventory), the grant replaces the code on the TV. "+
			"Any other screen answers 404, and the phone falls back to the code.")), s.createSetupGrant)
	huma.Register(api, operation("create-ble-owner-grant", http.MethodPost, "/v1/devices/{id}/owner-grants",
		"Let this phone reach a screen over Bluetooth", "devices",
		withErrors(http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity, http.StatusTooManyRequests, http.StatusServiceUnavailable)),
		s.createOwnerGrant)
	huma.Register(api, operation("get-org-ble", http.MethodGet, "/v1/org/ble",
		"The organization's Bluetooth beacon key", "organization"), s.getOrgBLE)
}

func (s *server) grantSigner() (*blegrant.Signer, error) {
	if s.bleGrants == nil {
		return nil, problem(http.StatusServiceUnavailable, CodeUnavailable, "Bluetooth grants aren't set up on this server; confirm the code on the screen instead.")
	}
	return s.bleGrants, nil
}

func validNonce(n string) bool {
	b, err := base64.StdEncoding.DecodeString(n)
	return err == nil && len(b) == 16
}

func (s *server) issue(ctx context.Context, kind string, d *store.Device, nonce string, scopes []string) (*bodyOut[BLEGrant], error) {
	signer, err := s.grantSigner()
	if err != nil {
		return nil, err
	}
	c := caller(ctx)
	if err := s.limit(ctx, "ble-grant:"+c.User().ID, grantsPerHour, time.Hour,
		"Too many Bluetooth grants; wait a little."); err != nil {
		return nil, err
	}
	exp := time.Now().Add(blegrant.TTL).UTC().Truncate(time.Second)
	tok, err := signer.Sign(blegrant.Grant{
		Type: kind, Device: d.ID, Nonce: nonce, Org: c.OrgID(), User: c.User().ID, Expires: exp.Unix(), Scopes: scopes,
	})
	if err != nil {
		return nil, err
	}
	var detail map[string]any
	if scopes != nil {
		detail = map[string]any{"scopes": scopes}
	}
	if err := s.audit(ctx, "device.ble_"+kind+"_granted", "device", d.ID, detail); err != nil {
		return nil, err
	}
	return &bodyOut[BLEGrant]{Body: BLEGrant{Grant: tok, ExpiresAt: exp}}, nil
}

func (s *server) createSetupGrant(ctx context.Context, in *struct{ Body SetupGrantRequest }) (*bodyOut[BLEGrant], error) {
	if !validNonce(in.Body.SetupNonce) {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "setup_nonce is the screen's 16-byte nonce, base64.")
	}
	d, err := s.store.InventoryDevice(ctx, in.Body.DeviceID)
	// Only a screen this organization is expecting: anything else looks the
	// same as no screen at all.
	if err != nil || d.OrgID != caller(ctx).OrgID() || d.Status != store.DeviceShipped {
		return nil, problem(http.StatusNotFound, CodeNotFound, "That screen isn't waiting to join this organization; confirm the code on it instead.")
	}
	return s.issue(ctx, blegrant.Setup, d, in.Body.SetupNonce, nil)
}

func (s *server) createOwnerGrant(ctx context.Context, in *ownerGrantInput) (*bodyOut[BLEGrant], error) {
	if !validNonce(in.Body.SetupNonce) {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "setup_nonce is the screen's 16-byte nonce, base64.")
	}
	scopes, err := ownerScopes(ctx, in.Body.Scopes)
	if err != nil {
		return nil, err
	}
	orgID := caller(ctx).OrgID()
	d, err := s.store.DeviceByID(ctx, orgID, in.ID)
	if err != nil {
		return nil, problem(http.StatusNotFound, CodeNotFound, "No such screen.")
	}
	if _, owner, err := blegrant.BeaconKey(ctx, s.store, s.box, orgID); err != nil {
		return nil, err
	} else if !owner {
		return nil, problem(http.StatusConflict, CodeConflict, "This organization has Bluetooth access to its screens turned off.")
	}
	return s.issue(ctx, blegrant.Owner, d, in.Body.SetupNonce, scopes)
}

// ownerScopes are the scopes an owner grant carries: remote by default, and
// wifi only for admins (as POST /v1/devices/{id}/wifi).
func ownerScopes(ctx context.Context, asked []string) ([]string, error) {
	if len(asked) == 0 {
		return []string{blegrant.ScopeRemote}, nil
	}
	scopes := []string{}
	for _, sc := range []string{blegrant.ScopeRemote, blegrant.ScopeWifi} {
		if slices.Contains(asked, sc) {
			scopes = append(scopes, sc)
		}
	}
	if slices.Contains(scopes, blegrant.ScopeWifi) && !authz.AtLeast(caller(ctx).Role(), store.RoleAdmin) {
		return nil, problem(http.StatusForbidden, CodeForbidden, "Only admins can change a screen's Wi-Fi.")
	}
	return scopes, nil
}

func (s *server) getOrgBLE(ctx context.Context, _ *struct{}) (*bodyOut[OrgBLE], error) {
	key, owner, err := blegrant.BeaconKey(ctx, s.store, s.box, caller(ctx).OrgID())
	if err != nil {
		return nil, err
	}
	return &bodyOut[OrgBLE]{Body: OrgBLE{BeaconKey: base64.StdEncoding.EncodeToString(key), OwnerService: owner}}, nil
}
