package api_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/mail"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
)

const termsVersion = "2026-09-01"

// platformPools remembers each signup server's platform pool, for looking
// at rows no API returns.
var platformPools sync.Map

// fakeCaptcha passes the token "solved".
type fakeCaptcha struct{}

func (fakeCaptcha) Verify(_ context.Context, token, _ string) (bool, error) {
	return token == "solved", nil
}

// signupServer serves the API on real hosts with signup on.
func signupServer(t *testing.T, closed bool) (*store.Store, *apiServer) {
	t.Helper()
	s, pool := seedPools(t)
	platformPools.Store(s, pool)
	m := &recMail{}
	h := httpx.Chain(api.New(api.Deps{
		Store: s, Box: testBox(), Mail: m, Hosts: tenancy.Resolver{Base: base, Scheme: "https"},
		Billing: api.BillingConfig{TermsVersion: termsVersion, Captcha: fakeCaptcha{}, SignupClosed: closed},
	}), httpx.RequestIDs())
	return s, &apiServer{h: h, mail: m}
}

func signupBody(email, slug string, change ...string) string {
	fields := map[string]string{
		"name": `"Ada"`, "email": `"` + email + `"`, "password": `"a long enough passphrase"`,
		"org_name": `"Ada's Cafe"`, "slug": `"` + slug + `"`, "accept_terms": "true",
		"terms_version": `"` + termsVersion + `"`, "captcha_token": `"solved"`,
	}
	for i := 0; i+1 < len(change); i += 2 {
		fields[change[i]] = change[i+1]
	}
	parts := make([]string, 0, len(fields))
	for k, v := range fields {
		parts = append(parts, fmt.Sprintf("%q:%s", k, v))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func TestSignupVerifiesThenCreatesTheOrganization(t *testing.T) {
	s, srv := signupServer(t, false)
	ctx := context.Background()
	app := &browser{t: t, h: srv.h, host: "app." + base}

	if r := app.do(http.MethodGet, "/v1/signup/slugs/adas-cafe", ""); r.code != http.StatusOK || r.body["available"] != true {
		t.Fatalf("free slug: %d %s", r.code, r.raw)
	}
	plans := app.do(http.MethodGet, "/v1/signup/plans", "")
	if list := decodeArray(t, plans.raw); plans.code != http.StatusOK || len(list) != 2 ||
		list[0].(map[string]any)["id"] != "standard" || strings.Contains(plans.raw, "provider_price_id") {
		t.Fatalf("plans: %d %s", plans.code, plans.raw)
	}
	res := app.do(http.MethodPost, "/v1/signup", signupBody("ada@cafe.test", "adas-cafe"))
	if res.code != http.StatusAccepted || res.body["email"] != "ada@cafe.test" {
		t.Fatalf("signup: %d %s", res.code, res.raw)
	}
	msg := srv.mail.last(t, "ada@cafe.test", mail.SignupVerify)
	if !strings.HasPrefix(msg.Data["action_url"], "https://app."+base+"/signup/verify?token=") ||
		msg.Data["org_url"] != "https://adas-cafe."+base+"/" {
		t.Fatalf("mail: %+v", msg.Data)
	}
	// Nothing exists yet, but the slug is held for the signup.
	if _, err := s.UserByEmail(ctx, "ada@cafe.test"); err == nil {
		t.Fatal("the account exists before the email was confirmed")
	}
	if r := app.do(http.MethodGet, "/v1/signup/slugs/adas-cafe", ""); r.body["available"] != false || r.body["reason"] != "taken" {
		t.Fatalf("reserved slug: %s", r.raw)
	}
	if r := app.do(http.MethodPost, "/v1/signup", signupBody("bob@cafe.test", "adas-cafe")); r.code != http.StatusConflict {
		t.Fatalf("someone else took the reserved slug: %d %s", r.code, r.raw)
	}

	token := tokenIn(t, msg.Data["action_url"])
	done := app.do(http.MethodPost, "/v1/signup/verify", `{"token":"`+token+`"}`)
	link, _ := done.body["url"].(string)
	if done.code != http.StatusOK || done.body["org_slug"] != "adas-cafe" ||
		!strings.HasPrefix(link, "https://adas-cafe."+base+"/auth/handoff?code=") {
		t.Fatalf("verify: %d %s", done.code, done.raw)
	}
	if again := app.do(http.MethodPost, "/v1/signup/verify", `{"token":"`+token+`"}`); again.code != http.StatusNotFound {
		t.Fatalf("verified twice: %d", again.code)
	}

	// The handoff continues on the new host, where the owner sets up the
	// second factor every owner needs, then is signed in.
	tenant := &browser{t: t, h: srv.h, host: "adas-cafe." + base}
	ho := tenant.do(http.MethodPost, "/v1/auth/handoff", `{"code":"`+tokenIn(t, link)+`"}`)
	if ho.code != http.StatusOK || ho.body["status"] != "mfa_enrollment_required" || ho.body["challenge"] == nil {
		t.Fatalf("handoff: %d %s", ho.code, ho.raw)
	}
	if sess := session(t, enrollMFA(t, tenant, ho.body["challenge"].(string))); sess["role"] != "owner" {
		t.Fatalf("after enrolling: %v", sess)
	}
	b := tenant.do(http.MethodGet, "/v1/billing", "")
	ent, _ := b.body["entitlements"].(map[string]any)
	// A card comes first: no screen until checkout has one, and the trial
	// starts with the subscription.
	if b.code != http.StatusOK || b.body["status"] != "pending" || b.body["plan"] != "standard" ||
		ent["device_limit"] != float64(0) || b.body["trial_ends_at"] != nil {
		t.Fatalf("billing: %d %s", b.code, b.raw)
	}
	org, _ := s.OrgBySlug(ctx, "adas-cafe")
	if org.Billing.Status != billing.StatusPending {
		t.Fatalf("status %q", org.Billing.Status)
	}
	u, err := s.UserByEmail(ctx, "ada@cafe.test")
	if err != nil || u.EmailVerifiedAt == nil || u.Name != "Ada" {
		t.Fatalf("account: %+v %v", u, err)
	}
	audit, _, err := s.AuditPage(ctx, store.AuditFilter{OrgID: org.ID, Action: "org.signed_up"}, nil, 10)
	if err != nil || len(audit) != 1 || audit[0].ActorEmail != "ada@cafe.test" {
		t.Fatalf("audit: %v %v", len(audit), err)
	}
	var accepted int
	pool, _ := platformPools.Load(s)
	if err := pool.(*pgxpool.Pool).QueryRow(ctx,
		`SELECT count(*) FROM terms_acceptances WHERE org_id = $1 AND user_id = $2 AND version = $3`,
		org.ID, u.ID, termsVersion).Scan(&accepted); err != nil || accepted != 1 {
		t.Fatalf("terms acceptance: %d %v", accepted, err)
	}
}

// An address that has an account gets an email saying so; the response is
// the same as for a new one, so signup cannot test which addresses exist.
func TestSignupDoesNotRevealAccounts(t *testing.T) {
	_, srv := signupServer(t, false)
	app := &browser{t: t, h: srv.h, host: "app." + base}
	fresh := app.do(http.MethodPost, "/v1/signup", signupBody("new@cafe.test", "new-cafe"))
	known := app.do(http.MethodPost, "/v1/signup", signupBody("owner@acme.test", "other-cafe"))
	if fresh.code != known.code || len(fresh.body) != len(known.body) {
		t.Fatalf("responses differ: %d %s / %d %s", fresh.code, fresh.raw, known.code, known.raw)
	}
	if msg := srv.mail.last(t, "owner@acme.test", mail.SignupExists); msg.Data["action_url"] != "https://app."+base+"/login" {
		t.Fatalf("exists mail: %+v", msg.Data)
	}
	if srv.mail.count("owner@acme.test", mail.SignupVerify) != 0 {
		t.Fatal("an existing account was sent a signup link")
	}
	if r := app.do(http.MethodGet, "/v1/signup/slugs/other-cafe", ""); r.body["available"] != true {
		t.Fatalf("a slug was reserved for an existing account: %s", r.raw)
	}
}

func TestSignupRefusesWhatItShould(t *testing.T) {
	_, srv := signupServer(t, false)
	app := &browser{t: t, h: srv.h, host: "app." + base}
	for name, c := range map[string]struct {
		body string
		code int
		prob string
	}{
		"captcha":        {signupBody("a1@x.test", "a-cafe", "captcha_token", `"robot"`), 400, "captcha_failed"},
		"terms":          {signupBody("a2@x.test", "a-cafe", "accept_terms", "false"), 422, "terms_required"},
		"old terms":      {signupBody("a3@x.test", "a-cafe", "terms_version", `"2020-01-01"`), 422, "terms_required"},
		"weak password":  {signupBody("a4@x.test", "a-cafe", "password", `"password"`), 422, "weak_password"},
		"taken slug":     {signupBody("a5@x.test", "acme"), 409, "slug_taken"},
		"invalid slug":   {signupBody("a6@x.test", "admin"), 422, "slug_invalid"},
		"sales-led plan": {signupBody("a7@x.test", "a-cafe", "plan", `"enterprise"`), 422, "unknown_plan"},
	} {
		if r := app.do(http.MethodPost, "/v1/signup", c.body); r.code != c.code || r.problem(t) != c.prob {
			t.Errorf("%s: %d %s", name, r.code, r.raw)
		}
	}
	// A few tries per address an hour.
	for i := range 4 {
		r := app.do(http.MethodPost, "/v1/signup", signupBody("spam@x.test", "spam-cafe"))
		if want := map[bool]int{true: http.StatusTooManyRequests, false: http.StatusAccepted}[i == 3]; r.code != want {
			t.Fatalf("try %d: %d %s", i, r.code, r.raw)
		}
	}
	if r := app.do(http.MethodPost, "/v1/signup/verify", `{"token":"nope"}`); r.code != http.StatusNotFound || r.problem(t) != "token_invalid" {
		t.Fatalf("unknown token: %d %s", r.code, r.raw)
	}

	_, closed := signupServer(t, true)
	shut := &browser{t: t, h: closed.h, host: "app." + base}
	if r := shut.do(http.MethodPost, "/v1/signup", signupBody("a@x.test", "a-cafe")); r.code != http.StatusForbidden || r.problem(t) != "signup_closed" {
		t.Fatalf("closed: %d %s", r.code, r.raw)
	}
}

// enrollMFA sets up an authenticator for a sign-in's enrollment challenge,
// on b's host, and returns the sign-in it completes.
func enrollMFA(t *testing.T, b *browser, challenge string) response {
	t.Helper()
	en := b.do(http.MethodPost, "/v1/auth/mfa/enroll", `{"challenge":"`+challenge+`"}`)
	secret, _ := en.body["secret"].(string)
	if en.code != http.StatusOK || secret == "" {
		t.Fatalf("enroll: %d %s", en.code, en.raw)
	}
	code, _ := auth.TOTPCode(secret, auth.TOTPStep(time.Now()))
	return b.do(http.MethodPost, "/v1/auth/mfa/enroll/confirm", `{"challenge":"`+challenge+`","code":"`+code+`"}`)
}
