package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/mail"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
)

// Signup limits.
const (
	// signupTTL is how long a verification link works (and the slug stays
	// reserved).
	signupTTL = 24 * time.Hour
	// Per address a signup comes from, and per email address, an hour.
	signupsPerIP    = 10
	signupsPerEmail = 3
	// slugChecksPerIP a minute: the form checks as the name is typed.
	slugChecksPerIP = 60
)

// SignupStart is the signup form.
type SignupStart struct {
	Name         string `json:"name" minLength:"1" maxLength:"120" doc:"Your name."`
	Email        string `json:"email" format:"email" maxLength:"254"`
	Password     string `json:"password" minLength:"1" maxLength:"256"`
	OrgName      string `json:"org_name" minLength:"1" maxLength:"120" doc:"The organization's name."`
	Slug         string `json:"slug" minLength:"3" maxLength:"40" doc:"Its host: <slug>.<domain>."`
	Plan         string `json:"plan,omitempty" maxLength:"40" doc:"A self-serve plan; the first one by default."`
	AcceptTerms  bool   `json:"accept_terms" doc:"Must be true: the terms of service and privacy policy are accepted."`
	TermsVersion string `json:"terms_version" maxLength:"40" doc:"The version shown, from /config.js."`
	CaptchaToken string `json:"captcha_token,omitempty" maxLength:"2048" doc:"The Turnstile challenge's token."`
}

// SignupPending says where the verification link went.
type SignupPending struct {
	Email string `json:"email"`
}

// SignupVerify carries the emailed token.
type SignupVerify struct {
	Token string `json:"token" minLength:"1" maxLength:"128"`
}

// SignupDone is the new organization, and the link that signs its owner in
// there.
type SignupDone struct {
	OrgSlug string `json:"org_slug"`
	URL     string `json:"url" doc:"Open within two minutes: it signs the browser in to the new organization's host."`
}

func (s *server) registerSignup(api huma.API) {
	huma.Register(api, operation("list-signup-plans", http.MethodGet, "/v1/signup/plans",
		"The plans signup offers", "signup"), s.listSignupPlans)
	huma.Register(api, operation("check-signup-slug", http.MethodGet, "/v1/signup/slugs/{slug}",
		"Is a workspace address free", "signup", withErrors(http.StatusTooManyRequests)), s.checkSignupSlug)
	huma.Register(api, operation("signup", http.MethodPost, "/v1/signup", "Sign up: create an organization", "signup",
		withStatus(http.StatusAccepted),
		withErrors(http.StatusBadRequest, http.StatusForbidden, http.StatusConflict, http.StatusTooManyRequests),
		withDescription("Mails a link to the address. The organization and account are created when it is followed. "+
			"The answer is the same whether or not the address already has an account.")), s.signup)
	huma.Register(api, operation("verify-signup", http.MethodPost, "/v1/signup/verify",
		"Confirm the email and create the organization", "signup",
		withErrors(http.StatusNotFound, http.StatusConflict)), s.verifySignup)
}

func (s *server) listSignupPlans(ctx context.Context, _ *struct{}) (*bodyOut[[]PlanView], error) {
	plans, err := s.store.Plans(ctx, false)
	if err != nil {
		return nil, err
	}
	out := []PlanView{}
	for _, p := range plans {
		if p.SelfServe {
			out = append(out, toPlanView(p, false))
		}
	}
	return &bodyOut[[]PlanView]{Body: out}, nil
}

func (s *server) checkSignupSlug(ctx context.Context, in *struct {
	Slug string `path:"slug" maxLength:"63"`
},
) (*bodyOut[SlugCheck], error) {
	if err := s.limit(ctx, "slug-check:"+clientIP(ctx), slugChecksPerIP, time.Minute,
		"Too many checks. Wait a minute and try again."); err != nil {
		return nil, err
	}
	return s.checkSlug(ctx, in)
}

// limit counts one hit against key and refuses past max in window.
func (s *server) limit(ctx context.Context, key string, maxHits int, window time.Duration, detail string) error {
	ok, wait, err := s.store.Hit(ctx, key, maxHits, window)
	if err != nil {
		return err
	}
	if !ok {
		return retryAfter(problem(http.StatusTooManyRequests, CodeRateLimited, detail), wait)
	}
	return nil
}

// signupPlan is the plan a signup asked for, or the first self-serve one.
func (s *server) signupPlan(ctx context.Context, id string) (*store.Plan, error) {
	plans, err := s.store.Plans(ctx, false)
	if err != nil {
		return nil, err
	}
	for _, p := range plans {
		if p.SelfServe && (id == "" || p.ID == id) {
			return p, nil
		}
	}
	return nil, unknownPlan()
}

