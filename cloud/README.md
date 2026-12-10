# Cloud control plane

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

The multi-tenant NEXIQ control plane: a Go service backed by PostgreSQL. It
serves the admin and mobile APIs and the device WebSocket gateway.

## Run

From the repo root:

```bash
task dev:deps     # Postgres on 127.0.0.1:5433 (plus S3, Mailpit, stripe-mock)
task dev:seed     # platform admin + demo org "acme"
task dev:cloud    # API, gateway and worker on :8787; probes and metrics on :9090
```

Or directly:

```bash
export NEXIQ_DATABASE_URL=postgres://nexiq:nexiq@localhost:5433/nexiq?sslmode=disable
go run ./cmd/nexiq-cloud migrate
printf 'nexiq-dev-password\n' | go run ./cmd/nexiqctl create-platform-admin -email boss@nexiq.test
go run ./cmd/nexiq-cloud all
```

`nexiq-cloud` is one binary with one command per role. Production runs `api`,
`gateway` and `worker` as separate Deployments of the same image, so an API
rollout never drops device connections. `migrate` runs once per release,
before the rollout; the other commands wait, not-ready, until the schema is
current and never migrate by themselves (except with `NEXIQ_AUTO_MIGRATE` in
development).

| Command | Does |
|---------|------|
| `api` | HTTP API and the admin web app |
| `gateway` | Device websockets (`/v1/connect`) |
| `worker` | Background jobs |
| `all` | All three in one process |
| `migrate` | Apply migrations (safe to run concurrently) and exit |
| `openapi` | Print the API's OpenAPI document |
| `check URL` | GET the URL, exit 0 on a 2xx — the probe for health checks and `helm test` (the image has no curl) |
| `version` | Print the release |

The process sizes itself from its container: the Go runtime follows the CPU
limit (`GOMAXPROCS`), and `GOMEMLIMIT` is set to 90% of the cgroup memory
limit unless you set it yourself. Password-hashing concurrency derives from
that limit.

Deployment is the Helm chart in `deploy/charts/nexiq`; see
[deploy/README.md](../deploy/README.md).

## Configuration

