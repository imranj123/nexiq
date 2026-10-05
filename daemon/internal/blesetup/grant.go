package blesetup

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Grant kinds.
const (
	GrantSetup = "setup"
	GrantOwner = "owner"
)

// Grant is what the cloud signs to let one phone into one screen
// (protocol/ble-setup.md, "Grants").
type Grant struct {
	V     int    `json:"v"`
	KeyID string `json:"kid"`
	Type  string `json:"typ"`
	// Device is the screen's id; Nonce its setup_nonce when the phone read Info.
	Device string `json:"dev"`
	Nonce  string `json:"dn"`
	Org    string `json:"org"`
	// User is who asked for it.
	User    string `json:"sub"`
	Expires int64  `json:"exp"`
	// Scopes limit an owner grant ("remote", "wifi"); none is every
	// operation, as grants from before P14 had.
	Scopes []string `json:"scp,omitempty"`
}

// Owner grant scopes.
const (
	ScopeRemote = "remote"
	ScopeWifi   = "wifi"
)

// Allows reports whether the grant covers scope.
func (g *Grant) Allows(scope string) bool {
	if g == nil {
		return false
	}
	if g.Scopes == nil {
		return true
	}
	for _, s := range g.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// GrantKeys are the cloud keys a screen trusts, by id.
type GrantKeys map[string]ed25519.PublicKey

// LoadGrantKeys reads a key file: one "<kid> <base64 Ed25519 public key>"
// per line; blank lines and # comments are ignored. A missing file means no
// keys: every screen then needs the code.
func LoadGrantKeys(path string) (GrantKeys, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // G304: the image's own key file
	if errors.Is(err, os.ErrNotExist) {
		return GrantKeys{}, nil
	}
	if err != nil {
		return nil, err
	}
	return ParseGrantKeys(raw)
}

// ParseGrantKeys parses a key file's contents.
func ParseGrantKeys(raw []byte) (GrantKeys, error) {
	keys := GrantKeys{}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		kid, b64, ok := strings.Cut(line, " ")
		key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
		if !ok || err != nil || len(key) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("blesetup: grant key file, line %d: want \"<kid> <base64 Ed25519 key>\"", n)
		}
		keys[kid] = ed25519.PublicKey(key)
	}
	return keys, sc.Err()
}

// SignGrant makes a token: base64url(payload) "." base64url(signature). The
// cloud signs its own way; this is for tests and the vectors.
func SignGrant(g Grant, key ed25519.PrivateKey) (string, error) {
	payload, err := json.Marshal(g)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	return enc.EncodeToString(payload) + "." + enc.EncodeToString(ed25519.Sign(key, payload)), nil
}

// ErrGrant is a grant that isn't valid here.
var ErrGrant = errors.New("blesetup: the grant isn't valid for this screen")

// Expect is what a grant must say for the screen checking it.
type Expect struct {
	Type, Device, Nonce string
	// Org is the screen's organization (owner grants).
	Org string
	// Now, when the clock is synchronized; zero skips the expiry check (a
	// new screen may not know the time yet, and the nonce keeps it fresh).
	Now time.Time
}

// VerifyGrant checks a token against keys and what's expected.
func VerifyGrant(token string, keys GrantKeys, want Expect) (*Grant, error) {
	enc := base64.RawURLEncoding
	p64, s64, ok := strings.Cut(token, ".")
	if !ok || len(token) > 4096 {
		return nil, ErrGrant
	}
	payload, err1 := enc.DecodeString(p64)
	sig, err2 := enc.DecodeString(s64)
	if err1 != nil || err2 != nil {
		return nil, ErrGrant
	}
	var g Grant
	if err := json.Unmarshal(payload, &g); err != nil || g.V != 1 {
		return nil, ErrGrant
	}
	key, ok := keys[g.KeyID]
	if !ok || !ed25519.Verify(key, payload, sig) {
		return nil, ErrGrant
	}
	if g.Type != want.Type || g.Device != want.Device || g.Nonce == "" || g.Nonce != want.Nonce {
		return nil, ErrGrant
	}
	if want.Type == GrantOwner && (want.Org == "" || g.Org != want.Org) {
		return nil, ErrGrant
	}
	if !want.Now.IsZero() && want.Now.Unix() >= g.Expires {
		return nil, ErrGrant
	}
	return &g, nil
}
