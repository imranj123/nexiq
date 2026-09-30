package api_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"golang.org/x/crypto/argon2"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/authn"
	"github.com/nexiq/signage/cloud/internal/devicebus"
	"github.com/nexiq/signage/cloud/internal/features"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/mail"
	"github.com/nexiq/signage/cloud/internal/manifest"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
	"github.com/nexiq/signage/cloud/internal/testdb"
	"github.com/nexiq/signage/protocol/devicewire"
	"github.com/nexiq/signage/protocol/devicewire/wiretest"
)

const testPassword = "correct horse battery"

// seed creates acme (with its owner) and globex (with its own), and a
// platform administrator.
func seed(t *testing.T) *store.Store {
	t.Helper()
	s, _ := seedPools(t)
	return s
}

// seedPools is seed, also handing back the platform pool for tests that set
// up rows no API writes (a live device session).
func seedPools(t *testing.T) (*store.Store, *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	platform, tenant := testdb.NewPools(t)
	s := store.New(platform, tenant)
	acme, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	globex, err := s.CreateOrg(ctx, "Globex", "globex")
	if err != nil {
		t.Fatal(err)
	}
	addMember(t, s, acme.ID, "owner@acme.test", store.RoleOwner)
	addMember(t, s, globex.ID, "owner@globex.test", store.RoleOwner)
	addAccount(t, s, "boss@nexiq.app", store.PlatformAdmin)
	return s, platform
}

var hashOnce = sync.OnceValue(func() string {
	h, err := auth.HashPassword(testPassword)
	if err != nil {
		panic(err)
	}
	return h
})

func addAccount(t *testing.T, s *store.Store, email, platformRole string) *store.User {
	t.Helper()
	u, err := s.CreateAccount(context.Background(), store.NewAccount{
		Email: email, PasswordHash: hashOnce(),
		Name: strings.Split(email, "@")[0], PlatformRole: platformRole, EmailVerified: true,
	})
	if err != nil {
		t.Fatalf("account %s: %v", email, err)
	}
	return u
}

func addMember(t *testing.T, s *store.Store, orgID, email, role string) *store.User {
	t.Helper()
	u := addAccount(t, s, email, "")
	if _, err := s.AddMembership(context.Background(), orgID, u.ID, role, nil); err != nil {
		t.Fatal(err)
	}
	return u
}

// mobileSession signs email in straight to an organization (slug) or, with
// no slug, to the platform console (staff) or the account (members), as if
// the second factor had been proven.
func mobileSession(t *testing.T, s *store.Store, email, slug string) string {
	t.Helper()
	ctx := context.Background()
	u, err := s.UserByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	n := store.NewSession{UserID: u.ID, Kind: store.KindMobile, Idle: time.Hour, TTL: 24 * time.Hour}
	now := time.Now()
	n.MFAAt = &now
	switch {
	case slug != "":
		org, err := s.OrgBySlug(ctx, slug)
		if err != nil {
			t.Fatal(err)
		}
		n.Scope, n.OrgID = store.ScopeOrg, org.ID
	case u.IsStaff():
		n.Scope = store.ScopePlatform
	default:
		n.Scope = store.ScopeAccount
	}
	tok, _, err := s.CreateSession(ctx, n)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

type apiFixture struct {
	store          *store.Store
	platform       *pgxpool.Pool
	h              http.Handler
	acmeID         string
	acmeToken      string
	masterToken    string
	acmeDeviceID   string
	globexDeviceID string
}

// newAPIFixture serves the API over a seeded database, with one screen in
// each organization. link may be nil: no screen is reachable.
func newAPIFixture(t *testing.T, link api.DeviceLink) *apiFixture {
	t.Helper()
	ctx := context.Background()
	s, platform := seedPools(t)
	f := &apiFixture{store: s, platform: platform, h: handler(s, link)}
	acme, _ := s.OrgBySlug(ctx, "acme")
	globex, _ := s.OrgBySlug(ctx, "globex")
	f.acmeID = acme.ID
	// acme pilots every feature, so the tests reach walls and mesh; globex
	// has only its plan's.
	if _, err := s.SetOrgFeatures(ctx, acme.ID, features.All); err != nil {
		t.Fatal(err)
	}
	for _, spec := range []struct {
		serial, org string
		dst         *string
	}{{"SN-ACME", acme.ID, &f.acmeDeviceID}, {"SN-GLOBEX", globex.ID, &f.globexDeviceID}} {
		key, err := devicewire.NewKey()
		if err != nil {
			t.Fatal(err)
		}
		spki, _ := devicewire.PublicDER(key)
		d, err := s.RegisterDeviceKey(ctx, spki, spec.serial, "raspberry-pi-4", "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.AssignDevice(ctx, d.ID, spec.org, "", false); err != nil {
			t.Fatal(err)
		}
		*spec.dst = d.ID
	}
	f.acmeToken = mobileSession(t, s, "owner@acme.test", "acme")
	f.masterToken = mobileSession(t, s, "boss@nexiq.app", "")
	return f
}

func handler(s *store.Store, link api.DeviceLink) http.Handler {
	return httpx.Chain(api.New(api.Deps{Store: s, Link: link, Box: testBox(), Mail: &recMail{}}), httpx.RequestIDs())
}

var testBox = sync.OnceValue(func() *auth.SecretBox {
	b, err := auth.NewSecretBox(make([]byte, 32))
	if err != nil {
		panic(err)
	}
	return b
})

// recMail records the email the API enqueues. Mail enqueued in a
// transaction that rolls back is still recorded; the jobs package tests that
// such mail is never sent.
type recMail struct {
	mu   sync.Mutex
	msgs []mail.Message
}

func (m *recMail) Enqueue(_ context.Context, _ *store.Store, msg mail.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.msgs = append(m.msgs, msg)
	return nil
}

// last returns the newest message to addr using template, failing if none.
func (m *recMail) last(t *testing.T, to, template string) mail.Message {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.msgs) - 1; i >= 0; i-- {
		if m.msgs[i].To == to && m.msgs[i].Template == template {
			return m.msgs[i]
		}
	}
	t.Fatalf("no %s mail to %s (have %d)", template, to, len(m.msgs))
	return mail.Message{}
}

