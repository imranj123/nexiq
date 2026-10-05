// Package config reads the cloud's settings from the environment.
//
// Every setting is a NEXIQ_* variable. A secret may instead name a file with
// the same variable plus _FILE (NEXIQ_DATABASE_URL_FILE), which is how
// Kubernetes secrets are mounted. Setting both is an error.
package config

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

// Env names a deployment environment.
type Env string

// The environments the cloud knows. Development relaxes a few production
// rules (text logs, automatic migrations); nothing else depends on it.
const (
	Development Env = "development"
	Staging     Env = "staging"
	Production  Env = "production"
)

// Config is the cloud's complete runtime configuration.
type Config struct {
	Env Env
	// InstanceID names this process in logs and in device presence rows; it
	// defaults to the host name, which is the pod name on Kubernetes.
	InstanceID string

	// HTTPAddr is the public listener: API, admin web app and device gateway.
	HTTPAddr string
	// AdminAddr serves probes, metrics and pprof. Never expose it publicly.
	AdminAddr string

	DatabaseURL      string
	DatabaseMaxConns int32

	LogLevel  slog.Level
	LogFormat string // "json" or "text"

	// TrustedProxies are the load balancers whose X-Forwarded-For header is
	// believed. Empty means the TCP peer is the client.
	TrustedProxies []netip.Prefix

	// ShutdownDelay keeps serving, while reporting not-ready, so load
	// balancers stop routing here before listeners close.
	ShutdownDelay time.Duration
	// ShutdownTimeout bounds the whole graceful shutdown.
	ShutdownTimeout time.Duration
	// DeviceEnroll is how the gateway admits a key it has never seen: "tofu"
	// (the first connection enrolls it) or "allowlist" (only units
	// registered in inventory by their key).
	DeviceEnroll string
	// GatewayDrain spreads device reconnects over this window on shutdown so
	// a rollout does not turn into a reconnect storm.
	GatewayDrain time.Duration

	// Argon2Concurrency caps concurrent password hashes (64 MiB each); 0
	// derives it from the memory limit.
	Argon2Concurrency int

	// AutoMigrate migrates at startup. Development only: elsewhere the
	// `migrate` command runs once per release, before the rollout.
	AutoMigrate bool

	// BaseDomain splits hosts into admin.<d> (platform console), app.<d>
	// (sign-in and sign-up), api.<d> (the mobile API) and <slug>.<d>
	// (organizations). Empty makes every host the API host: bearer tokens
	// only, for tests and one-host installs.
	BaseDomain string
	// PublicScheme and PublicPort build the links in emails and redirects:
	// scheme://<host>.<BaseDomain>[:port].
	PublicScheme string
	PublicPort   string

	// DataKey seals secrets at rest (TOTP keys); DataKeyPrevious still opens
	// values sealed before a rotation.
	DataKey         []byte
	DataKeyPrevious [][]byte
	// DevDataKey reports that DataKey is the fixed development key.
	DevDataKey bool

	// SMTPURL is smtp://[user:password@]host:port[?tls=starttls|tls|none].
	SMTPURL  string
	MailFrom string

	// S3 is the bucket media is kept in (internal/storage).
	S3 S3

	// Media configures the media worker (`nexiq-cloud media-worker`).
	Media Media

	// Billing configures Stripe and self-serve signup.
	Billing Billing

	// Mobile is what the phone app is told about its versions (GET /v1/meta).
	Mobile Mobile

	// Security is how the deployment presents itself to browsers and to
	// people reporting vulnerabilities.
	Security Security
	// BLE signs the grants that let a phone set a screen up over Bluetooth
	// (ADR 0018).
	BLE BLE
}

// BLE is Bluetooth setup's grant signing key.
type BLE struct {
	// GrantKey is the Ed25519 seed grants are signed with; nil turns grants
	// off (every screen then needs the code on the TV).
	GrantKey []byte
	// GrantKeyID names it; screens trust keys by id (/etc/nexiq/setup-grant-keys).
	GrantKeyID string
	// DevGrantKey reports the fixed development key.
	DevGrantKey bool
}

