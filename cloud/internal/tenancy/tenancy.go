// Package tenancy decides what a request's host is: the platform console,
// the public app, the API, the device gateway, or one organization.
package tenancy

import (
	"net"
	"strings"
)

// Kind is what a host serves.
type Kind int

// Host kinds.
const (
	// Unknown hosts get a 404: never guess a tenant.
	Unknown Kind = iota
	// API is api.<domain>, an IP address or localhost (phones and emulators
	// reach a development machine that way; health checks, a load
	// balancer's node address), or every host when there is no base domain:
	// bearer tokens only.
	API
	// Platform is admin.<domain>, the platform console: staff only.
	Platform
	// Public is app.<domain> (and the bare domain): sign-in, sign-up and
	// picking an organization.
	Public
	// Tenant is <slug>.<domain>, one organization's console.
	Tenant
	// Devices is devices.<domain>, the device gateway.
	Devices
)

func (k Kind) String() string {
	return [...]string{"unknown", "api", "platform", "public", "tenant", "devices"}[k]
}

// Web reports whether the host serves browsers, which authenticate with a
// host-only cookie instead of a bearer token.
func (k Kind) Web() bool { return k == Platform || k == Public || k == Tenant }

// Host is a resolved request host.
type Host struct {
	Kind Kind
	// Name is the host without port, lower case.
	Name string
	// Slug is the organization of a Tenant host.
	Slug string
}

// reserved are labels no organization may use as its slug: the platform's
// own hosts and names people would mistake for them.
var reserved = map[string]bool{
	"admin": true, "app": true, "api": true, "devices": true, "www": true, "mail": true, "email": true,
	"status": true, "docs": true, "help": true, "support": true, "static": true, "assets": true,
	"cdn": true, "media": true, "files": true, "auth": true, "login": true, "signup": true, "billing": true,
	"platform": true, "console": true, "dashboard": true, "nexiq": true, "staging": true, "dev": true,
	"test": true, "demo": true, "internal": true, "security": true, "abuse": true, "postmaster": true,
	"root": true, "system": true, "localhost": true,
}

// ValidSlug reports whether s can name an organization's host: a DNS label
// of 3–40 lower-case letters, digits and single hyphens, not reserved and not
// an IDN (xn--) label.
func ValidSlug(s string) bool {
	if len(s) < 3 || len(s) > 40 || reserved[s] || strings.HasPrefix(s, "xn--") ||
		s[0] == '-' || s[len(s)-1] == '-' || strings.Contains(s, "--") {
		return false
	}
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// Resolver resolves hosts under one base domain and builds URLs on them.
type Resolver struct {
	// Base is the platform's domain, "" for single-host mode.
	Base string
	// Scheme and Port are those of public URLs.
	Scheme string
	Port   string
}

// Resolve classifies a Host header value.
func (r Resolver) Resolve(hostHeader string) Host {
	name := strings.ToLower(strings.TrimSuffix(stripPort(hostHeader), "."))
	h := Host{Name: name}
	if r.Base == "" || name == "localhost" || net.ParseIP(strings.Trim(name, "[]")) != nil {
		h.Kind = API
		return h
	}
	switch name {
	case "admin." + r.Base:
		h.Kind = Platform
	case "app." + r.Base, r.Base:
		h.Kind = Public
	case "api." + r.Base:
		h.Kind = API
	case "devices." + r.Base:
		h.Kind = Devices
	default:
		if label, ok := strings.CutSuffix(name, "."+r.Base); ok && !strings.Contains(label, ".") && ValidSlug(label) {
			h.Kind, h.Slug = Tenant, label
		}
	}
	return h
}

func stripPort(h string) string {
	if host, _, err := net.SplitHostPort(h); err == nil {
		return host
	}
	return h
}

// HostFor is the host name of an organization, or of "admin", "app", "api".
func (r Resolver) HostFor(label string) string {
	if r.Base == "" {
		return ""
	}
	return label + "." + r.Base
}

// URL is an absolute link to path on the host labelled label ("app",
// "admin" or an organization's slug). With no base domain it is the path.
func (r Resolver) URL(label, path string) string {
	if r.Base == "" {
		return path
	}
	scheme := r.Scheme
	if scheme == "" {
		scheme = "https"
	}
	host := r.HostFor(label)
	if r.Port != "" {
		host += ":" + r.Port
	}
	return scheme + "://" + host + path
}

// Origin is the browser Origin of pages served from hostHeader.
func (r Resolver) Origin(hostHeader string) string {
	scheme := r.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return scheme + "://" + strings.ToLower(hostHeader)
}