| Variable | Default | Meaning |
|----------|---------|---------|
| `NEXIQ_ENV` | `development` | `development`, `staging` or `production` |
| `NEXIQ_DATABASE_URL` | required | Postgres connection string (or `NEXIQ_DATABASE_URL_FILE`) |
| `NEXIQ_DATABASE_MAX_CONNS` | `20` | Pool size per process |
| `NEXIQ_HTTP_ADDR` | `:8787` | Public listener |
| `NEXIQ_ADMIN_ADDR` | `:9090` | `/livez`, `/readyz`, `/metrics`, `/debug/pprof` — keep internal |
| `NEXIQ_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `NEXIQ_LOG_FORMAT` | `text` in development, else `json` | |
| `NEXIQ_TRUSTED_PROXIES` | none | CIDRs whose `X-Forwarded-For` is believed |
| `NEXIQ_SHUTDOWN_DELAY` | `0s` in development, else `5s` | Not-ready before listeners close |
| `NEXIQ_SHUTDOWN_TIMEOUT` | `30s` | Bound on graceful shutdown |
| `NEXIQ_GATEWAY_DRAIN` | `20s` | Window over which devices are asked to reconnect elsewhere |
| `NEXIQ_DEVICE_ENROLL` | `tofu` | `tofu`: a device's key is enrolled the first time it connects. `allowlist`: only units registered in inventory by their key may connect |
| `NEXIQ_ARGON2_CONCURRENCY` | from the memory limit | Concurrent password hashes |
| `NEXIQ_INSTANCE_ID` | host name | This process in logs and device presence |
| `NEXIQ_AUTO_MIGRATE` | `false` | Migrate at startup (development only) |
| `NEXIQ_BASE_DOMAIN` | required outside development | Splits hosts: `admin.` (platform console), `app.` and the bare domain (sign-in, org picker), `api.` (bearer tokens), `devices.`, and `<slug>.` per organization. IP addresses and `localhost` are API hosts too. Empty: every host is the API host |
| `NEXIQ_PUBLIC_SCHEME` | `http` in development, else `https` | Scheme of links in emails and redirects |
| `NEXIQ_PUBLIC_PORT` | none | Port of those links (`5173` for the Vite dev server) |
| `NEXIQ_DATA_KEY` | required outside development | 32 bytes, base64 (`openssl rand -base64 32`); seals MFA secrets |
| `NEXIQ_DATA_KEY_PREVIOUS` | none | Comma-separated older keys, still accepted for opening while secrets are re-sealed |
| `NEXIQ_SMTP_URL` | `smtp://localhost:1025` in development, else required | `smtp://[user:password@]host:port[?tls=starttls\|tls\|none]`; without `tls`, port 465 is implicit TLS, Mailpit (1025, localhost) plain, anything else STARTTLS. The worker sends the mail |
| `NEXIQ_MAIL_FROM` | `NEXIQ <no-reply@<base domain>>` | Sender of every email |
| `NEXIQ_STRIPE_SECRET_KEY` | none | Stripe secret (`sk_…`) or restricted (`rk_…`) key; without it checkout and the portal are off. Live keys only in production, test keys only elsewhere |
| `NEXIQ_STRIPE_WEBHOOK_SECRET` | required with the key | The webhook endpoint's signing secret (`whsec_…`) |
| `NEXIQ_STRIPE_API_BASE` | `https://api.stripe.com` | Or stripe-mock (`http://localhost:12111`) in development |
| `NEXIQ_STRIPE_TAX` | `false` | Stripe Tax and tax-id collection in checkout |
| `NEXIQ_BILLING_CURRENCY` | `usd` | The installation's billing currency |
| `NEXIQ_SIGNUP_ENABLED` | `true` | Self-serve signup on `app.` |
| `NEXIQ_TURNSTILE_SITE_KEY`, `NEXIQ_TURNSTILE_SECRET` | none; required outside development while signup is on | Cloudflare Turnstile for signup; set both or neither |
| `NEXIQ_TERMS_VERSION` | `2026-09-01` | The terms version signup records as accepted |

Any secret can be given as a file with the `_FILE` suffix. Traces are exported
over OTLP/HTTP when the standard `OTEL_EXPORTER_OTLP_ENDPOINT` is set.

## Accounts and tenancy

Accounts are global; `memberships` give them a role in organizations (owner,
admin, publisher, editor, viewer). Platform staff (`platform_admin`,
`platform_support`) belong to no organization and sign in only at `admin.`;
they enter an organization through a time-boxed, audited support session.
Browsers get a host-only `__Host-nexiq_session` cookie bound to the host they
signed in on, and every state-changing request needs
`X-Requested-With: nexiq` (the CSRF check). The mobile app gets a bearer
token: first for the account, then one bound to the organization it picks.
Owners, staff and members of organizations that require it use TOTP as a
second factor. Every operation has an entry in `internal/authz`'s policy
table; `internal/api/authz_matrix_test.go` checks each against every role.

`nexiqctl`:

| Command | Does |
|---------|------|
| `create-platform-admin -email E [-name N]` | The first staff account; password on stdin (12+ characters). An authenticator is set up at first sign-in |
| `seed-demo` | Development only: the `acme` organization with one account per role (see apps/admin/README.md) |

## Data

Migrations live in `internal/db/migrations` (goose, forward-only).

**Tenant isolation.** Each organization's rows are kept apart by the schema, not only by handlers
([ADR 0003](../docs/adr/0003-tenant-isolation.md), [ADR 0011](../docs/adr/0011-rls-by-settings.md)):

- **Composite foreign keys.** References between an organization's tables are composite
  `(org_id, x_id)` keys, so a cross-tenant reference can't be stored.