// Security configures HSTS preload and /.well-known/security.txt.
type Security struct {
	// HSTSPreload adds "preload" to HSTS. Only once the domain is ready to
	// serve HTTPS on every subdomain for good (docs/launch/go-no-go.md).
	HSTSPreload bool
	// Contact is where vulnerability reports go (mailto: or https:).
	Contact string
	// PolicyURL is the disclosure policy, if published.
	PolicyURL string
}

// Mobile is the phone app's supported versions, per platform. An app older
// than the minimum asks to be updated before it is used.
type Mobile struct {
	MinIOS, LatestIOS, IOSStoreURL             string
	MinAndroid, LatestAndroid, AndroidStoreURL string
}

// Billing configures the payment provider and self-serve signup.
type Billing struct {
	// Provider is who takes payments: stripe or paymentslk. Empty means
	// Stripe when its key is set, and no online payment otherwise.
	Provider string
	// PaymentsLKSecretKey (sk_test_… or sk_live_…) turns payments.lk on.
	PaymentsLKSecretKey string
	// PaymentsLKWebhookSecret (whsec_…) checks its webhook signatures.
	PaymentsLKWebhookSecret string
	// PaymentsLKAPIBase is payments.lk's API, or a double in development.
	PaymentsLKAPIBase string
	// AppScheme is the mobile app's URL scheme, which checkouts started in
	// the app return to (nexiq; nexiq-dev for development builds).
	AppScheme string
	// StripeSecretKey is a secret (sk_…) or restricted (rk_…) key; empty
	// turns checkout and the portal off.
	StripeSecretKey string
	// StripeWebhookSecret (whsec_…) checks webhook signatures.
	StripeWebhookSecret string
	// StripeAPIBase is Stripe's API, or stripe-mock in development.
	StripeAPIBase string
	// StripeTax turns on Stripe Tax and tax-id collection in checkout.
	StripeTax bool
	// Currency is the billing currency (ISO 4217, lower case).
	Currency string
	// TurnstileSiteKey and TurnstileSecret are Cloudflare Turnstile's for
	// signup. Without a secret signup has no challenge (development only).
	TurnstileSiteKey, TurnstileSecret string
	// TermsVersion is the version of the terms signup accepts, recorded
	// with each acceptance.
	TermsVersion string
	// SignupEnabled offers self-serve signup on app.
	SignupEnabled bool
}

// Media configures the media worker.
type Media struct {
	// Concurrency is how many files one worker converts at once; ffmpeg
	// uses every core for each.
	Concurrency int
	// WorkDir holds originals and renditions while they are made: give it
	// room for two copies of the largest upload (8 GiB).
	WorkDir string
	// ClamAVAddr is clamd's host:port; empty skips scanning.
	ClamAVAddr string
	// ImportPrivate lets imports reach private addresses: development only.
	ImportPrivate bool
}

// S3 reaches the media bucket. PublicEndpoint is where presigned URLs point:
// the content domain, a separate registrable domain (a CDN in production).
type S3 struct {
	Endpoint, PublicEndpoint, Region, Bucket string
	AccessKey, SecretKey                     string
	PathStyle                                bool
}

// FromEnvironment loads the configuration of this process.
func FromEnvironment() (*Config, error) {
	return Load(os.Getenv, os.ReadFile)
}

