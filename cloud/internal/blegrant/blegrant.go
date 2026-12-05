// Package blegrant signs the grants that let a phone into a screen over
// Bluetooth (protocol/ble-setup.md, "Grants"; ADR 0018): a setup grant for
// a screen pre-assigned to the phone user's organization, an owner grant
// for a screen it owns. The screen verifies them offline with the public
// key its OS image carries.
package blegrant

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

// Kinds.
const (
	Setup      = "setup"
	Owner      = "owner"
	Management = "management"
)

// TTL is how long a grant is good for. The screen's nonce makes it single
// use; this bounds it on screens whose clock is right.
const TTL = 10 * time.Minute

// Grant is the signed payload. Field order and names are the protocol's.
type Grant struct {
	V       int    `json:"v"`
	KeyID   string `json:"kid"`
	Type    string `json:"typ"`
	Device  string `json:"dev"`
	Nonce   string `json:"dn"`
	Org     string `json:"org"`
	User    string `json:"sub"`
	Expires int64  `json:"exp"`
	// Role is set on a management grant (protocol/ble-setup.md).
	Role string `json:"role,omitempty"`
	// Scopes limit an owner grant (ScopeRemote, ScopeWifi).
	Scopes []string `json:"scp,omitempty"`
}

// Owner grant scopes (protocol/ble-setup.md, "Owner operations").
const (
	ScopeRemote = "remote"
	ScopeWifi   = "wifi"
)

// Signer signs grants with one key.
type Signer struct {
	kid string
	key ed25519.PrivateKey
}

// NewSigner returns a signer for the Ed25519 seed (32 bytes).
func NewSigner(kid string, seed []byte) (*Signer, error) {
	if kid == "" || len(seed) != ed25519.SeedSize {
		return nil, errors.New("blegrant: a key id and a 32-byte seed are required")
	}
	return &Signer{kid: kid, key: ed25519.NewKeyFromSeed(seed)}, nil
}

// KeyID is the key's id.
func (s *Signer) KeyID() string { return s.kid }

// PublicKey is the key screens trust, base64: a line of
// /etc/nexiq/setup-grant-keys is "<kid> <this>".
func (s *Signer) PublicKey() string {
	return base64.StdEncoding.EncodeToString(s.key.Public().(ed25519.PublicKey))
}

// Sign fills in the version and key id and signs g: base64url(payload) "."
// base64url(signature).
func (s *Signer) Sign(g Grant) (string, error) {
	g.V, g.KeyID = 1, s.kid
	payload, err := json.Marshal(g)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	return enc.EncodeToString(payload) + "." + enc.EncodeToString(ed25519.Sign(s.key, payload)), nil
}
