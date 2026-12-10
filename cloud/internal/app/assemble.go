package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/nexiq/signage/cloud/internal/blegrant"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/billing/paymentslk"
	"github.com/nexiq/signage/cloud/internal/captcha"
	"github.com/nexiq/signage/cloud/internal/config"
	"github.com/nexiq/signage/cloud/internal/devicebus"
	"github.com/nexiq/signage/cloud/internal/devicegw"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/jobs"
	"github.com/nexiq/signage/cloud/internal/mail"
	"github.com/nexiq/signage/cloud/internal/media"
	"github.com/nexiq/signage/cloud/internal/obs"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
	"github.com/nexiq/signage/cloud/internal/web"
)

// assemble builds the components of the requested roles.
func assemble(_ context.Context, cfg *config.Config, log *slog.Logger, reg prometheus.Registerer,
	health *obs.Health, pool, tenant *pgxpool.Pool, roles []Role,
) (*parts, error) {
	p := &parts{}
	pg := store.New(pool, tenant)
	bus := devicebus.New(pool, log)
	hosts := tenancy.Resolver{Base: cfg.BaseDomain, Scheme: cfg.PublicScheme, Port: cfg.PublicPort}
	// config requires a bucket outside development and names one in it; a
	// Config built without one (tests) runs without media storage.
	var objects *storage.Store
	if cfg.S3.Bucket != "" {
		var err error
		if objects, err = storage.New(storage.Config(cfg.S3)); err != nil {
			return nil, fmt.Errorf("media bucket: %w", err)
		}
	}
	if objects != nil && cfg.Env == config.Development {
		// compose.yaml's S3 server starts empty. Elsewhere the bucket, its
		// CORS and lifecycle rules are infrastructure (deploy/README.md).
		p.start = append(p.start, func(ctx context.Context) error {
			if err := objects.EnsureBucket(ctx, []string{"*"}); err != nil {
				log.Warn("media bucket not ready; uploads fail until the S3 server is up (task dev)", "err", err)
			}
			return nil
		})
	}
	mux := http.NewServeMux()
	routes := 0
	handle := func(pattern string, h http.Handler) {
		routes++
		mux.Handle(pattern, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			httpx.SetRoute(r.Context(), pattern)
			h.ServeHTTP(w, r)
		}))
	}

	if has(roles, RoleGateway) || has(roles, RoleAPI) {
		// On every host these processes answer for; it lasts until well
		// after the next deploy.
		handle("/.well-known/security.txt", httpx.SecurityTxt(cfg.Security.Contact, cfg.Security.PolicyURL,
			time.Now().AddDate(0, 6, 0)))
	}

	var box *auth.SecretBox
	if has(roles, RoleGateway) || has(roles, RoleAPI) {
		var err error
		if box, err = auth.NewSecretBox(cfg.DataKey, cfg.DataKeyPrevious...); err != nil {
			return nil, fmt.Errorf("data key: %w", err)
		}
		if cfg.DevDataKey {
			log.Warn("using the fixed development data key; set NEXIQ_DATA_KEY outside development")
		}
	}
	var payments billing.Provider
	webhookSecret := ""
	switch b := cfg.Billing; b.Provider {
	case billing.Stripe:
		payments, webhookSecret = billing.NewClient(b.StripeSecretKey, b.StripeAPIBase), b.StripeWebhookSecret
	case billing.PaymentsLK:
		payments, webhookSecret = paymentslk.New(b.PaymentsLKSecretKey, b.PaymentsLKAPIBase), b.PaymentsLKWebhookSecret
	}
	var claimQueue *jobs.Queue
	if has(roles, RoleGateway) || has(roles, RoleAPI) {
		var err error
		if claimQueue, err = jobs.NewQueue(pool); err != nil {
			return nil, err
		}
	}
	if has(roles, RoleGateway) {
		hub := devicegw.New(devicegw.Options{
			Store: pg, Bus: bus, Instance: cfg.InstanceID, Log: log, Metrics: reg,
			Tokens: devicegw.NewAccessTokens(box), Enroll: cfg.DeviceEnroll, Objects: objects, Box: box,
			ClaimURL: func(token string) string { return hosts.URL("app", "/claim?c="+token) },
			Claimed: func(ctx context.Context, orgID string) {
				if err := claimQueue.SyncBilling(ctx, orgID); err != nil {
					log.WarnContext(ctx, "schedule billing sync", "org_id", orgID, "err", err)
				}
			},
		})
		p.start = append(p.start, hub.Start)
		p.run = append(p.run, hub.Run)
		health.Add("device_bus", hub.Ready)
		handle("/v1/connect", hub)
		handle("/v1/device/manifest", http.HandlerFunc(hub.ServeManifest))
		handle("/v1/device/assets/{sha256}", http.HandlerFunc(hub.ServeAsset))
		handle("/v1/device/recovery/offer", http.HandlerFunc(hub.ServeRecoveryOffer))
		handle("/v1/rescue/{compatible}/{channel}/offer", http.HandlerFunc(hub.ServePublicRescue))
		handle("/v1/rescue/releases/{release}/bundle", http.HandlerFunc(hub.ServePublicRescueBundle))
		handle("/v1/device/ota/{offer}/bundle", http.HandlerFunc(hub.ServeBundle))
		p.drain = append(p.drain, func(ctx context.Context) { hub.Drain(ctx, cfg.GatewayDrain) })
	}
	var bleGrants *blegrant.Signer
	if cfg.BLE.GrantKey != nil {
		var err error
		if bleGrants, err = blegrant.NewSigner(cfg.BLE.GrantKeyID, cfg.BLE.GrantKey); err != nil {
			return nil, err
		}
		if cfg.BLE.DevGrantKey {
			log.Warn("using the fixed development BLE grant key; set NEXIQ_BLE_GRANT_KEY outside development",
				"public_key", bleGrants.PublicKey())
		}
	}
	if has(roles, RoleAPI) {
		queue := claimQueue
		b := cfg.Billing
		var check api.Captcha
		if b.TurnstileSecret != "" {
			check = captcha.NewTurnstile(b.TurnstileSecret)
		}
		handle("/v1/", api.New(api.Deps{
			Store: pg, Link: bus, Log: log, Hosts: hosts, Box: box, Mail: queue, Media: queue, Objects: objects,
			Payments: payments, BillingJobs: queue, OTA: queue,
			Billing: api.BillingConfig{
				Currency: b.Currency, Tax: b.StripeTax, WebhookSecret: webhookSecret, AppScheme: b.AppScheme,
				TermsVersion: b.TermsVersion, SignupClosed: !b.SignupEnabled, Captcha: check,
			},
			BLEGrants: bleGrants,
			Meta: api.MetaConfig{
				IOS:     api.MobileRelease{Minimum: cfg.Mobile.MinIOS, Latest: cfg.Mobile.LatestIOS, StoreURL: cfg.Mobile.IOSStoreURL},
				Android: api.MobileRelease{Minimum: cfg.Mobile.MinAndroid, Latest: cfg.Mobile.LatestAndroid, StoreURL: cfg.Mobile.AndroidStoreURL},
			},
		}))
		// Everything else is the admin web app, on the API's own origin.
		site := web.Options{Hosts: hosts, Orgs: pg, Log: log}
		if b.SignupEnabled {
			site.Signup = &web.Signup{TurnstileSiteKey: b.TurnstileSiteKey, TermsVersion: b.TermsVersion}
		}
		if objects != nil {
			site.ContentOrigin = objects.Origin()
		}
		handle("/", web.Handler(site))
	}
	if has(roles, RoleWorker) {
		sender, err := mail.NewSMTP(cfg.SMTPURL, cfg.MailFrom)
		if err != nil {
			return nil, err
		}
		w, err := jobs.NewWorker(pool, jobs.WorkerDeps{
			Store: pg, Bus: bus, Mail: sender, Billing: payments, Objects: objects, Log: log,
		})
		if err != nil {
			return nil, err
		}
		p.start = append(p.start, w.Start)
		p.stop = append(p.stop, func(ctx context.Context) {
			if err := w.Stop(ctx); err != nil {
				log.Warn("stop worker", "err", err)
			}
		})
	}
	if has(roles, RoleMedia) {
		if objects == nil {
			return nil, fmt.Errorf("the media worker needs a bucket (NEXIQ_S3_BUCKET)")
		}
		tool, err := media.New(cfg.Media.WorkDir)
		if err != nil {
			return nil, err
		}
		notify := api.NewPusher(pg, bus)
		m := &jobs.Media{
			Store: pg, Objects: objects, Tool: tool, Log: log,
			Fetch: media.NewFetcher(jobs.MaxMediaBytes, cfg.Media.ImportPrivate),
			Ready: func(ctx context.Context, orgID string) { notify.PushOrg(ctx, orgID) },
		}
		if cfg.Media.ClamAVAddr != "" {
			m.Scan = &media.Scanner{Addr: cfg.Media.ClamAVAddr}
		}
		w, err := jobs.NewMediaWorker(pool, m, cfg.Media.Concurrency)
		if err != nil {
			return nil, err
		}
		p.start = append(p.start, w.Start)
		p.stop = append(p.stop, func(ctx context.Context) {
			if err := w.Stop(ctx); err != nil {
				log.Warn("stop media worker", "err", err)
			}
		})
	}
	if routes > 0 {
		p.handler = mux
	}
	return p, nil
}
