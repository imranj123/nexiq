package auth

import (
	"strings"
	"testing"
)

func TestNewTokenReturnsMatchingHash(t *testing.T) {
	token, hash, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if token == "" || hash == "" {
		t.Fatalf("NewToken returned empty values: token=%q hash=%q", token, hash)
	}
	if got := HashToken(token); got != hash {
		t.Fatalf("HashToken(token) = %q, want %q", got, hash)
	}
}

func TestNewTokenHashIsNotTheToken(t *testing.T) {
	token, hash, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if strings.Contains(hash, token) {
		t.Fatal("stored hash contains the raw token")
	}
	if len(hash) != 64 {
		t.Fatalf("hash length = %d, want 64 hex chars of SHA-256", len(hash))
	}
}

func TestNewTokenIsUnique(t *testing.T) {
	seen := make(map[string]bool, 500)
	for i := 0; i < 500; i++ {
		token, _, err := NewToken()
		if err != nil {
			t.Fatalf("NewToken: %v", err)
		}
		if seen[token] {
			t.Fatalf("NewToken returned a duplicate after %d calls", i)
		}
		seen[token] = true
	}
}
