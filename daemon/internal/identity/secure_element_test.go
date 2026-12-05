package identity

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nexiq/signage/protocol/devicewire"
)

func TestElementKeepsWireProofAndSerializesConcurrentBLEAndCloudSigning(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	var active, peak atomic.Int32
	id, err := loadElement(func(op string, digest []byte) ([]byte, error) {
		if op == "public-key" {
			raw, err := key.PublicKey.Bytes()
			return raw[1:], err
		}
		n := active.Add(1)
		defer active.Add(-1)
		if n > 1 {
			peak.Store(n)
		}
		time.Sleep(time.Millisecond)
		r, s, e := ecdsa.Sign(rand.Reader, key, digest)
		if e != nil {
			return nil, e
		}
		return append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	nonce := []byte("0123456789abcdef0123456789abcdef")
	sig, err := id.SignHello(nonce, "devices.nexiq.app")
	if err != nil {
		t.Fatal(err)
	}
	if err := devicewire.VerifyHello(id.PublicDER(), nonce, id.ID(), "devices.nexiq.app", sig); err != nil {
		t.Fatal(err)
	}
	if err := devicewire.VerifyHello(id.PublicDER(), nonce, id.ID(), "other.nexiq.app", sig); err == nil {
		t.Fatal("host binding lost")
	}
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			msg := []byte("BLE transcript")
			sig, e := id.Sign(msg)
			digest := sha256.Sum256(msg)
			if e != nil || !ecdsa.VerifyASN1(&key.PublicKey, digest[:], sig) {
				t.Error("invalid BLE proof", e)
			}
		})
	}
	wg.Wait()
	if peak.Load() > 1 {
		t.Fatal("concurrent chip operations")
	}
}

func TestElementRejectsMalformedAndWrongKeyOutput(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	for _, raw := range [][]byte{nil, make([]byte, 64), make([]byte, 65)} {
		if id, e := loadElement(func(string, []byte) ([]byte, error) { return raw, nil }); id != nil || e == nil {
			t.Fatal("invalid public key accepted")
		}
	}
	for _, failure := range []string{"short", "wrong-key", "unavailable"} {
		t.Run(failure, func(t *testing.T) {
			id, e := loadElement(func(op string, d []byte) ([]byte, error) {
				if op == "public-key" {
					raw, err := key.PublicKey.Bytes()
					return raw[1:], err
				}
				if failure == "short" {
					return make([]byte, 63), nil
				}
				if failure == "unavailable" {
					return nil, errors.New("missing chip")
				}
				other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
				r, s, _ := ecdsa.Sign(rand.Reader, other, d)
				return append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...), nil
			})
			if e != nil {
				t.Fatal(e)
			}
			if _, e := id.Sign([]byte("challenge")); e == nil {
				t.Fatal("faulty hardware result accepted")
			}
		})
	}
}

func TestHardwareSelectionNeverCreatesSoftwareFallback(t *testing.T) {
	if id, err := Open(t.TempDir(), "typo", false); id != nil || err == nil {
		t.Fatal("unknown backend accepted")
	}
	if id, err := Open(t.TempDir(), "secure-element", false); id != nil || err == nil {
		t.Fatal("hardware absence replaced with disk key")
	}
}

func TestNormalBootKeepsDamagedSoftwareIdentityForLocalRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if id, err := Open(dir, "software", false); id != nil || err == nil {
		t.Fatal("normal boot replaced damaged key")
	}
	raw, _ := os.ReadFile(path)
	entries, _ := os.ReadDir(dir)
	if string(raw) != "damaged" || len(entries) != 1 {
		t.Fatal("damaged key mutated")
	}
}