// Load reads the configuration through getenv and readFile, so tests need not
// touch the real environment. Every problem is reported, not just the first.
func Load(getenv func(string) string, readFile func(string) ([]byte, error)) (*Config, error) {
	r := reader{getenv: getenv, readFile: readFile}

	env := Env(r.str("NEXIQ_ENV", string(Development)))
	switch env {
	case Development, Staging, Production:
	default:
		r.fail("NEXIQ_ENV must be development, staging or production, not %q", env)
	}
	dev := env == Development

	host, _ := os.Hostname()
	cfg := &Config{
		Env:               env,
		InstanceID:        r.str("NEXIQ_INSTANCE_ID", host),
		HTTPAddr:          r.str("NEXIQ_HTTP_ADDR", r.str("NEXIQ_API_ADDR", ":8787")),
		AdminAddr:         r.str("NEXIQ_ADMIN_ADDR", ":9090"),
		DatabaseURL:       r.secret("NEXIQ_DATABASE_URL"),
		DatabaseMaxConns:  int32(r.intIn("NEXIQ_DATABASE_MAX_CONNS", 20, 1, 1000)), //nolint:gosec // G115: bounded to 1..1000
		LogLevel:          r.level("NEXIQ_LOG_LEVEL", slog.LevelInfo),
		LogFormat:         r.str("NEXIQ_LOG_FORMAT", map[bool]string{true: "text", false: "json"}[dev]),
		TrustedProxies:    r.prefixes("NEXIQ_TRUSTED_PROXIES"),
		ShutdownDelay:     r.duration("NEXIQ_SHUTDOWN_DELAY", map[bool]time.Duration{true: 0, false: 5 * time.Second}[dev]),
		ShutdownTimeout:   r.duration("NEXIQ_SHUTDOWN_TIMEOUT", 30*time.Second),
		GatewayDrain:      r.duration("NEXIQ_GATEWAY_DRAIN", 20*time.Second),
		DeviceEnroll:      r.str("NEXIQ_DEVICE_ENROLL", "tofu"),
		Argon2Concurrency: r.intIn("NEXIQ_ARGON2_CONCURRENCY", 0, 0, 256),
		AutoMigrate:       r.boolean("NEXIQ_AUTO_MIGRATE", false),
		BaseDomain:        strings.ToLower(strings.TrimSuffix(r.str("NEXIQ_BASE_DOMAIN", ""), ".")),
		PublicScheme:      r.str("NEXIQ_PUBLIC_SCHEME", map[bool]string{true: "http", false: "https"}[dev]),
		PublicPort:        r.str("NEXIQ_PUBLIC_PORT", ""),
		SMTPURL:           r.secret("NEXIQ_SMTP_URL"),
	}
	cfg.Media = Media{
		Concurrency:   r.intIn("NEXIQ_MEDIA_CONCURRENCY", 1, 1, 16),
		WorkDir:       r.str("NEXIQ_MEDIA_WORK_DIR", ""),
		ClamAVAddr:    r.str("NEXIQ_CLAMAV_ADDR", ""),
		ImportPrivate: r.boolean("NEXIQ_MEDIA_IMPORT_PRIVATE", false),
	}
	if cfg.Media.ImportPrivate && !dev {
		r.fail("NEXIQ_MEDIA_IMPORT_PRIVATE is for development only: imports must never reach the cluster network")
	}
	if a := cfg.Media.ClamAVAddr; a != "" {
		if _, _, err := net.SplitHostPort(a); err != nil {
			r.fail("NEXIQ_CLAMAV_ADDR must be host:port, not %q", a)
		}
	}
	// Development defaults are compose.yaml's S3 server.
	cfg.S3 = S3{
		Endpoint:       r.str("NEXIQ_S3_ENDPOINT", map[bool]string{true: "http://localhost:9000"}[dev]),
		PublicEndpoint: r.str("NEXIQ_S3_PUBLIC_ENDPOINT", ""),
		Region:         r.str("NEXIQ_S3_REGION", "us-east-1"),
		Bucket:         r.str("NEXIQ_S3_BUCKET", map[bool]string{true: "nexiq-dev"}[dev]),
		AccessKey:      r.secret("NEXIQ_S3_ACCESS_KEY"),
		SecretKey:      r.secret("NEXIQ_S3_SECRET_KEY"),
		PathStyle:      r.boolean("NEXIQ_S3_PATH_STYLE", dev),
	}
	if dev && cfg.S3.AccessKey == "" && cfg.S3.SecretKey == "" && getenv("NEXIQ_S3_SECRET_KEY_FILE") == "" {
		cfg.S3.AccessKey, cfg.S3.SecretKey = "nexiq-dev", "nexiq-dev-secret"
	}
	if cfg.S3.PublicEndpoint == "" {
		cfg.S3.PublicEndpoint = cfg.S3.Endpoint
	}
	// Browsers, phones and screens use the public endpoint: https outside
	// development. The internal one may be plain http inside the cluster.
	if u := cfg.S3.PublicEndpoint; u != "" && !strings.HasPrefix(u, "https://") && (!dev || !strings.HasPrefix(u, "http://")) {
		r.fail("NEXIQ_S3_PUBLIC_ENDPOINT must be an https:// URL outside development, not %q", u)
	}
	if cfg.S3.Bucket == "" {
		r.fail("NEXIQ_S3_BUCKET is required outside development (the media bucket)")
	}
	cfg.Billing = Billing{
		Provider:                strings.ToLower(r.str("NEXIQ_BILLING_PROVIDER", "")),
		PaymentsLKSecretKey:     r.secret("NEXIQ_PAYMENTSLK_SECRET_KEY"),
		PaymentsLKWebhookSecret: r.secret("NEXIQ_PAYMENTSLK_WEBHOOK_SECRET"),
		PaymentsLKAPIBase:       strings.TrimSuffix(r.str("NEXIQ_PAYMENTSLK_API_BASE", "https://api.payments.lk"), "/"),
		AppScheme:               r.str("NEXIQ_MOBILE_APP_SCHEME", "nexiq"),
		StripeSecretKey:         r.secret("NEXIQ_STRIPE_SECRET_KEY"),
		StripeWebhookSecret:     r.secret("NEXIQ_STRIPE_WEBHOOK_SECRET"),
		StripeAPIBase:           strings.TrimSuffix(r.str("NEXIQ_STRIPE_API_BASE", "https://api.stripe.com"), "/"),
		StripeTax:               r.boolean("NEXIQ_STRIPE_TAX", false),
		Currency:                strings.ToLower(r.str("NEXIQ_BILLING_CURRENCY", "usd")),
		TurnstileSiteKey:        r.str("NEXIQ_TURNSTILE_SITE_KEY", ""),
		TurnstileSecret:         r.secret("NEXIQ_TURNSTILE_SECRET"),
		TermsVersion:            r.str("NEXIQ_TERMS_VERSION", "2026-09-01"),
		SignupEnabled:           r.boolean("NEXIQ_SIGNUP_ENABLED", true),
	}
	if b := cfg.Billing; len(b.Currency) != 3 || strings.Trim(b.Currency, "abcdefghijklmnopqrstuvwxyz") != "" {
		r.fail("NEXIQ_BILLING_CURRENCY must be a three-letter currency code such as usd, not %q", b.Currency)
	}
	if b := cfg.Billing; b.StripeSecretKey != "" {
		if !strings.HasPrefix(b.StripeSecretKey, "sk_") && !strings.HasPrefix(b.StripeSecretKey, "rk_") {
			r.fail("NEXIQ_STRIPE_SECRET_KEY must be a Stripe secret (sk_…) or restricted (rk_…) key")
		}
		if b.StripeWebhookSecret == "" {
			r.fail("NEXIQ_STRIPE_WEBHOOK_SECRET is required with NEXIQ_STRIPE_SECRET_KEY: without it no subscription change arrives")
		}
		if env == Production && !strings.Contains(b.StripeSecretKey, "_live_") {
			r.fail("NEXIQ_STRIPE_SECRET_KEY must be a live key in production")
		}
		if env != Production && strings.Contains(b.StripeSecretKey, "_live_") {
			r.fail("NEXIQ_STRIPE_SECRET_KEY must be a test key outside production")
		}
		if !strings.HasPrefix(b.StripeAPIBase, "https://") && !dev {
			r.fail("NEXIQ_STRIPE_API_BASE must be https outside development")
		}
	}
	if b := &cfg.Billing; b.Provider == "" && b.StripeSecretKey != "" {
		b.Provider = "stripe"
	}
	switch b := cfg.Billing; b.Provider {
	case "", "stripe":
		if b.Provider == "stripe" && b.StripeSecretKey == "" {
			r.fail("NEXIQ_BILLING_PROVIDER=stripe needs NEXIQ_STRIPE_SECRET_KEY")
		}
	case "paymentslk":
		if !strings.HasPrefix(b.PaymentsLKSecretKey, "sk_test_") && !strings.HasPrefix(b.PaymentsLKSecretKey, "sk_live_") {
			r.fail("NEXIQ_PAYMENTSLK_SECRET_KEY must be a payments.lk secret key (sk_test_… or sk_live_…)")
		}
		if !strings.HasPrefix(b.PaymentsLKWebhookSecret, "whsec_") {
			r.fail("NEXIQ_PAYMENTSLK_WEBHOOK_SECRET (whsec_…) is required with payments.lk: without it no subscription change arrives")
		}
		if env == Production && !strings.HasPrefix(b.PaymentsLKSecretKey, "sk_live_") {
			r.fail("NEXIQ_PAYMENTSLK_SECRET_KEY must be a live key in production")
		}
		if env != Production && strings.HasPrefix(b.PaymentsLKSecretKey, "sk_live_") {
			r.fail("NEXIQ_PAYMENTSLK_SECRET_KEY must be a test key outside production")
		}
		if !strings.HasPrefix(b.PaymentsLKAPIBase, "https://") && !dev {
			r.fail("NEXIQ_PAYMENTSLK_API_BASE must be https outside development")
		}
		if b.Currency != "lkr" {
			r.fail("payments.lk bills in LKR only: set NEXIQ_BILLING_CURRENCY=lkr, not %q", b.Currency)
		}
	default:
		r.fail("NEXIQ_BILLING_PROVIDER must be stripe or paymentslk, not %q", b.Provider)
	}
	if s := cfg.Billing.AppScheme; s == "" || strings.Trim(strings.ToLower(s), "abcdefghijklmnopqrstuvwxyz0123456789+.-") != "" {
		r.fail("NEXIQ_MOBILE_APP_SCHEME must be a URL scheme such as nexiq, not %q", s)
	}
	if (cfg.Billing.TurnstileSecret == "") != (cfg.Billing.TurnstileSiteKey == "") {
		r.fail("set both NEXIQ_TURNSTILE_SITE_KEY and NEXIQ_TURNSTILE_SECRET, or neither")
	}
	if !dev && cfg.Billing.SignupEnabled && cfg.Billing.TurnstileSecret == "" {
		r.fail("NEXIQ_TURNSTILE_SECRET is required outside development while signup is on (NEXIQ_SIGNUP_ENABLED)")
	}
	contact := "mailto:security@nexiq.app"
	if cfg.BaseDomain != "" {
		contact = "mailto:security@" + cfg.BaseDomain
	}
	cfg.Security = Security{
		HSTSPreload: r.boolean("NEXIQ_HSTS_PRELOAD", false),
		Contact:     r.str("NEXIQ_SECURITY_CONTACT", contact),
		PolicyURL:   r.str("NEXIQ_SECURITY_POLICY_URL", ""),
	}
	if c := cfg.Security.Contact; !strings.HasPrefix(c, "mailto:") && !strings.HasPrefix(c, "https://") {
		r.fail("NEXIQ_SECURITY_CONTACT must be a mailto: or https:// URI, not %q", c)
	}
	if u := cfg.Security.PolicyURL; u != "" && !strings.HasPrefix(u, "https://") {
		r.fail("NEXIQ_SECURITY_POLICY_URL must be https://, not %q", u)
	}
	if dev && cfg.Security.HSTSPreload {
		r.fail("NEXIQ_HSTS_PRELOAD needs TLS in front: not in development")
	}
	cfg.Mobile = Mobile{
		MinIOS:          r.str("NEXIQ_MOBILE_MIN_IOS", ""),
		LatestIOS:       r.str("NEXIQ_MOBILE_LATEST_IOS", ""),
		IOSStoreURL:     r.str("NEXIQ_MOBILE_IOS_STORE_URL", ""),
		MinAndroid:      r.str("NEXIQ_MOBILE_MIN_ANDROID", ""),
		LatestAndroid:   r.str("NEXIQ_MOBILE_LATEST_ANDROID", ""),
		AndroidStoreURL: r.str("NEXIQ_MOBILE_ANDROID_STORE_URL", "https://play.google.com/store/apps/details?id=app.nexiq.mobile"),
	}
	for name, v := range map[string]string{
		"NEXIQ_MOBILE_MIN_IOS": cfg.Mobile.MinIOS, "NEXIQ_MOBILE_LATEST_IOS": cfg.Mobile.LatestIOS,
		"NEXIQ_MOBILE_MIN_ANDROID": cfg.Mobile.MinAndroid, "NEXIQ_MOBILE_LATEST_ANDROID": cfg.Mobile.LatestAndroid,
	} {
		if v != "" && !isAppVersion(v) {
			r.fail("%s must be a version such as 1.4.0, not %q", name, v)
		}
	}
	if cfg.DeviceEnroll != "tofu" && cfg.DeviceEnroll != "allowlist" {
		r.fail("NEXIQ_DEVICE_ENROLL must be tofu or allowlist, not %q", cfg.DeviceEnroll)
	}
	if cfg.SMTPURL == "" && dev {
		cfg.SMTPURL = "smtp://localhost:1025" // Mailpit (compose.yaml)
	}
	mailDomain := cfg.BaseDomain
	if mailDomain == "" {
		mailDomain = "nexiq.localhost"
	}
	cfg.MailFrom = r.str("NEXIQ_MAIL_FROM", "NEXIQ <no-reply@"+mailDomain+">")
	cfg.DataKey = r.key("NEXIQ_DATA_KEY", r.secret("NEXIQ_DATA_KEY"))
	for _, k := range strings.Split(r.secret("NEXIQ_DATA_KEY_PREVIOUS"), ",") {
		if k = strings.TrimSpace(k); k != "" {
			cfg.DataKeyPrevious = append(cfg.DataKeyPrevious, r.key("NEXIQ_DATA_KEY_PREVIOUS", k))
		}
	}
	if cfg.DataKey == nil && dev {
		sum := sha256.Sum256([]byte("nexiq-development-data-key; never use outside development"))
		cfg.DataKey, cfg.DevDataKey = sum[:], true
	}

	cfg.BLE.GrantKey = r.key("NEXIQ_BLE_GRANT_KEY", r.secret("NEXIQ_BLE_GRANT_KEY"))
	cfg.BLE.GrantKeyID = r.str("NEXIQ_BLE_GRANT_KEY_ID", "")
	switch {
	case cfg.BLE.GrantKey == nil && dev:
		sum := sha256.Sum256([]byte("nexiq-development-ble-grant-key; never use outside development"))
		cfg.BLE.GrantKey, cfg.BLE.DevGrantKey = sum[:], true
		cfg.BLE.GrantKeyID = "dev"
	case cfg.BLE.GrantKey != nil && cfg.BLE.GrantKeyID == "":
		r.fail("NEXIQ_BLE_GRANT_KEY_ID is required with NEXIQ_BLE_GRANT_KEY: screens trust keys by id")
	}
	if cfg.DatabaseURL == "" && getenv("NEXIQ_DATABASE_URL_FILE") == "" {
		r.fail("NEXIQ_DATABASE_URL (or NEXIQ_DATABASE_URL_FILE) is required, e.g. postgres://nexiq:nexiq@localhost:5433/nexiq?sslmode=disable")
	}
	if cfg.InstanceID == "" {
		r.fail("NEXIQ_INSTANCE_ID is required when the host name is unknown")
	}
	for _, a := range []struct{ name, addr string }{{"NEXIQ_HTTP_ADDR", cfg.HTTPAddr}, {"NEXIQ_ADMIN_ADDR", cfg.AdminAddr}} {
		if _, _, err := net.SplitHostPort(a.addr); err != nil {
			r.fail("%s: %v", a.name, err)
		}
	}
	if cfg.LogFormat != "json" && cfg.LogFormat != "text" {
		r.fail("NEXIQ_LOG_FORMAT must be json or text, not %q", cfg.LogFormat)
	}
	if cfg.AutoMigrate && !dev {
		r.fail("NEXIQ_AUTO_MIGRATE is for development only; run `nexiq-cloud migrate` before rolling out")
	}
	if !dev {
		for _, req := range []struct{ name, val string }{
			{"NEXIQ_BASE_DOMAIN", cfg.BaseDomain},
			{"NEXIQ_SMTP_URL", cfg.SMTPURL},
		} {
			if req.val == "" && getenv(req.name+"_FILE") == "" {
				r.fail("%s is required outside development", req.name)
			}
		}
		if cfg.DataKey == nil && getenv("NEXIQ_DATA_KEY_FILE") == "" {
			r.fail("NEXIQ_DATA_KEY is required outside development (32 random bytes, base64: openssl rand -base64 32)")
		}
	}
	if cfg.BaseDomain != "" && !validDomain(cfg.BaseDomain) {
		r.fail("NEXIQ_BASE_DOMAIN must be a domain name such as nexiq.app, not %q", cfg.BaseDomain)
	}
	if cfg.PublicScheme != "http" && cfg.PublicScheme != "https" {
		r.fail("NEXIQ_PUBLIC_SCHEME must be http or https, not %q", cfg.PublicScheme)
	}
	if cfg.PublicPort != "" {
		if n, err := strconv.Atoi(cfg.PublicPort); err != nil || n < 1 || n > 65535 {
			r.fail("NEXIQ_PUBLIC_PORT must be a port number, not %q", cfg.PublicPort)
		}
	}
	if cfg.ShutdownDelay+cfg.GatewayDrain >= cfg.ShutdownTimeout {
		r.fail("NEXIQ_SHUTDOWN_DELAY (%s) plus NEXIQ_GATEWAY_DRAIN (%s) must be less than NEXIQ_SHUTDOWN_TIMEOUT (%s)",
			cfg.ShutdownDelay, cfg.GatewayDrain, cfg.ShutdownTimeout)
	}
	if err := errors.Join(r.errs...); err != nil {
		return nil, err
	}
	return cfg, nil
}

