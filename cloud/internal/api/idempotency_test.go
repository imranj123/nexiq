package api_test

import (
	"net/http"
	"testing"
)

func (f *apiFixture) acmeKeyed(t *testing.T, path, key, body string) response {
	t.Helper()
	return doWith(t, f.h, http.MethodPost, path, f.acmeToken, "acme", body, map[string]string{"Idempotency-Key": key})
}

// A retried POST with the same key does not do the thing twice.
func TestIdempotentRetriesReplayTheFirstResponse(t *testing.T) {
	f := newAPIFixture(t, nil)
	first := f.acmeKeyed(t, "/v1/playlists", "k-1", `{"name":"Menu"}`)
	if first.code != http.StatusCreated {
		t.Fatalf("first: %d %s", first.code, first.raw)
	}
	again := f.acmeKeyed(t, "/v1/playlists", "k-1", `{"name":"Menu"}`)
	if again.code != http.StatusCreated || again.body["id"] != first.body["id"] ||
		again.header.Get("Idempotent-Replayed") != "true" || again.header.Get("ETag") != first.header.Get("ETag") {
		t.Fatalf("retry: %d %s (replayed %q)", again.code, again.raw, again.header.Get("Idempotent-Replayed"))
	}
	if n := len(f.acme(t, http.MethodGet, "/v1/playlists", "").items(t)); n != 1 {
		t.Fatalf("%d playlists after a retry, want 1", n)
	}

	// The same key for another request is a client bug, said plainly.
	res := f.acmeKeyed(t, "/v1/playlists", "k-1", `{"name":"Other"}`)
	if res.code != http.StatusUnprocessableEntity || res.problem(t) != "idempotency_key_reused" {
		t.Fatalf("key reused: %d %s", res.code, res.raw)
	}
	// Refusals are replayed too: they are answers, not failures.
	bad := f.acmeKeyed(t, "/v1/playlists", "k-2", `{"name":""}`)
	if bad.code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid: %d", bad.code)
	}
	if res := f.acmeKeyed(t, "/v1/playlists", "k-2", `{"name":""}`); res.code != http.StatusUnprocessableEntity || res.header.Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replayed refusal: %d %v", res.code, res.header)
	}

	// Keys belong to a session: another member's k-1 is their own.
	editor := editorToken(t, f)
	other := doWith(t, f.h, http.MethodPost, "/v1/playlists", editor, "acme", `{"name":"Theirs"}`, map[string]string{"Idempotency-Key": "k-1"})
	if other.code != http.StatusCreated || other.body["id"] == first.body["id"] {
		t.Fatalf("another session's key: %d %s", other.code, other.raw)
	}
	// Without a key, every POST runs.
	f.made(t, "/v1/playlists", `{"name":"Menu"}`)
	if n := len(f.acme(t, http.MethodGet, "/v1/playlists", "").items(t)); n != 3 {
		t.Fatalf("%d playlists, want 3", n)
	}
	if res := f.acmeKeyed(t, "/v1/playlists", "has space", `{"name":"x"}`); res.code != http.StatusBadRequest {
		t.Fatalf("malformed key: %d", res.code)
	}
}
