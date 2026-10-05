// Package wifiseal opens Wi-Fi credentials a phone sealed to this screen,
// so they can travel through the cloud without the cloud reading them
// (protocol/wifi-seal.md).
package wifiseal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Label is the version label: the HKDF info and the start of the AAD.
const Label = "nexiq-wifi-seal-v1"

// NonceSize is the AES-GCM nonce's size.
const NonceSize = 12

// Credentials are what a sealed string holds.
type Credentials struct {
	SSID   string `json:"ssid"`
	PSK    string `json:"psk"`
	Hidden bool   `json:"hidden,omitempty"`
}

// ErrSealed is any sealed string that doesn't open: malformed, for another
// screen, or tampered with.
var ErrSealed = errors.New("wifiseal: the sealed credentials don't open")

// Key is a screen's sealing key.
type Key struct {
	priv *ecdh.PrivateKey
	spki []byte
}

// LoadOrCreate reads the key at dir/sealing.pem, making it on first use.
func LoadOrCreate(dir string) (*Key, error) {
	path := filepath.Join(dir, "sealing.pem")
	raw, err := os.ReadFile(path) //nolint:gosec // G304: the daemon's own data directory
	if errors.Is(err, os.ErrNotExist) {
		priv, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		der, err := x509.MarshalPKCS8PrivateKey(priv)
		if err != nil {
			return nil, err
		}
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
			return nil, err
		}
		if err := os.Rename(tmp, path); err != nil {
			return nil, err
		}
		return FromPrivate(priv)
	}
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("wifiseal: sealing.pem isn't PEM")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("wifiseal: %w", err)
	}
	switch k := k.(type) {
	case *ecdh.PrivateKey:
		return FromPrivate(k)
	default:
		if e, ok := k.(interface {
			ECDH() (*ecdh.PrivateKey, error)
		}); ok {
			p, err := e.ECDH()
			if err != nil {
				return nil, err
			}
			return FromPrivate(p)
		}
	}
	return nil, errors.New("wifiseal: sealing.pem isn't a P-256 key")
}

// FromPrivate wraps a P-256 private key.
func FromPrivate(priv *ecdh.PrivateKey) (*Key, error) {
	if priv.Curve() != ecdh.P256() {
		return nil, errors.New("wifiseal: the sealing key must be P-256")
	}
	spki, err := x509.MarshalPKIXPublicKey(priv.PublicKey())
	if err != nil {
		return nil, err
	}
	return &Key{priv: priv, spki: spki}, nil
}

// PublicBase64 is the public key as hello's sealing_key: base64 DER SPKI.
func (k *Key) PublicBase64() string { return base64.StdEncoding.EncodeToString(k.spki) }

// Open opens a sealed string meant for deviceID.
func (k *Key) Open(deviceID, sealed string) (Credentials, error) {
	var c Credentials
	parts := strings.Split(sealed, ".")
	if len(parts) != 4 || parts[0] != "v1" {
		return c, ErrSealed
	}
	b64 := base64.RawURLEncoding
	epk, err1 := b64.DecodeString(parts[1])
	nonce, err2 := b64.DecodeString(parts[2])
	ct, err3 := b64.DecodeString(parts[3])
	if err1 != nil || err2 != nil || err3 != nil || len(nonce) != NonceSize {
		return c, ErrSealed
	}
	e, err := ecdh.P256().NewPublicKey(epk)
	if err != nil {
		return c, ErrSealed
	}
	z, err := k.priv.ECDH(e)
	if err != nil {
		return c, ErrSealed
	}
	aead, err := newAEAD(z, epk, k.priv.PublicKey().Bytes())
	if err != nil {
		return c, err
	}
	plain, err := aead.Open(nil, nonce, ct, aad(deviceID))
	if err != nil {
		return c, ErrSealed
	}
	if err := json.Unmarshal(plain, &c); err != nil || c.SSID == "" {
		return Credentials{}, ErrSealed
	}
	return c, nil
}

// Seal seals credentials for a screen: what the phone does. The ephemeral
// key and nonce are parameters so the vectors can fix them.
func Seal(recipient *ecdh.PublicKey, deviceID string, c Credentials, eph *ecdh.PrivateKey, nonce []byte) (string, error) {
	plain, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	z, err := eph.ECDH(recipient)
	if err != nil {
		return "", err
	}
	epk := eph.PublicKey().Bytes()
	aead, err := newAEAD(z, epk, recipient.Bytes())
	if err != nil {
		return "", err
	}
	ct := aead.Seal(nil, nonce, plain, aad(deviceID))
	b64 := base64.RawURLEncoding
	return "v1." + b64.EncodeToString(epk) + "." + b64.EncodeToString(nonce) + "." + b64.EncodeToString(ct), nil
}

func newAEAD(z, epk, rpk []byte) (cipher.AEAD, error) {
	salt := append(append([]byte(nil), epk...), rpk...)
	key, err := hkdf.Key(sha256.New, z, salt, Label, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func aad(deviceID string) []byte {
	return append([]byte(Label+"\x00"), deviceID...)
}