type reader struct {
	getenv   func(string) string
	readFile func(string) ([]byte, error)
	errs     []error
}

func (r *reader) fail(format string, args ...any) {
	r.errs = append(r.errs, fmt.Errorf(format, args...))
}

func (r *reader) str(name, def string) string {
	if v := strings.TrimSpace(r.getenv(name)); v != "" {
		return v
	}
	return def
}

// secret reads name, or the file named by name_FILE.
func (r *reader) secret(name string) string {
	v, file := r.getenv(name), r.getenv(name+"_FILE")
	switch {
	case v != "" && file != "":
		r.fail("set %s or %s_FILE, not both", name, name)
		return ""
	case file != "":
		b, err := r.readFile(file)
		if err != nil {
			r.fail("%s_FILE: %w", name, err)
			return ""
		}
		return strings.TrimRight(string(b), "\r\n")
	default:
		return v
	}
}

func (r *reader) intIn(name string, def, lo, hi int) int {
	v := r.getenv(name)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		r.fail("%s must be a whole number from %d to %d, not %q", name, lo, hi, v)
		return def
	}
	return n
}

func (r *reader) boolean(name string, def bool) bool {
	v := r.getenv(name)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		r.fail("%s must be true or false, not %q", name, v)
		return def
	}
	return b
}

