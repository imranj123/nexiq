package identity

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/asn1"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/exec"
	"sync"
	"time"
)

// Helper is the fixed binary installed on a read-only, authenticated root.
const Helper = "/usr/bin/nexiq-se"

type elementSigner struct {
	mu     sync.Mutex
	pub    *ecdsa.PublicKey
	invoke func(string, []byte) ([]byte, error)
}

// LoadSecureElement reads only the provisioned public key. It never creates a key.
func LoadSecureElement() (*Identity, error) {
	return loadElement(invokeElement)
}

func loadElement(invoke func(string, []byte) ([]byte, error)) (*Identity, error) {
	raw, err := invoke("public-key", nil)
	if err != nil {
		return nil, fmt.Errorf("identity: secure element: %w", err)
	}
	if len(raw) != 64 {
		return nil, errors.New("identity: malformed hardware public key")
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append([]byte{4}, raw...))
	if err != nil {
		return nil, errors.New("identity: hardware key is not P-256")
	}
	return FromSigner(&elementSigner{pub: pub, invoke: invoke})
}

func (s *elementSigner) Public() crypto.PublicKey { return s.pub }

func (s *elementSigner) Sign(_ io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	if opts.HashFunc() != crypto.SHA256 || len(digest) != 32 {
		return nil, errors.New("identity: hardware signer requires SHA-256")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := s.invoke("sign", digest)
	if err != nil {
		return nil, err
	}
	if len(raw) != 64 {
		return nil, errors.New("identity: malformed hardware signature")
	}
	r, v := new(big.Int).SetBytes(raw[:32]), new(big.Int).SetBytes(raw[32:])
	if !ecdsa.Verify(s.pub, digest, r, v) {
		return nil, errors.New("identity: hardware signature verification failed")
	}
	return asn1.Marshal(struct{ R, S *big.Int }{r, v})
}

// limitedResult bounds even a faulty helper's output. Diagnostic text is not
// forwarded: the helper handles digests, never disk encryption secrets.
type limitedResult struct{ bytes.Buffer }

func (b *limitedResult) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 64 {
		return 0, errors.New("hardware helper output exceeds 64 bytes")
	}
	return b.Buffer.Write(p)
}

func invokeElement(operation string, input []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, Helper, operation) //nolint:gosec // Fixed installed helper and internal operation, no shell.
	cmd.Stdin = bytes.NewReader(input)
	var out limitedResult
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("hardware helper %s: %w", operation, err)
	}
	return out.Bytes(), nil
}

// Open selects an explicit backend; hardware failures cannot create a disk key.
func Open(dir, backend string, existingOnly bool) (*Identity, error) {
	switch backend {
	case "secure-element":
		return LoadSecureElement()
	case "", "software":
		id, err := Load(dir)
		if !existingOnly && errors.Is(err, os.ErrNotExist) {
			return LoadOrCreate(dir)
		}
		return id, err
	default:
		return nil, fmt.Errorf("identity: unknown backend %q", backend)
	}
}
