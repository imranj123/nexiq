package manifest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/nexiq/signage/protocol/devicewire/fixtures"
)

func validManifest(t *testing.T) []byte {
	t.Helper()
	raw, err := fixtures.FS.ReadFile("manifest/valid-full.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestStoreSaveReloadVersionClear(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil || s.Current() != nil {
		t.Fatal(err)
	}
	m, err := s.Save(validManifest(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetVersion(m.Version + 1); err != nil {
		t.Fatal(err)
	}
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if again.Current() == nil || again.Current().Version != m.Version+1 || again.Current().ETag != m.ETag {
		t.Fatalf("reloaded %+v", again.Current())
	}
	if _, err := s.Save([]byte(`{"v":2}`)); err == nil {
		t.Fatal("a manifest of another version was accepted")
	}
	if _, err := s.Save([]byte(`nope`)); err == nil {
		t.Fatal("junk was accepted")
	}
	if err := s.Clear(); err != nil || s.Current() != nil || s.Raw() != nil {
		t.Fatal("clear")
	}
	if err := s.SetVersion(3); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, FileName)); !os.IsNotExist(err) {
		t.Fatal("the file survived Clear")
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("{torn"), 0o600); err != nil {
		t.Fatal(err)
	}
	if torn, err := Open(dir); err != nil || torn.Current() != nil {
		t.Fatal("a torn file should load as no manifest")
	}
}

func TestFetch(t *testing.T) {
	body := validManifest(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer good":
		case "Bearer unclaimed":
			w.WriteHeader(http.StatusForbidden)
			return
		case "Bearer broken":
			w.WriteHeader(http.StatusBadGateway)
			return
		default:
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("If-None-Match") == `"same"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	ctx := context.Background()
	raw, nm, err := Fetch(ctx, srv.Client(), srv.URL, "good", "")
	if err != nil || nm || string(raw) != string(body) {
		t.Fatalf("fetch: %v %v", nm, err)
	}
	if _, nm, err := Fetch(ctx, srv.Client(), srv.URL, "good", `"same"`); err != nil || !nm {
		t.Fatalf("304: %v %v", nm, err)
	}
	for tok, want := range map[string]error{"expired": ErrUnauthorized, "unclaimed": ErrUnclaimed} {
		if _, _, err := Fetch(ctx, srv.Client(), srv.URL, tok, ""); !errors.Is(err, want) {
			t.Fatalf("%s: %v", tok, err)
		}
	}
	if _, _, err := Fetch(ctx, srv.Client(), srv.URL, "broken", ""); err == nil {
		t.Fatal("a 502 was not an error")
	}
}