func (m *recMail) count(to, template string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, x := range m.msgs {
		if x.To == to && x.Template == template {
			n++
		}
	}
	return n
}

// tokenIn pulls the token (or code) query parameter out of a mailed link.
func tokenIn(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"token", "code"} {
		if v := u.Query().Get(k); v != "" {
			return v
		}
	}
	t.Fatalf("no token in %s", link)
	return ""
}

// apiServer is the API with its mail recorder, for flows that send email.
type apiServer struct {
	h    http.Handler
	mail *recMail
}

func newAPIServer(s *store.Store, hosts tenancy.Resolver, link api.DeviceLink) *apiServer {
	m := &recMail{}
	return &apiServer{
		h:    httpx.Chain(api.New(api.Deps{Store: s, Link: link, Box: testBox(), Mail: m, Hosts: hosts}), httpx.RequestIDs()),
		mail: m,
	}
}

type response struct {
	code   int
	header http.Header
	body   map[string]any
	raw    string
}

// problem reports the response's problem code, failing if it is not a
// well-formed RFC 9457 problem.
func (r response) problem(t *testing.T) string {
	t.Helper()
	if ct := r.header.Get("Content-Type"); ct != httpx.ProblemContentType {
		t.Fatalf("content type %q, want %s (body %s)", ct, httpx.ProblemContentType, r.raw)
	}
	if r.body["status"] != float64(r.code) || r.body["title"] == "" || r.body["code"] == nil ||
		r.body["request_id"] == nil || r.body["instance"] == nil {
		t.Fatalf("malformed problem: %s", r.raw)
	}
	code, _ := r.body["code"].(string)
	return code
}

func (r response) items(t *testing.T) []map[string]any {
	t.Helper()
	list, ok := r.body["items"].([]any)
	if !ok {
		t.Fatalf("no items in %s", r.raw)
	}
	out := make([]map[string]any, len(list))
	for i, v := range list {
		out[i], _ = v.(map[string]any)
	}
	return out
}

func do(t *testing.T, h http.Handler, method, path, token, slug, body string) response {
	t.Helper()
	return doWith(t, h, method, path, token, slug, body, nil)
}

