package devicegw

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"testing"

	"github.com/nexiq/signage/protocol/devicewire"
)

// Only a P-256 key is kept: the phone seals Wi-Fi passwords to it.
func TestSealingKeyIsAP256Key(t *testing.T) {
	p, _ := ecdh.P256().GenerateKey(rand.Reader)
	good, _ := x509.MarshalPKIXPublicKey(p.PublicKey())
	ed, _, _ := ed25519.GenerateKey(rand.Reader)
	other, _ := x509.MarshalPKIXPublicKey(ed)
	b64 := base64.StdEncoding.EncodeToString
	for in, want := range map[string]string{
		b64(good): b64(good), b64(other): "", "not base64!": "", "": "",
	} {
		if got := sealingKey(&devicewire.Hello{SealingKey: in}); got != want {
			t.Errorf("sealingKey(%q) = %q, want %q", in, got, want)
		}
	}
}
