package devicewire

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base32"
	"errors"
	"strings"
)

// A device's identity is its P-256 key. Its id is derived from the public
// key, so nobody can claim an id without holding the matching private key.

var idEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// DeviceIDLength is how many characters a device id has.
const DeviceIDLength = 20

// DeviceID derives a device's id from its public key (DER
// SubjectPublicKeyInfo): the first 20 characters of the lowercase base32 of
// its SHA-256 (100 bits).
func DeviceID(spki []byte) string {
	sum := sha256.Sum256(spki)
	return strings.ToLower(idEncoding.EncodeToString(sum[:]))[:DeviceIDLength]
}

// ValidDeviceID reports whether id has the form DeviceID produces.
func ValidDeviceID(id string) bool {
	if len(id) != DeviceIDLength {
		return false
	}
	for _, c := range id {
		if (c < 'a' || c > 'z') && (c < '2' || c > '7') {
			return false
		}
	}
	return true
}

// HelloDigest is what hello's signature covers: the challenge's nonce, the
// device's id and the host the device connected to, so a signature can't be
// replayed to another session, id or cloud.
func HelloDigest(nonce []byte, deviceID, host string) []byte {
	h := sha256.New()
	h.Write([]byte("nexiq-hello-v1\x00"))
	h.Write(nonce)
	h.Write([]byte{0})
	h.Write([]byte(deviceID))
	h.Write([]byte{0})
	h.Write([]byte(strings.ToLower(host)))
	return h.Sum(nil)
}

// SignHello signs a challenge with the device's key.
func SignHello(key *ecdsa.PrivateKey, nonce []byte, deviceID, host string) ([]byte, error) {
	return ecdsa.SignASN1(rand.Reader, key, HelloDigest(nonce, deviceID, host))
}

// Identity errors.
var (
	ErrBadKey       = errors.New("devicewire: not a P-256 public key")
	ErrIDMismatch   = errors.New("devicewire: the device id is not derived from the key")
	ErrBadSignature = errors.New("devicewire: the signature does not verify")
)

// ParsePublicKey parses a DER SubjectPublicKeyInfo holding a P-256 key.
func ParsePublicKey(spki []byte) (*ecdsa.PublicKey, error) {
	k, err := x509.ParsePKIXPublicKey(spki)
	if err != nil {
		return nil, ErrBadKey
	}
	pub, ok := k.(*ecdsa.PublicKey)
	if !ok || pub.Curve != elliptic.P256() {
		return nil, ErrBadKey
	}
	return pub, nil
}

// VerifyHello checks that spki is a P-256 key, that deviceID derives from
// it, and that sig signs the challenge for this id and host.
func VerifyHello(spki, nonce []byte, deviceID, host string, sig []byte) error {
	pub, err := ParsePublicKey(spki)
	if err != nil {
		return err
	}
	if DeviceID(spki) != deviceID {
		return ErrIDMismatch
	}
	if !ecdsa.VerifyASN1(pub, HelloDigest(nonce, deviceID, host), sig) {
		return ErrBadSignature
	}
	return nil
}

// NewKey makes a device key.
func NewKey() (*ecdsa.PrivateKey, error) {
	return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
}

// PublicDER is the DER SubjectPublicKeyInfo of key's public half.
func PublicDER(key *ecdsa.PrivateKey) ([]byte, error) {
	return x509.MarshalPKIXPublicKey(&key.PublicKey)
}