func (r *reader) duration(name string, def time.Duration) time.Duration {
	v := r.getenv(name)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		r.fail("%s must be a duration such as 30s, not %q", name, v)
		return def
	}
	return d
}

func (r *reader) level(name string, def slog.Level) slog.Level {
	v := r.getenv(name)
	if v == "" {
		return def
	}
	var l slog.Level
	if err := l.UnmarshalText([]byte(v)); err != nil {
		r.fail("%s must be debug, info, warn or error, not %q", name, v)
		return def
	}
	return l
}

// key decodes a 32-byte base64 key; empty gives nil.
func (r *reader) key(name, v string) []byte {
	if v == "" {
		return nil
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(v); err == nil {
			if len(b) != 32 {
				break
			}
			return b
		}
	}
	r.fail("%s must be 32 bytes, base64 encoded (openssl rand -base64 32)", name)
	return nil
}

// validDomain accepts a lowercase DNS name with at least two labels.
func validDomain(d string) bool {
	labels := strings.Split(d, ".")
	if len(labels) < 2 || len(d) > 253 {
		return false
	}
	for _, l := range labels {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, c := range l {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	return true
}

// prefixes parses a comma-separated list of CIDRs; a bare address is a /32
// (or /128).
func (r *reader) prefixes(name string) []netip.Prefix {
	var out []netip.Prefix
	for _, f := range strings.Split(r.getenv(name), ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if p, err := netip.ParsePrefix(f); err == nil {
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(f)
		if err != nil {
			r.fail("%s: %q is not an address or CIDR", name, f)
			continue
		}
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out
}

// isAppVersion reports whether v is a store version: 1 to 3 dot-separated
// numbers, like 1.4 or 1.4.0.
func isAppVersion(v string) bool {
	parts := strings.Split(v, ".")
	if len(parts) > 3 {
		return false
	}
	for _, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" || len(p) > 6 {
			return false
		}
	}
	return true
}
