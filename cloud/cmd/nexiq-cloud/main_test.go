package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/readyz" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	var out, errs bytes.Buffer
	if code := run([]string{"check", srv.URL + "/readyz"}, &out, &errs); code != 0 || !strings.Contains(out.String(), "200") {
		t.Fatalf("healthy: exit %d, %q %q", code, out.String(), errs.String())
	}
	if code := run([]string{"check", srv.URL + "/down"}, &out, &errs); code != 1 {
		t.Fatalf("unhealthy: exit %d", code)
	}
	if code := run([]string{"check", "http://127.0.0.1:1/"}, &out, &errs); code != 1 {
		t.Fatalf("unreachable: exit %d", code)
	}
}

func TestUsage(t *testing.T) {
	var out, errs bytes.Buffer
	if code := run(nil, &out, &errs); code != 2 || !strings.Contains(errs.String(), "usage") {
		t.Fatalf("no command: exit %d", code)
	}
	if code := run([]string{"version"}, &out, &errs); code != 0 || !strings.Contains(out.String(), "go_version") {
		t.Fatalf("version: exit %d %q", code, out.String())
	}
	out.Reset()
	if code := run([]string{"openapi"}, &out, &errs); code != 0 || !strings.HasPrefix(out.String(), "# Generated") {
		t.Fatalf("openapi: exit %d", code)
	}
}
