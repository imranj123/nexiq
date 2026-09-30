package tenancy

import "testing"

func TestResolve(t *testing.T) {
	r := Resolver{Base: "nexiq.app", Scheme: "https"}
	for host, want := range map[string]Host{
		"admin.nexiq.app":          {Kind: Platform, Name: "admin.nexiq.app"},
		"app.nexiq.app":            {Kind: Public, Name: "app.nexiq.app"},
		"nexiq.app":                {Kind: Public, Name: "nexiq.app"},
		"api.nexiq.app":            {Kind: API, Name: "api.nexiq.app"},
		"devices.nexiq.app":        {Kind: Devices, Name: "devices.nexiq.app"},
		"acme.nexiq.app":           {Kind: Tenant, Name: "acme.nexiq.app", Slug: "acme"},
		"ACME.Nexiq.App.":          {Kind: Tenant, Name: "acme.nexiq.app", Slug: "acme"},
		"acme.nexiq.app:8443":      {Kind: Tenant, Name: "acme.nexiq.app", Slug: "acme"},
		"a.b.nexiq.app":            {Kind: Unknown, Name: "a.b.nexiq.app"},
		"www.nexiq.app":            {Kind: Unknown, Name: "www.nexiq.app"},
		"xn--80ak6aa92e.nexiq.app": {Kind: Unknown, Name: "xn--80ak6aa92e.nexiq.app"},
		"acme.nexiq.app.evil.com":  {Kind: Unknown, Name: "acme.nexiq.app.evil.com"},
		"evilnexiq.app":            {Kind: Unknown, Name: "evilnexiq.app"},
		"10.0.0.1":                 {Kind: API, Name: "10.0.0.1"},
		"10.0.2.2:8787":            {Kind: API, Name: "10.0.2.2"},
		"[::1]:8787":               {Kind: API, Name: "::1"},
		"localhost:8787":           {Kind: API, Name: "localhost"},
		"":                         {Kind: Unknown, Name: ""},
	} {
		if got := r.Resolve(host); got != want {
			t.Errorf("%q: got %+v, want %+v", host, got, want)
		}
	}
	if got := (Resolver{}).Resolve("anything:8787"); got.Kind != API {
		t.Errorf("no base domain: %+v", got)
	}
}

func TestValidSlug(t *testing.T) {
	for slug, ok := range map[string]bool{
		"acme": true, "acme-coffee": true, "a1b": true, "abc": true,
		"ab": false, "-acme": false, "acme-": false, "ac--me": false, "Acme": false, "ac_me": false,
		"admin": false, "api": false, "xn--acme": false, "abcdefghijabcdefghijabcdefghijabcdefghijk": false,
	} {
		if ValidSlug(slug) != ok {
			t.Errorf("%q: want %v", slug, ok)
		}
	}
}

func TestURL(t *testing.T) {
	r := Resolver{Base: "nexiq.localhost", Scheme: "http", Port: "8787"}
	if got := r.URL("acme", "/auth/handoff?code=x"); got != "http://acme.nexiq.localhost:8787/auth/handoff?code=x" {
		t.Error(got)
	}
	if got := (Resolver{Base: "nexiq.app"}).URL("app", "/"); got != "https://app.nexiq.app/" {
		t.Error(got)
	}
	if got := (Resolver{}).URL("app", "/x"); got != "/x" {
		t.Error(got)
	}
	if got := r.Origin("Acme.nexiq.localhost:8787"); got != "http://acme.nexiq.localhost:8787" {
		t.Error(got)
	}
}
