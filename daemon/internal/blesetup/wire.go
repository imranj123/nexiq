// Package blesetup is the screen's side of the BLE setup protocol
// (protocol/ble-setup.md, ADR 0018): the fragments GATT values carry, the
// handshake that makes the channel, the encrypted records over it, the
// grants that authorize a phone, and the service that answers the setup
// API's operations over all of it.
package blesetup

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"fmt"
)

// Protocol constants.
const (
	Version = 1
	// MaxMessage is the largest message a peer reassembles.
	MaxMessage = 64 << 10
	// NonceSize is Na's and Nb's size.
	NonceSize = 16
)

// Service and characteristic UUIDs.
const (
	SetupServiceUUID = "67fb0001-9609-41ce-8011-b56dd681fc4f"
	OwnerServiceUUID = "67fb0002-9609-41ce-8011-b56dd681fc4f"
)

// CharUUIDs are a service's characteristic UUIDs, by hal.Char* name.
func CharUUIDs(service string) map[string]string {
	prefix := "67fb01"
	if service == OwnerServiceUUID {
		prefix = "67fb02"
	}
	suffix := "-9609-41ce-8011-b56dd681fc4f"
	return map[string]string{
		"info": prefix + "01" + suffix, "handshake": prefix + "02" + suffix,
		"request": prefix + "03" + suffix, "reply": prefix + "04" + suffix,
	}
}

var aad = []byte("nexiq-ble-v1")

// ── Fragments ────────────────────────────────────────────────────────────

// Fragment splits a message into GATT values of at most mtu-3 bytes, each
// led by its index (mod 128) and, on the last, bit 7.
func Fragment(msg []byte, mtu int) ([][]byte, error) {
	room := mtu - 3 - 1
	if room < 1 {
		return nil, fmt.Errorf("blesetup: MTU %d is too small", mtu)
	}
	if len(msg) > MaxMessage {
		return nil, errors.New("blesetup: message too large")
	}
	var out [][]byte
	for i := 0; ; i++ {
		n := min(room, len(msg))
		head := byte(i % 128)
		if n == len(msg) {
			head |= 0x80
		}
		out = append(out, append([]byte{head}, msg[:n]...))
		msg = msg[n:]
		if head&0x80 != 0 {
			return out, nil
		}
	}
}

// Assembler rebuilds messages from GATT values.
type Assembler struct {
	buf  []byte
	next int
}

// ErrFragment is a value out of order, empty or too large.
var ErrFragment = errors.New("blesetup: bad fragment")

// Add takes one value; it returns the message once the last fragment is in.
func (a *Assembler) Add(v []byte) ([]byte, error) {
	if len(v) < 1 || int(v[0]&0x7f) != a.next%128 || len(a.buf)+len(v)-1 > MaxMessage {
		a.buf, a.next = nil, 0
		return nil, ErrFragment
	}
	a.buf = append(a.buf, v[1:]...)
	a.next++
	if v[0]&0x80 == 0 {
		return nil, nil
	}
	msg := a.buf
	a.buf, a.next = nil, 0
	return msg, nil
}

// ── Handshake ────────────────────────────────────────────────────────────

// Commitment is Cb: SHA-256("nexiq-ble-commit-v1" ‖ PKa ‖ PKb ‖ Nb).
func Commitment(pka, pkb, nb []byte) []byte {
	h := sha256.New()
	h.Write([]byte("nexiq-ble-commit-v1"))
	h.Write(pka)
	h.Write(pkb)
	h.Write(nb)
	return h.Sum(nil)
}

// SignedPart is what the device's identity key signs:
// "nexiq-ble-sig-v1" ‖ SPKI ‖ PKa ‖ PKb ‖ Cb.
func SignedPart(spki, pka, pkb, cb []byte) []byte {
	return concat([]byte("nexiq-ble-sig-v1"), spki, pka, pkb, cb)
}

// VerifyDevice checks the device's signature with the key in spki.
func VerifyDevice(spki, pka, pkb, cb, sig []byte) error {
	pub, err := x509.ParsePKIXPublicKey(spki)
	if err != nil {
		return err
	}
	key, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		return errors.New("blesetup: the identity key isn't ECDSA")
	}
	sum := sha256.Sum256(SignedPart(spki, pka, pkb, cb))
	if !ecdsa.VerifyASN1(key, sum[:], sig) {
		return errors.New("blesetup: the device's signature doesn't verify")
	}
	return nil
}