// doWith is do with extra request headers.
func doWith(t *testing.T, h http.Handler, method, path, token, slug, body string, headers map[string]string) response {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if slug != "" {
		r.Header.Set(authn.OrgSlugHeader, slug)
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	out := response{code: rec.Code, header: rec.Header(), raw: rec.Body.String()}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

func decodeArray(t *testing.T, raw string) []any {
	t.Helper()
	var out []any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("not a JSON array: %s", raw)
	}
	return out
}

// doHost makes a request to host, with extra headers (cookies, CSRF).
func doHost(t *testing.T, h http.Handler, host, method, path, token, slug, body string, extra http.Header) response {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	r.Host = host
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if slug != "" {
		r.Header.Set(authn.OrgSlugHeader, slug)
	}
	for k, vs := range extra {
		for _, v := range vs {
			r.Header.Add(k, v)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	out := response{code: rec.Code, header: rec.Header(), raw: rec.Body.String()}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

// weakHash hashes with the lighter parameters of an older release.
func weakHash(password string) string {
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte(password), salt, 1, 16*1024, 4, 32)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, 16*1024, 1, 4,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

// acme calls the API as acme's owner.
func (f *apiFixture) acme(t *testing.T, method, path, body string) response {
	t.Helper()
	return do(t, f.h, method, path, f.acmeToken, "acme", body)
}

// member adds someone to acme with role and returns their acme session.
func (f *apiFixture) member(t *testing.T, email, role string) string {
	t.Helper()
	addMember(t, f.store, f.acmeID, email, role)
	return mobileSession(t, f.store, email, "acme")
}

// editorToken adds an editor to acme and signs them in.
func editorToken(t *testing.T, f *apiFixture) string {
	t.Helper()
	return f.member(t, "editor@acme.test", store.RoleEditor)
}

func globexID(t *testing.T, f *apiFixture) string {
	t.Helper()
	g, err := f.store.OrgBySlug(context.Background(), "globex")
	if err != nil {
		t.Fatal(err)
	}
	return g.ID
}

// fakeLink stands in for the device bus: it records what would reach which
// device, and reports devices online only when told to.
type fakeLink struct {
	mu       sync.Mutex
	online   map[string]bool
	sent     []sentMsg
	released []string
}

type sentMsg struct {
	device, typ string
	payload     any
}

func newFakeLink(online ...string) *fakeLink {
	l := &fakeLink{online: map[string]bool{}}
	for _, id := range online {
		l.online[id] = true
	}
	return l
}

func (l *fakeLink) Send(_ context.Context, deviceID, typ string, payload any) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.online[deviceID] {
		return devicebus.ErrOffline
	}
	l.sent = append(l.sent, sentMsg{deviceID, typ, payload})
	return nil
}

func (l *fakeLink) Deliver(ctx context.Context, deviceID, typ string, payload any) error {
	return l.Send(ctx, deviceID, typ, payload)
}

func (l *fakeLink) Online(_ context.Context, deviceID string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.online[deviceID], nil
}

func (l *fakeLink) Release(_ context.Context, deviceID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.released = append(l.released, deviceID)
	return nil
}

func (l *fakeLink) messages(typ string) []sentMsg {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []sentMsg
	for _, m := range l.sent {
		if m.typ == typ {
			out = append(out, m)
		}
	}
	return out
}

// globexMade creates something in globex through the API as its owner and
// returns its id: content another tenant's requests must not reach.
func (f *apiFixture) globexMade(t *testing.T, path, body string) string {
	t.Helper()
	res := do(t, f.h, http.MethodPost, path, mobileSession(t, f.store, "owner@globex.test", "globex"), "globex", body)
	id, _ := res.body["id"].(string)
	if res.code != http.StatusCreated || id == "" {
		t.Fatalf("globex POST %s: %d %s", path, res.code, res.raw)
	}
	return id
}

// made creates something in acme through the API and returns its id.
func (f *apiFixture) made(t *testing.T, path, body string) string {
	t.Helper()
	res := f.acme(t, http.MethodPost, path, body)
	id, _ := res.body["id"].(string)
	if res.code != http.StatusCreated || id == "" {
		t.Fatalf("POST %s: %d %s", path, res.code, res.raw)
	}
	return id
}

// manifest builds a screen's manifest as the gateway serves it, checked
// against the protocol's schema.
func (f *apiFixture) manifest(t *testing.T, deviceID string) *devicewire.Manifest {
	t.Helper()
	m, err := manifest.Build(context.Background(), f.store, deviceID)
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	wiretest.Manifest(t, raw)
	return m
}

// stored marks a media item processed, as the media worker leaves it: ready,
// with an original and an image rendition. It returns their checksum.
func (f *apiFixture) stored(t *testing.T, mediaID string) string {
	t.Helper()
	sha := fmt.Sprintf("%064x", len(mediaID)*7919+int(mediaID[len(mediaID)-1]))
	ctx := context.Background()
	if _, err := f.platform.Exec(ctx, `UPDATE media_assets SET status = 'ready', sha256 = $2 WHERE id = $1`, mediaID, sha); err != nil {
		t.Fatal(err)
	}
	if _, err := f.platform.Exec(ctx, `INSERT INTO media_renditions (org_id, media_id, profile, sha256, size, content_type)
		SELECT org_id, id, p, $2, 1234, 'image/png' FROM media_assets, unnest(ARRAY['original', 'image']) p WHERE id = $1`, mediaID, sha); err != nil {
		t.Fatal(err)
	}
	return sha
}

func (f *apiFixture) menuETag(t *testing.T, menuID string) string {
	t.Helper()
	got := f.acme(t, http.MethodGet, "/v1/menus/"+menuID, "")
	if got.code != http.StatusOK {
		t.Fatalf("GET menu: %d %s", got.code, got.raw)
	}
	etag := got.header.Get("ETag")
	if etag == "" {
		t.Fatal("menu ETag missing")
	}
	return etag
}
