// Package identity is the device's identity: an ECDSA P-256 key made once,
// on first boot, and kept on the data partition. The device's id derives
// from the public key (devicewire.DeviceID), so the cloud knows a device by
// the key it proves it holds, and nothing secret is ever issued to it.
package identity

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/nexiq/signage/daemon/internal/fsutil"
	"github.com/nexiq/signage/protocol/devicewire"
)

// FileName is the key's file in the data directory.
const FileName = "identity.key"

// ErrReplaced reports that the key on disk was unreadable and a new one was
// made: the device is a new device to the cloud, and must be claimed again.
var ErrReplaced = errors.New("identity: the stored key was unreadable; a new identity was made")

// Identity is the device's key and the id derived from it.
type Identity struct {
	key  crypto.Signer
	spki []byte
	id   string
}

// Load reads an existing identity without creating, replacing or moving it.
// Recovery must not silently replace ownership when DATA is missing/damaged.
func Load(dir string) (*Identity, error) {
	raw, err := os.ReadFile(filepath.Join(dir, FileName)) //nolint:gosec // G304: fixed key name in the daemon's data directory
	if err != nil {
		return nil, err
	}
	return parse(raw)
}

// LoadOrCreate reads the key in dir, making one if there is none. A key
// that cannot be read is moved aside (never deleted) and replaced; the
// Identity is then returned with ErrReplaced.
func LoadOrCreate(dir string) (*Identity, error) {
	path := filepath.Join(dir, FileName)
	raw, err := os.ReadFile(path) //nolint:gosec // G304: the daemon's own data directory
	switch {
	case err == nil:
		id, perr := parse(raw)
		if perr == nil {
			return id, nil
		}
		aside := path + ".unreadable-" + time.Now().UTC().Format("20060102T150405Z")
		if rerr := os.Rename(path, aside); rerr != nil {
			return nil, fmt.Errorf("identity: move aside an unreadable key: %w", rerr)
		}
		id, err := create(path)
		if err != nil {
			return nil, err
		}
		return id, ErrReplaced
	case errors.Is(err, os.ErrNotExist):
		return create(path)
	default:
		return nil, err
	}
}

func create(path string) (*Identity, error) {
	key, err := devicewire.NewKey()
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, err
	}
	block := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if err := fsutil.WriteFileAtomic(path, block, 0o600); err != nil {
		return nil, fmt.Errorf("identity: store the key: %w", err)
	}
	return fromKey(key)
}

func parse(raw []byte) (*Identity, error) {
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, errors.New("identity: not a PEM private key")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := k.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("identity: not an ECDSA key")
	}
	return fromKey(key)
}

func fromKey(key *ecdsa.PrivateKey) (*Identity, error) {
	return FromSigner(key)
}

// FromSigner retains a signing handle, never requiring an exportable private key.
func FromSigner(key crypto.Signer) (*Identity, error) {
	spki, err := x509.MarshalPKIXPublicKey(key.Public())
	if err != nil {
		return nil, err
	}
	if _, err := devicewire.ParsePublicKey(spki); err != nil {
		return nil, err
	}
	return &Identity{key: key, spki: spki, id: devicewire.DeviceID(spki)}, nil
}

// ID is the device's id.
func (i *Identity) ID() string { return i.id }

// PublicDER is the public key as DER SubjectPublicKeyInfo.
func (i *Identity) PublicDER() []byte { return i.spki }

// PublicBase64 is the public key as hello and inventory take it.
func (i *Identity) PublicBase64() string { return base64.StdEncoding.EncodeToString(i.spki) }

// SignHello signs a challenge's nonce for this device and the cloud host.
func (i *Identity) SignHello(nonce []byte, host string) ([]byte, error) {
	return i.key.Sign(rand.Reader, devicewire.HelloDigest(nonce, i.id, host), crypto.SHA256)
}

// Sign signs message with the device's key: ECDSA P-256 over its SHA-256,
// ASN.1 DER. The BLE setup handshake uses it (protocol/ble-setup.md).
func (i *Identity) Sign(message []byte) ([]byte, error) {
	sum := sha256.Sum256(message)
	return i.key.Sign(rand.Reader, sum[:], crypto.SHA256)
}
