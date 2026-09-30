package api

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var update = flag.Bool("update", false, "rewrite protocol/cloud-openapi.yaml from the code")

// The committed contract must match the code: apps generate their clients
// from it, and review sees API changes as a diff to it.
func TestCommittedSpecMatchesTheCode(t *testing.T) {
	got, err := SpecYAML()
	if err != nil {
		t.Fatal(err)
	}
	again, err := SpecYAML()
	if err != nil || !bytes.Equal(got, again) {
		t.Fatal("the generated document is not deterministic")
	}
	path := filepath.Join("..", "..", "..", "protocol", "cloud-openapi.yaml")
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil { //nolint:gosec // G306: a committed source file
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // G304: fixed path in the repository
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("protocol/cloud-openapi.yaml is out of date with the code; regenerate it:\n" +
			"  go test ./internal/api -run TestCommittedSpecMatchesTheCode -update\n" +
			"then regenerate the app clients (npm run gen:api in apps/admin and apps/mobile)")
	}
}
