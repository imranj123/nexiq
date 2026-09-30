package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// SecretBox seals small secrets (TOTP keys) for storage with AES-256-GCM
// under the deployment's data key. A sealed value names the key that sealed
// it, so the key can rotate: new values use the current key, and previous
// keys still open old ones.
type SecretBox struct {
	current string
	keys    map[string]cipher.AEAD
}

// ErrSealed means a sealed value is malformed, was sealed under an unknown
// key, or was tampered with.
var ErrSealed = errors.New("auth: cannot open sealed value")

// NewSecretBox builds a box from 32-byte keys: the current one first, then
// any previous ones still needed to open old values.
func NewSecretBox(current []byte, previous ...[]byte) (*SecretBox, error) {
	b := &SecretBox{keys: map[string]cipher.AEAD{}}
	for i, k := range append([][]byte{current}, previous...) {
		if len(k) != 32 {
			return nil, errors.New("auth: a data key is 32 bytes")
		}
		block, err := aes.NewCipher(k)
		if err != nil {
			return nil, err
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(k)
		id := hex.EncodeToString(sum[:4])
		b.keys[id] = gcm
		if i == 0 {
			b.current = id
		}
	}
	return b, nil
}

// Seal encrypts plaintext; purpose is bound in as associated data, so a
// value sealed for one purpose cannot be passed off as another.
func (b *SecretBox) Seal(plaintext, purpose string) (string, error) {
	gcm := b.keys[b.current]
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nonce, nonce, []byte(plaintext), []byte(purpose))
	return "v1." + b.current + "." + base64.RawURLEncoding.EncodeToString(ct), nil
}

// Open decrypts a value from Seal with the same purpose.
func (b *SecretBox) Open(sealed, purpose string) (string, error) {
	parts := strings.SplitN(sealed, ".", 3)
	if len(parts) != 3 || parts[0] != "v1" {
		return "", ErrSealed
	}
	gcm, ok := b.keys[parts[1]]
	if !ok {
		return "", ErrSealed
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(raw) < gcm.NonceSize() {
		return "", ErrSealed
	}
	pt, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], []byte(purpose))
	if err != nil {
		return "", ErrSealed
	}
	return string(pt), nil
}
