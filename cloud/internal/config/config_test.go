package config

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func load(t *testing.T, env map[string]string, files map[string]string) (*Config, error) {
	t.Helper()
	return Load(
		func(k string) string { return env[k] },
		func(name string) ([]byte, error) {
			if b, ok := files[name]; ok {
				return []byte(b), nil
			}
			return nil, fs.ErrNotExist
		},
	)
}

const dbURL = "postgres://nexiq:nexiq@localhost:5433/nexiq"

func TestDefaults(t *testing.T) {
	cfg, err := load(t, map[string]string{"NEXIQ_DATABASE_URL": dbURL, "NEXIQ_INSTANCE_ID": "pod-1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env != Development || cfg.HTTPAddr != ":8787" || cfg.AdminAddr != ":9090" {
		t.Fatalf("defaults: %+v", cfg)
	}
	if cfg.LogFormat != "text" || cfg.LogLevel != slog.LevelInfo || cfg.ShutdownDelay != 0 {
		t.Fatalf("development defaults: %+v", cfg)
	}
	if cfg.DatabaseMaxConns != 20 || cfg.ShutdownTimeout != 30*time.Second || cfg.GatewayDrain != 20*time.Second {
		t.Fatalf("defaults: %+v", cfg)
	}
}

// 32 bytes of 0x01 and 0x02, base64.
const (
	keyA = "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE="
	keyB = "AgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgI="
)

func production() map[string]string {
	return map[string]string{
		"NEXIQ_ENV": "production", "NEXIQ_DATABASE_URL": dbURL, "NEXIQ_BASE_DOMAIN": "nexiq.app",
		"NEXIQ_SMTP_URL": "smtp://mail:587", "NEXIQ_DATA_KEY": keyA, "NEXIQ_S3_BUCKET": "nexiq-media",
		"NEXIQ_TURNSTILE_SECRET": "0x4AAAA", "NEXIQ_TURNSTILE_SITE_KEY": "0x4BBBB",
	}
}

func TestProductionDefaults(t *testing.T) {
	cfg, err := load(t, production(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LogFormat != "json" || cfg.ShutdownDelay != 5*time.Second || cfg.PublicScheme != "https" ||
		cfg.MailFrom != "NEXIQ <no-reply@nexiq.app>" || cfg.DevDataKey || len(cfg.DataKey) != 32 {
		t.Fatalf("production defaults: %+v", cfg)
	}
}

func TestProductionNeedsIdentitySettings(t *testing.T) {
	_, err := load(t, map[string]string{"NEXIQ_ENV": "production", "NEXIQ_DATABASE_URL": dbURL}, nil)
	for _, name := range []string{"NEXIQ_BASE_DOMAIN", "NEXIQ_SMTP_URL", "NEXIQ_DATA_KEY", "NEXIQ_S3_BUCKET"} {
		if err == nil || !strings.Contains(err.Error(), name+" is required") {
			t.Errorf("missing %s: %v", name, err)
		}
	}
}

func TestIdentitySettings(t *testing.T) {
	cfg, err := load(t, map[string]string{"NEXIQ_DATABASE_URL": dbURL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.DevDataKey || len(cfg.DataKey) != 32 || cfg.SMTPURL != "smtp://localhost:1025" ||
		cfg.PublicScheme != "http" || cfg.BaseDomain != "" {
		t.Fatalf("development identity defaults: %+v", cfg)
	}

	env := production()
	env["NEXIQ_BASE_DOMAIN"] = "Nexiq-Staging.App."
	env["NEXIQ_DATA_KEY_PREVIOUS"] = keyB
	env["NEXIQ_PUBLIC_PORT"] = "8443"
	cfg, err = load(t, env, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseDomain != "nexiq-staging.app" || len(cfg.DataKeyPrevious) != 1 || cfg.DataKeyPrevious[0][0] != 2 || cfg.PublicPort != "8443" {
		t.Fatalf("identity settings: %+v", cfg)
	}

	for name, bad := range map[string]map[string]string{
		"domain":  {"NEXIQ_BASE_DOMAIN": "https://nexiq.app"},
		"key":     {"NEXIQ_DATA_KEY": "c2hvcnQ="},
		"scheme":  {"NEXIQ_PUBLIC_SCHEME": "ftp"},
		"port":    {"NEXIQ_PUBLIC_PORT": "99999"},
		"one-lbl": {"NEXIQ_BASE_DOMAIN": "localhost"},
	} {
		env := production()
		for k, v := range bad {
			env[k] = v
		}
		if _, err := load(t, env, nil); err == nil {
			t.Errorf("%s: accepted %v", name, bad)
		}
	}
}

func TestSecretFromFile(t *testing.T) {
	cfg, err := load(t,
		map[string]string{"NEXIQ_DATABASE_URL_FILE": "/run/secrets/db"},
		map[string]string{"/run/secrets/db": dbURL + "\n"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL != dbURL {
		t.Fatalf("DatabaseURL = %q", cfg.DatabaseURL)
	}
}

func TestSecretFromBothPlacesIsRefused(t *testing.T) {
	_, err := load(t,
		map[string]string{"NEXIQ_DATABASE_URL": dbURL, "NEXIQ_DATABASE_URL_FILE": "/run/secrets/db"},
		map[string]string{"/run/secrets/db": dbURL})
	if err == nil || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("err = %v", err)
	}
}

func TestMissingSecretFile(t *testing.T) {
	_, err := load(t, map[string]string{"NEXIQ_DATABASE_URL_FILE": "/nope"}, nil)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v", err)
	}
}

func TestLegacyAPIAddr(t *testing.T) {
	cfg, err := load(t, map[string]string{"NEXIQ_DATABASE_URL": dbURL, "NEXIQ_API_ADDR": ":9999"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":9999" {
		t.Fatalf("HTTPAddr = %q", cfg.HTTPAddr)
	}
}

func TestTrustedProxies(t *testing.T) {
	cfg, err := load(t, map[string]string{
		"NEXIQ_DATABASE_URL":    dbURL,
		"NEXIQ_TRUSTED_PROXIES": "10.0.0.0/8, 192.168.1.7 ,fd00::/8",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("192.168.1.7/32"),
		netip.MustParsePrefix("fd00::/8"),
	}
	if len(cfg.TrustedProxies) != len(want) {
		t.Fatalf("TrustedProxies = %v", cfg.TrustedProxies)
	}
	for i := range want {
		if cfg.TrustedProxies[i] != want[i] {
			t.Fatalf("TrustedProxies[%d] = %v, want %v", i, cfg.TrustedProxies[i], want[i])
		}
	}
}

func TestAutoMigrateIsDevelopmentOnly(t *testing.T) {
	_, err := load(t, map[string]string{
		"NEXIQ_ENV": "production", "NEXIQ_DATABASE_URL": dbURL, "NEXIQ_AUTO_MIGRATE": "true",
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "development only") {
		t.Fatalf("err = %v", err)
	}
}

func TestEveryProblemIsReported(t *testing.T) {
	_, err := load(t, map[string]string{
		"NEXIQ_ENV":                "prod",
		"NEXIQ_LOG_LEVEL":          "loud",
		"NEXIQ_DATABASE_MAX_CONNS": "0",
		"NEXIQ_TRUSTED_PROXIES":    "not-an-ip",
		"NEXIQ_HTTP_ADDR":          "8787",
		"NEXIQ_GATEWAY_DRAIN":      "1m",
	}, nil)
	if err == nil {
		t.Fatal("bad configuration accepted")
	}
	for _, want := range []string{
		"NEXIQ_ENV", "NEXIQ_LOG_LEVEL", "NEXIQ_DATABASE_MAX_CONNS", "NEXIQ_TRUSTED_PROXIES",
		"NEXIQ_HTTP_ADDR", "NEXIQ_GATEWAY_DRAIN", "NEXIQ_DATABASE_URL",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s:\n%v", want, err)
		}
	}
}

func TestS3DevelopmentDefaultsAreCompose(t *testing.T) {
	cfg, err := load(t, map[string]string{"NEXIQ_DATABASE_URL": dbURL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := S3{
		Endpoint: "http://localhost:9000", PublicEndpoint: "http://localhost:9000", Region: "us-east-1",
		Bucket: "nexiq-dev", AccessKey: "nexiq-dev", SecretKey: "nexiq-dev-secret", PathStyle: true,
	}
	if cfg.S3 != want {
		t.Fatalf("S3 = %+v", cfg.S3)
	}
}

func TestS3InProduction(t *testing.T) {
	env := production()
	env["NEXIQ_S3_ENDPOINT"] = "http://rustfs.storage:9000"
	env["NEXIQ_S3_PUBLIC_ENDPOINT"] = "https://content.nexiq-media.net"
	cfg, err := load(t, env, nil)
	if err != nil {
		t.Fatal(err)
	}
	// No keys: the workload's own identity. Virtual-host addressing.
	if cfg.S3.AccessKey != "" || cfg.S3.PathStyle || cfg.S3.PublicEndpoint != "https://content.nexiq-media.net" {
		t.Fatalf("S3 = %+v", cfg.S3)
	}
	env["NEXIQ_S3_PUBLIC_ENDPOINT"] = "http://content.nexiq-media.net"
	if _, err := load(t, env, nil); err == nil || !strings.Contains(err.Error(), "NEXIQ_S3_PUBLIC_ENDPOINT must be an https") {
		t.Fatalf("plain-http public endpoint: %v", err)
	}
}

func TestBillingSettings(t *testing.T) {
	cfg, err := load(t, map[string]string{"NEXIQ_DATABASE_URL": dbURL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b := cfg.Billing; b.StripeSecretKey != "" || b.Currency != "usd" || !b.SignupEnabled ||
		b.StripeAPIBase != "https://api.stripe.com" || b.TermsVersion == "" {
		t.Fatalf("defaults: %+v", b)
	}

	env := production()
	env["NEXIQ_STRIPE_SECRET_KEY_FILE"] = "/run/secrets/stripe"
	env["NEXIQ_STRIPE_WEBHOOK_SECRET"] = "whsec_x"
	env["NEXIQ_BILLING_CURRENCY"] = "EUR"
	cfg, err = load(t, env, map[string]string{"/run/secrets/stripe": "sk_live_abc\n"})
	if err != nil {
		t.Fatal(err)
	}
	if b := cfg.Billing; b.StripeSecretKey != "sk_live_abc" || b.Currency != "eur" {
		t.Fatalf("production: %+v", b)
	}

	for name, change := range map[string]map[string]string{
		"test key in production":      {"NEXIQ_STRIPE_SECRET_KEY": "sk_test_abc", "NEXIQ_STRIPE_WEBHOOK_SECRET": "whsec_x"},
		"no webhook secret":           {"NEXIQ_STRIPE_SECRET_KEY": "sk_live_abc"},
		"not a key":                   {"NEXIQ_STRIPE_SECRET_KEY": "pk_live_abc", "NEXIQ_STRIPE_WEBHOOK_SECRET": "whsec_x"},
		"signup without a captcha":    {"NEXIQ_TURNSTILE_SECRET": "", "NEXIQ_TURNSTILE_SITE_KEY": ""},
		"a secret without a site key": {"NEXIQ_TURNSTILE_SITE_KEY": ""},
		"odd currency":                {"NEXIQ_BILLING_CURRENCY": "dollars"},
	} {
		env := production()
		for k, v := range change {
			env[k] = v
		}
		if _, err := load(t, env, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Signup can be switched off, and then needs no captcha.
	env = production()
	env["NEXIQ_TURNSTILE_SECRET"], env["NEXIQ_TURNSTILE_SITE_KEY"] = "", ""
	env["NEXIQ_SIGNUP_ENABLED"] = "false"
	if _, err := load(t, env, nil); err != nil {
		t.Fatalf("signup off: %v", err)
	}
	// Staging refuses a live key.
	env = production()
	env["NEXIQ_ENV"] = "staging"
	env["NEXIQ_STRIPE_SECRET_KEY"] = "rk_live_abc"
	env["NEXIQ_STRIPE_WEBHOOK_SECRET"] = "whsec_x"
	if _, err := load(t, env, nil); err == nil {
		t.Fatal("staging accepted a live key")
	}
}

func TestPaymentsLK(t *testing.T) {
	env := production()
	env["NEXIQ_BILLING_PROVIDER"] = "paymentslk"
	env["NEXIQ_PAYMENTSLK_SECRET_KEY_FILE"] = "/run/secrets/paymentslk"
	env["NEXIQ_PAYMENTSLK_WEBHOOK_SECRET"] = "whsec_lk"
	env["NEXIQ_BILLING_CURRENCY"] = "lkr"
	cfg, err := load(t, env, map[string]string{"/run/secrets/paymentslk": "sk_live_lk\n"})
	if err != nil {
		t.Fatal(err)
	}
	if b := cfg.Billing; b.Provider != "paymentslk" || b.PaymentsLKSecretKey != "sk_live_lk" || b.PaymentsLKWebhookSecret != "whsec_lk" ||
		b.PaymentsLKAPIBase != "https://api.payments.lk" || b.AppScheme != "nexiq" {
		t.Fatalf("payments.lk: %+v", b)
	}
	// Stripe still works as before, chosen by its key alone.
	env = production()
	env["NEXIQ_STRIPE_SECRET_KEY"] = "sk_live_abc"
	env["NEXIQ_STRIPE_WEBHOOK_SECRET"] = "whsec_x"
	if cfg, err := load(t, env, nil); err != nil || cfg.Billing.Provider != "stripe" {
		t.Fatalf("stripe by its key: %+v %v", cfg.Billing.Provider, err)
	}

	for name, change := range map[string]map[string]string{
		"a test key in production": {"NEXIQ_PAYMENTSLK_SECRET_KEY": "sk_test_lk"},
		"no webhook secret":        {"NEXIQ_PAYMENTSLK_WEBHOOK_SECRET": ""},
		"not a key":                {"NEXIQ_PAYMENTSLK_SECRET_KEY": "pk_live_lk"},
		"not in rupees":            {"NEXIQ_BILLING_CURRENCY": "usd"},
		"an unknown provider":      {"NEXIQ_BILLING_PROVIDER": "paypal"},
		"plain http":               {"NEXIQ_PAYMENTSLK_API_BASE": "http://api.payments.lk"},
		"an odd app scheme":        {"NEXIQ_MOBILE_APP_SCHEME": "nexiq://"},
	} {
		env := production()
		env["NEXIQ_BILLING_PROVIDER"] = "paymentslk"
		env["NEXIQ_PAYMENTSLK_SECRET_KEY"] = "sk_live_lk"
		env["NEXIQ_PAYMENTSLK_WEBHOOK_SECRET"] = "whsec_lk"
		env["NEXIQ_BILLING_CURRENCY"] = "lkr"
		for k, v := range change {
			env[k] = v
		}
		if _, err := load(t, env, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	env = production()
	env["NEXIQ_ENV"] = "staging"
	env["NEXIQ_BILLING_PROVIDER"] = "paymentslk"
	env["NEXIQ_PAYMENTSLK_SECRET_KEY"] = "sk_live_lk"
	env["NEXIQ_PAYMENTSLK_WEBHOOK_SECRET"] = "whsec_lk"
	env["NEXIQ_BILLING_CURRENCY"] = "lkr"
	if _, err := load(t, env, nil); err == nil {
		t.Fatal("staging accepted a live payments.lk key")
	}
}

func TestMobileVersions(t *testing.T) {
	env := production()
	env["NEXIQ_MOBILE_MIN_IOS"] = "1.2"
	env["NEXIQ_MOBILE_LATEST_ANDROID"] = "1.4.0"
	cfg, err := load(t, env, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m := cfg.Mobile; m.MinIOS != "1.2" || m.LatestAndroid != "1.4.0" || m.MinAndroid != "" ||
		!strings.Contains(m.AndroidStoreURL, "app.nexiq.mobile") {
		t.Fatalf("mobile: %+v", m)
	}
	for _, bad := range []string{"v1.2", "1.2.3.4", "1..2", "latest"} {
		env := production()
		env["NEXIQ_MOBILE_MIN_ANDROID"] = bad
		if _, err := load(t, env, nil); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSecuritySettings(t *testing.T) {
	env := production()
	cfg, err := load(t, env, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s := cfg.Security; s.HSTSPreload || !strings.HasPrefix(s.Contact, "mailto:security@") || s.PolicyURL != "" {
		t.Fatalf("defaults: %+v", s)
	}
	env["NEXIQ_HSTS_PRELOAD"] = "true"
	env["NEXIQ_SECURITY_CONTACT"] = "https://nexiq.app/report"
	if cfg, err = load(t, env, nil); err != nil || !cfg.Security.HSTSPreload {
		t.Fatalf("preload: %+v %v", cfg.Security, err)
	}
	for name, change := range map[string]map[string]string{
		"a bare address": {"NEXIQ_SECURITY_CONTACT": "security@nexiq.app"},
		"a plain policy": {"NEXIQ_SECURITY_POLICY_URL": "http://nexiq.app/security"},
	} {
		env := production()
		for k, v := range change {
			env[k] = v
		}
		if _, err := load(t, env, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := load(t, map[string]string{"NEXIQ_DATABASE_URL": dbURL, "NEXIQ_HSTS_PRELOAD": "true"}, nil); err == nil {
		t.Error("preload accepted in development")
	}
}

func TestBLEGrantKey(t *testing.T) {
	cfg, err := load(t, map[string]string{"NEXIQ_DATABASE_URL": dbURL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.BLE.DevGrantKey || len(cfg.BLE.GrantKey) != 32 || cfg.BLE.GrantKeyID != "dev" {
		t.Fatalf("development: %+v", cfg.BLE)
	}
	env := production()
	if cfg, err = load(t, env, nil); err != nil || cfg.BLE.GrantKey != nil {
		t.Fatalf("production without a key: %+v %v", cfg.BLE, err)
	}
	env["NEXIQ_BLE_GRANT_KEY"] = "c2VlZCBmb3IgdGhlIGJsZSBncmFudCBrZXkgdGVzdHM="
	if _, err := load(t, env, nil); err == nil {
		t.Fatal("a key without an id")
	}
	env["NEXIQ_BLE_GRANT_KEY_ID"] = "prod-2026"
	if cfg, err = load(t, env, nil); err != nil || cfg.BLE.GrantKeyID != "prod-2026" || cfg.BLE.DevGrantKey {
		t.Fatalf("production: %+v %v", cfg.BLE, err)
	}
}
