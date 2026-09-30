package captcha_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nexiq/signage/cloud/internal/captcha"
)

func TestTurnstile(t *testing.T) {
	var got map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got = map[string]string{"secret": r.Form.Get("secret"), "response": r.Form.Get("response"), "remoteip": r.Form.Get("remoteip")}
		if r.Form.Get("response") == "solved" {
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
	}))
	defer srv.Close()
	v := captcha.NewTurnstile("s3cret")
	v.URL = srv.URL
	ctx := context.Background()
	if ok, err := v.Verify(ctx, "solved", "203.0.113.9"); !ok || err != nil {
		t.Fatalf("solved: %v %v", ok, err)
	}
	if got["secret"] != "s3cret" || got["remoteip"] != "203.0.113.9" {
		t.Fatalf("sent %v", got)
	}
	if ok, err := v.Verify(ctx, "forged", ""); ok || err != nil {
		t.Fatalf("forged: %v %v", ok, err)
	}
	if ok, _ := v.Verify(ctx, "  ", ""); ok {
		t.Fatal("an empty token passed")
	}
	srv.Close()
	if _, err := v.Verify(ctx, "solved", ""); err == nil {
		t.Fatal("no error with Cloudflare unreachable")
	}
}
