package blegrant_test

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nexiq/signage/cloud/internal/blegrant"
	"github.com/nexiq/signage/cloud/internal/config"
)

// The cloud signs exactly what the screen's vectors say it verifies.
func TestSignsTheProtocolVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "protocol", "ble-setup", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Grant struct {
			SeedHex string         `json:"seed_hex"`
			Public  string         `json:"public"`
			Payload blegrant.Grant `json:"payload"`
			Token   string         `json:"token"`
		} `json:"grant"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	seed, _ := hex.DecodeString(v.Grant.SeedHex)
	s, err := blegrant.NewSigner(v.Grant.Payload.KeyID, seed)
	if err != nil {
		t.Fatal(err)
	}
	if s.PublicKey() != v.Grant.Public {
		t.Fatalf("public key %s, want %s", s.PublicKey(), v.Grant.Public)
	}
	tok, err := s.Sign(v.Grant.Payload)
	if err != nil || tok != v.Grant.Token {
		t.Fatalf("token\n %s\nwant\n %s (%v)", tok, v.Grant.Token, err)
	}
	if _, err := blegrant.NewSigner("", seed); err == nil {
		t.Fatal("no key id")
	}
}

// Development OS images trust the key a development cloud signs with.
func TestDevelopmentImagesTrustTheDevelopmentKey(t *testing.T) {
	cfg, err := config.Load(func(k string) string {
		if k == "NEXIQ_DATABASE_URL" {
			return "postgres://x@localhost/x"
		}
		return ""
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := blegrant.NewSigner(cfg.BLE.GrantKeyID, cfg.BLE.GrantKey)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "os", "ble", "dev-grant-keys"))
	if err != nil {
		t.Fatal(err)
	}
	want := s.KeyID() + " " + s.PublicKey()
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == want {
			return
		}
	}
	t.Fatalf("os/ble/dev-grant-keys lacks %q", want)
}