func (s *server) signup(ctx context.Context, in *struct{ Body SignupStart }) (*bodyOut[SignupPending], error) {
	if s.billingCfg.SignupClosed {
		return nil, problem(http.StatusForbidden, CodeSignupClosed, "Signing up is closed here. Contact sales for an account.")
	}
	b := in.Body
	email := strings.ToLower(strings.TrimSpace(b.Email))
	if err := s.limit(ctx, "signup-ip:"+clientIP(ctx), signupsPerIP, time.Hour,
		"Too many signups from here. Try again later."); err != nil {
		return nil, err
	}
	if err := s.limit(ctx, "signup-email:"+email, signupsPerEmail, time.Hour,
		"Too many signups for that address. Check your inbox, or try again later."); err != nil {
		return nil, err
	}
	if c := s.billingCfg.Captcha; c != nil {
		ok, err := c.Verify(ctx, b.CaptchaToken, clientIP(ctx))
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, problem(http.StatusBadRequest, CodeCaptchaFailed, "The challenge was not solved. Try it again.")
		}
	}
	if !b.AcceptTerms || b.TermsVersion != s.billingCfg.TermsVersion {
		return nil, problem(http.StatusUnprocessableEntity, CodeTermsRequired,
			"Accept the current terms of service and privacy policy to sign up (reload the page if they changed).")
	}
	if err := auth.CheckPassword(b.Password, email); err != nil {
		return nil, weakPassword(err)
	}
	// Whether it is free is decided with the signup stored, where an
	// earlier signup from the same address no longer holds it.
	slug := strings.ToLower(strings.TrimSpace(b.Slug))
	if !tenancy.ValidSlug(slug) {
		return nil, problem(http.StatusUnprocessableEntity, CodeSlugInvalid,
			"An address is 3–40 lower-case letters, digits and single hyphens, and not a reserved name.")
	}
	plan, err := s.signupPlan(ctx, b.Plan)
	if err != nil {
		return nil, err
	}
	pending := &bodyOut[SignupPending]{Body: SignupPending{Email: email}}

	if _, err := s.store.UserByEmail(ctx, email); err == nil {
		// Tell the address, not the caller.
		return pending, s.mail.Enqueue(ctx, s.store, mail.Message{To: email, Template: mail.SignupExists, Data: map[string]string{
			"email": email, "action_url": s.hosts.URL("app", "/login"),
		}})
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	hash, err := auth.Hash(ctx, b.Password)
	if err != nil {
		return nil, err
	}
	err = s.store.InTx(ctx, func(tx *store.Store) error {
		token, err := tx.CreateSignup(ctx, store.Signup{
			Email: email, Name: strings.TrimSpace(b.Name), PasswordHash: hash, OrgName: strings.TrimSpace(b.OrgName),
			Slug: slug, Plan: plan.ID, TermsVersion: b.TermsVersion, IP: clientIP(ctx),
			UserAgent: truncate(requestMeta(ctx).userAgent, 512),
		}, signupTTL)
		if err != nil {
			return err
		}
		return s.mail.Enqueue(ctx, tx, mail.Message{To: email, Template: mail.SignupVerify, Data: map[string]string{
			"name": strings.TrimSpace(b.Name), "email": email, "org_name": strings.TrimSpace(b.OrgName),
			"org_url":    s.hosts.URL(slug, "/"),
			"action_url": s.hosts.URL("app", "/signup/verify?token="+url.QueryEscape(token)),
		}})
	})
	if errors.Is(err, store.ErrSlugTaken) {
		return nil, problem(http.StatusConflict, CodeSlugTaken, "That address is taken. Choose another.")
	}
	if err != nil {
		return nil, err
	}
	return pending, nil
}

// verifySignup creates what a signup asked for, now that its email is
// proven: the account, the organization (trialing), its owner, and the
// record of the terms accepted. It hands the browser to the new host.
func (s *server) verifySignup(ctx context.Context, in *struct{ Body SignupVerify }) (*bodyOut[SignupDone], error) {
	var (
		user *store.User
		org  *store.Organization
	)
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		sg, err := tx.TakeSignup(ctx, in.Body.Token)
		if err != nil {
			return err
		}
		plan, err := tx.PlanByID(ctx, sg.Plan)
		if err != nil {
			return err
		}
		if user, err = tx.CreateAccount(ctx, store.NewAccount{
			Email: sg.Email, PasswordHash: sg.PasswordHash, Name: sg.Name, EmailVerified: true,
		}); err != nil {
			return err
		}
		n := store.NewOrg{Name: sg.OrgName, Slug: sg.Slug, Plan: plan.ID}
		if plan.Billing == billing.Stripe {
			// A trial of the plan's length; none means subscribing at once
			// (dunning starts when the reconcile sees it).
			end := time.Now().Add(time.Duration(plan.TrialDays) * 24 * time.Hour)
			n.BillingStatus, n.TrialEndsAt = billing.StatusTrialing, &end
		}
		if org, err = tx.CreateOrgWith(ctx, n); err != nil {
			return err
		}
		if _, err := tx.AddMembership(ctx, org.ID, user.ID, store.RoleOwner, nil); err != nil {
			return err
		}
		if err := tx.RecordTermsAcceptance(ctx, org.ID, user.ID, sg.TermsVersion, sg.IP, sg.UserAgent); err != nil {
			return err
		}
		e := entry(ctx, org.ID, "org.signed_up", "org", org.ID, map[string]any{"slug": org.Slug, "plan": plan.ID})
		e.ActorType, e.ActorID, e.ActorEmail = store.ActorUser, user.ID, user.Email
		return tx.Audit(ctx, e)
	})
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, problem(http.StatusNotFound, CodeTokenInvalid,
			"This link has expired or was already used. Sign up again, or sign in if you finished before.")
	case errors.Is(err, store.ErrEmailTaken):
		return nil, problem(http.StatusConflict, CodeEmailTaken, "That address has an account now. Sign in instead.")
	case errors.Is(err, store.ErrSlugTaken):
		return nil, problem(http.StatusConflict, CodeSlugTaken, "That address was taken meanwhile. Sign up again with another.")
	case err != nil:
		return nil, err
	}
	code, err := s.store.CreateHandoff(ctx, store.Handoff{
		UserID: user.ID, OrgID: org.ID, Host: s.hosts.HostFor(org.Slug),
	}, handoffTTL)
	if err != nil {
		return nil, err
	}
	return &bodyOut[SignupDone]{Body: SignupDone{
		OrgSlug: org.Slug, URL: s.hosts.URL(org.Slug, "/auth/handoff?code="+url.QueryEscape(code)),
	}}, nil
}