// Keys are what a finished handshake yields.
type Keys struct {
	PhoneToDevice []byte
	DeviceToPhone []byte
	// Code is the 4 digits the TV and the phone show.
	Code string
}

// Derive computes the session keys and the code from the shared secret z
// and the transcript.
func Derive(z, spki, pka, pkb, cb, na, nb []byte) (Keys, error) {
	t := sha256.Sum256(concat([]byte("nexiq-ble-v1"), spki, pka, pkb, cb, na, nb))
	prk, err := hkdf.Extract(sha256.New, z, t[:])
	if err != nil {
		return Keys{}, err
	}
	expand := func(info string, n int) ([]byte, error) { return hkdf.Expand(sha256.New, prk, info, n) }
	var k Keys
	if k.PhoneToDevice, err = expand("nexiq-ble phone->device", 32); err != nil {
		return Keys{}, err
	}
	if k.DeviceToPhone, err = expand("nexiq-ble device->phone", 32); err != nil {
		return Keys{}, err
	}
	c, err := expand("nexiq-ble code", 4)
	if err != nil {
		return Keys{}, err
	}
	k.Code = fmt.Sprintf("%04d", binary.BigEndian.Uint32(c)%10000)
	return k, nil
}

// Shared is ECDH(priv, peer) for an uncompressed P-256 point.
func Shared(priv *ecdh.PrivateKey, peer []byte) ([]byte, error) {
	pub, err := ecdh.P256().NewPublicKey(peer)
	if err != nil {
		return nil, fmt.Errorf("blesetup: bad public key: %w", err)
	}
	return priv.ECDH(pub)
}

// ── Records ──────────────────────────────────────────────────────────────

// Directions, as the record nonce carries them.
const (
	PhoneToDevice uint32 = 1
	DeviceToPhone uint32 = 2
)

// Sealer seals records in one direction.
type Sealer struct {
	aead cipher.AEAD
	dir  uint32
	next uint64
}

// Opener opens records in one direction, in order.
type Opener struct {
	aead cipher.AEAD
	dir  uint32
	next uint64
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// NewSealer seals with key in direction dir, counting from 0.
func NewSealer(key []byte, dir uint32) (*Sealer, error) {
	a, err := newAEAD(key)
	return &Sealer{aead: a, dir: dir}, err
}

// NewOpener opens with key in direction dir, counting from 0.
func NewOpener(key []byte, dir uint32) (*Opener, error) {
	a, err := newAEAD(key)
	return &Opener{aead: a, dir: dir}, err
}

func nonce(dir uint32, counter uint64) []byte {
	n := make([]byte, 12)
	binary.BigEndian.PutUint32(n, dir)
	binary.BigEndian.PutUint64(n[4:], counter)
	return n
}

// Seal makes the next record: counter ‖ AES-256-GCM(plaintext).
func (s *Sealer) Seal(plaintext []byte) []byte {
	head := binary.BigEndian.AppendUint64(nil, s.next)
	out := s.aead.Seal(head, nonce(s.dir, s.next), plaintext, aad)
	s.next++
	return out
}

// ErrRecord is a record that is out of order, or doesn't authenticate.
var ErrRecord = errors.New("blesetup: bad record")

// Open checks and opens the next record.
func (o *Opener) Open(record []byte) ([]byte, error) {
	if len(record) < 8+o.aead.Overhead() {
		return nil, ErrRecord
	}
	counter := binary.BigEndian.Uint64(record)
	if counter != o.next {
		return nil, ErrRecord
	}
	out, err := o.aead.Open(nil, nonce(o.dir, counter), record[8:], aad)
	if err != nil {
		return nil, ErrRecord
	}
	o.next++
	return out, nil
}

// ── Owner beacon ─────────────────────────────────────────────────────────

// OwnerToken is the 8 bytes a claimed screen advertises in slot (unix
// seconds / 900): only holders of the organization's beacon key can tell
// which screen it is.
func OwnerToken(orgKey []byte, deviceID string, slot uint64) []byte {
	m := hmac.New(sha256.New, orgKey)
	m.Write([]byte("nexiq-ble-owner-v1"))
	m.Write([]byte(deviceID))
	m.Write(binary.BigEndian.AppendUint64(nil, slot))
	return m.Sum(nil)[:8]
}

func concat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}
