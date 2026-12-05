package management

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestManagementHTTPRejectsUntrustedPeersAndDoesNotTrustHeaders(t *testing.T) {
	r := newRig(t)
	s := NewServer(r.manager, ServerOptions{AllowedUID: uint32(os.Geteuid()), Binding: func() (string, string) { return "device-a", "org-a" }})
	request := httptest.NewRequest(http.MethodPost, "/v1/management/challenge", nil)
	request.Header.Set("X-Management-UID", "0")
	response := httptest.NewRecorder()
	s.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("untrusted peer: %d", response.Code)
	}
}

func TestManagementHTTPUsesPrivateBearerWithoutPublishingIt(t *testing.T) {
	r := newRig(t)
	r.configure(t)
	changed := 0
	s := NewServer(r.manager, ServerOptions{AllowedUID: 0, Binding: func() (string, string) { return "device-a", "org-a" }, Changed: func() { changed++ }, Next: http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if !Authorized(q.Context()) {
			t.Error("authorized request lost its context")
		}
		w.WriteHeader(http.StatusNoContent)
	})})
	request := func(method, path, body, token string) *httptest.ResponseRecorder {
		q := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		q = q.WithContext(context.WithValue(q.Context(), peerKey{}, uint32(0)))
		if token != "" {
			q.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, q)
		return w
	}
	w := request(http.MethodPost, "/v1/management/unlock-pin", `{"pin":"24681357"}`, "")
	if w.Code != 200 {
		t.Fatalf("unlock: %d %s", w.Code, w.Body.String())
	}
	var unlocked struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &unlocked); err != nil || unlocked.Token == "" {
		t.Fatal("no bearer returned")
	}
	w = request(http.MethodGet, "/v1/management/state", "", "")
	if bytes.Contains(w.Body.Bytes(), []byte(unlocked.Token)) {
		t.Fatal("bearer leaked through status")
	}
	w = request(http.MethodPost, "/v1/player/power", `{"action":"reboot"}`, unlocked.Token)
	if w.Code != 204 {
		t.Fatalf("authorized action: %d", w.Code)
	}
	w = request(http.MethodPost, "/v1/player/power", `{"action":"reboot"}`, "")
	if w.Code != 403 {
		t.Fatalf("unauthorized action: %d", w.Code)
	}
	if changed == 0 {
		t.Fatal("UI was not notified")
	}
}

func TestPhoneApprovalCanOnlyBeClaimedOnceByTheShellPeer(t *testing.T) {
	r := newRig(t)
	s := NewServer(r.manager, ServerOptions{AllowedUID: 0, Binding: func() (string, string) { return "device-a", "org-a" }})
	if err := s.Approve(r.grant(t, nil)); err != nil {
		t.Fatal(err)
	}
	request := func() *httptest.ResponseRecorder {
		q := httptest.NewRequest(http.MethodPost, "/v1/management/session", nil)
		q = q.WithContext(context.WithValue(q.Context(), peerKey{}, uint32(0)))
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, q)
		return w
	}
	if w := request(); w.Code != 200 {
		t.Fatalf("claim: %d %s", w.Code, w.Body.String())
	}
	if w := request(); w.Code != http.StatusNotFound {
		t.Fatalf("second claim: %d", w.Code)
	}
}

func TestOwnerBindingIsRefreshedBeforeEveryHTTPAction(t *testing.T) {
	r := newRig(t)
	r.configure(t)
	token, err := r.manager.UnlockPIN("24681357")
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(r.manager, ServerOptions{AllowedUID: 0, Binding: func() (string, string) { return "device-a", "org-b" }, Next: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("old owner reached action") })})
	q := httptest.NewRequest(http.MethodPost, "/v1/player/power", nil)
	q.Header.Set("Authorization", "Bearer "+token)
	q = q.WithContext(context.WithValue(q.Context(), peerKey{}, uint32(0)))
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, q)
	if w.Code != 403 {
		t.Fatalf("old owner: %d", w.Code)
	}
}

func TestSessionPollingDoesNotExtendIdleButRemoteInputDoes(t *testing.T) {
	r := newRig(t)
	s := NewServer(r.manager, ServerOptions{AllowedUID: 0})
	if err := s.Approve(r.grant(t, nil)); err != nil {
		t.Fatal(err)
	}
	request := func(path, token string) *httptest.ResponseRecorder {
		q := httptest.NewRequest(http.MethodPost, path, nil)
		q = q.WithContext(context.WithValue(q.Context(), peerKey{}, uint32(0)))
		q.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, q)
		return w
	}
	var claimed struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(request("/v1/management/session", "").Body.Bytes(), &claimed); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		r.now = r.now.Add(time.Minute)
		if w := request("/v1/management/session", claimed.Token); w.Code != 204 {
			t.Fatalf("check: %d", w.Code)
		}
	}
	if w := request("/v1/management/touch", claimed.Token); w.Code != 204 {
		t.Fatalf("touch: %d", w.Code)
	}
	r.now = r.now.Add(4 * time.Minute)
	if w := request("/v1/management/session", claimed.Token); w.Code != 204 {
		t.Fatalf("input did not renew idle: %d", w.Code)
	}
	r.now = r.now.Add(time.Minute)
	if w := request("/v1/management/session", claimed.Token); w.Code != 404 {
		t.Fatalf("polling renewed idle: %d", w.Code)
	}
}