- **Forced row-level security** on every table with an `org_id`:
  - Tenant code runs in a transaction that sets `app.org_id`.
  - The platform pool connects with `app.scope=platform`.
  - With neither setting, every org table reads empty.
- **Never a superuser.** The cloud refuses to start as a superuser or a `BYPASSRLS` login outside
  development, because either would skip the policies. Connect as an ordinary login that owns the
  schema. Compose, CI and the chart's test database create one called `nexiq`.

**Content** has typed tables: playlists, media, folders, layouts, widgets, schedules, groups,
approvals, walls and mesh servers. Queries for them are written in `sql/queries/*.sql`, and
[sqlc](https://sqlc.dev) generates Go from them into `internal/store/contentdb`:

```bash
task gen:sqlc      # after changing a query or a migration; CI fails on drift
```

## Test

```bash
export NEXIQ_TEST_DATABASE_URL=postgres://nexiq:nexiq@localhost:5433/nexiq?sslmode=disable
go test -race ./...
```

Each test gets its own database, cloned from a template that is migrated once
per schema version.

## Container

Build from the repository root — the image embeds the admin web app:

```bash
docker build -f cloud/Dockerfile --build-arg VERSION=v1.2.3 -t nexiq-cloud .
docker run --rm -p 8787:8787 -e NEXIQ_DATABASE_URL=… -e NEXIQ_AUTO_MIGRATE=true nexiq-cloud
```

The image is distroless and runs as a non-root user; it also contains
`nexiqctl` for bootstrap tasks. Without a container, `go build` still works:
the admin is then not bundled, and `/` says so.

## Endpoints

The contract is `../protocol/cloud-openapi.yaml`, generated from
`internal/api`: change the Go types and operations, then regenerate it —

```bash
go test ./internal/api -run TestCommittedSpecMatchesTheCode -update
(cd ../apps/admin && npm run gen:api)   # both apps' generated clients
```

The running service also serves it at `/v1/openapi.json` and `/v1/openapi.yaml`.
Every error is an RFC 9457 problem (`application/problem+json`) with a stable
`code` and the `request_id` to quote when reporting it.

### Changing content safely

- **Versions.** Every content resource has a `version`, and a `GET` returns it as the `ETag`.
  - Send it back as `If-Match` on `PATCH`, `DELETE` and publish.
  - If someone changed the resource since, the change fails with **412 `version_conflict`**, rather
    than overwriting theirs. Reload, then reapply.
- **Idempotency.** A signed-in `POST` may carry an `Idempotency-Key` (1–255 visible ASCII
  characters, such as a UUID).
  - A retry with the same key and body gets the first answer again, marked `Idempotent-Replayed: true`.
  - The same key with a different body fails with 422 `idempotency_key_reused`.
  - A retry while the first request is still running gets 409 `idempotency_key_in_use`.
  - Keys last 24 hours.
- **Publishing.** Screens show only what was published:
  - Playlists and layouts are drafts until a publisher publishes them. Saved edits to published ones
    appear as `has_unpublished_changes`.
  - An editor asks for approval instead. Approving publishes exactly the version asked for, and fails
    with 409 `changed_since_request` if it has changed since.
- **Deletes.** Deleting something that is still in use (shown on screens, or in a playlist or layout)
  fails with 409 `in_use`, with the detail saying where.
- **Labs features.** Video walls and mesh are off on every plan. Platform staff turn them on per
  organization. Until then their operations answer 403 `feature_disabled`, and `GET /v1/me` lists
  the features an organization has.
- **Workspace scope.** A member whose membership lists workspaces sees and manages only the screens
  in them. Screens outside are not found (404).

Devices connect to `/v1/connect` (WebSocket subprotocol `nexiq.v1`) and prove who
they are with a P-256 key: nothing secret is ever issued to a device. The protocol
(handshake, pairing codes, claim intents, commands, telemetry) is
[`../protocol/devicewire`](../protocol/devicewire/README.md).
