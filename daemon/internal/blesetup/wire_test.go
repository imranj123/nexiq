package blesetup_test

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/blesetup"
)

func TestFragmentsRoundTripAndRefuseDisorder(t *testing.T) {
	msg := bytes.Repeat([]byte("nexiq "), 500) // 3000 bytes: over 128 fragments at a small MTU
	frags, err := blesetup.Fragment(msg, 23)
	if err != nil {
		t.Fatal(err)
	}
	if len(frags) < 128 {
		t.Fatalf("%d fragments: the index should wrap", len(frags))
	}
	var a blesetup.Assembler
	var got []byte
	for i, f := range frags {
		if len(f) > 20 {
			t.Fatalf("fragment %d is %d bytes", i, len(f))
		}
		m, err := a.Add(f)
		if err != nil {
			t.Fatal(err)
		}
		if m != nil {
			got = m
		}
	}
	if !bytes.Equal(got, msg) {
		t.Fatal("round trip")
	}
	// A skipped fragment resets the message.
	var b blesetup.Assembler
	if _, err := b.Add(frags[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Add(frags[2]); !errors.Is(err, blesetup.ErrFragment) {
		t.Fatalf("out of order: %v", err)
	}
	if _, err := b.Add(nil); !errors.Is(err, blesetup.ErrFragment) {
		t.Fatalf("empty: %v", err)
	}
	if _, err := blesetup.Fragment(make([]byte, blesetup.MaxMessage+1), 185); err == nil {
		t.Fatal("a message over the limit")
	}
	if _, err := blesetup.Fragment(msg, 4); err == nil {
		t.Fatal("an MTU with no room")
	}
	// Too large to reassemble.
	var c blesetup.Assembler
	big, _ := blesetup.Fragment(make([]byte, blesetup.MaxMessage), 517)
	for _, f := range big[:len(big)-1] {
		if _, err := c.Add(f); err != nil {
			t.Fatal(err)
		}
	}
	last := append([]byte{big[len(big)-1][0]}, make([]byte, 600)...)
	if _, err := c.Add(last); !errors.Is(err, blesetup.ErrFragment) {
		t.Fatalf("over the limit: %v", err)
	}
}

func TestRecordsRefuseReplayAndTampering(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	s, _ := blesetup.NewSealer(key, blesetup.PhoneToDevice)
	o, _ := blesetup.NewOpener(key, blesetup.PhoneToDevice)
	first, second := s.Seal([]byte("one")), s.Seal([]byte("two"))
	if _, err := o.Open(second); !errors.Is(err, blesetup.ErrRecord) {
		t.Fatalf("skipped a record: %v", err)
	}
	if p, err := o.Open(first); err != nil || string(p) != "one" {
		t.Fatalf("first: %q %v", p, err)
	}
	if _, err := o.Open(first); !errors.Is(err, blesetup.ErrRecord) {
		t.Fatalf("replayed: %v", err)
	}
	bad := append([]byte(nil), second...)
	bad[len(bad)-1] ^= 1
	if _, err := o.Open(bad); !errors.Is(err, blesetup.ErrRecord) {
		t.Fatalf("tampered: %v", err)
	}
	if p, err := o.Open(second); err != nil || string(p) != "two" {
		t.Fatalf("second: %q %v", p, err)
	}
	// The other direction's key and nonce don't open it.
	back, _ := blesetup.NewOpener(key, blesetup.DeviceToPhone)
	if _, err := back.Open(s.Seal([]byte("three"))); !errors.Is(err, blesetup.ErrRecord) {
		t.Fatalf("wrong direction: %v", err)
	}
	if _, err := o.Open([]byte("short")); !errors.Is(err, blesetup.ErrRecord) {
		t.Fatalf("short: %v", err)
	}
}

func TestGrants(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	keys := blesetup.GrantKeys{"k1": pub}
	g := blesetup.Grant{V: 1, KeyID: "k1", Type: blesetup.GrantSetup, Device: "dev", Nonce: "n1", Expires: time.Now().Add(time.Minute).Unix()}
	tok, _ := blesetup.SignGrant(g, key)
	want := blesetup.Expect{Type: blesetup.GrantSetup, Device: "dev", Nonce: "n1", Now: time.Now()}
	if _, err := blesetup.VerifyGrant(tok, keys, want); err != nil {
		t.Fatal(err)
	}
	for name, w := range map[string]blesetup.Expect{
		"another nonce":  {Type: blesetup.GrantSetup, Device: "dev", Nonce: "n2"},
		"another device": {Type: blesetup.GrantSetup, Device: "other", Nonce: "n1"},
		"another kind":   {Type: blesetup.GrantOwner, Device: "dev", Nonce: "n1", Org: "org"},
		"expired":        {Type: blesetup.GrantSetup, Device: "dev", Nonce: "n1", Now: time.Now().Add(time.Hour)},
	} {
		if _, err := blesetup.VerifyGrant(tok, keys, w); !errors.Is(err, blesetup.ErrGrant) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Expiry isn't checked when the clock isn't trusted.
	stale := want
	stale.Now = time.Time{}
	g.Expires = 1
	old, _ := blesetup.SignGrant(g, key)
	if _, err := blesetup.VerifyGrant(old, keys, stale); err != nil {
		t.Fatalf("unsynchronized clock: %v", err)
	}
	other, okey, _ := ed25519.GenerateKey(nil)
	_ = other
	forged, _ := blesetup.SignGrant(g, okey)
	for name, tk := range map[string]string{"forged": forged, "garbage": "a.b", "no dot": "abc", "unknown key": tokWithKid(t, g, key)} {
		if _, err := blesetup.VerifyGrant(tk, keys, stale); !errors.Is(err, blesetup.ErrGrant) {
			t.Errorf("%s: %v", name, err)
		}
	}
	parsed, err := blesetup.ParseGrantKeys([]byte("# keys\n\nk1 " + base64.StdEncoding.EncodeToString(pub) + "\n"))
	if err != nil || len(parsed["k1"]) != ed25519.PublicKeySize {
		t.Fatalf("parse: %v %v", parsed, err)
	}
	if _, err := blesetup.ParseGrantKeys([]byte("k1 notbase64!\n")); err == nil {
		t.Fatal("a bad key file")
	}
	if keys, err := blesetup.LoadGrantKeys(t.TempDir() + "/missing"); err != nil || len(keys) != 0 {
		t.Fatalf("missing file: %v %v", keys, err)
	}
}

func tokWithKid(t *testing.T, g blesetup.Grant, key ed25519.PrivateKey) string {
	t.Helper()
	g.KeyID = "unknown"
	tok, err := blesetup.SignGrant(g, key)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}
