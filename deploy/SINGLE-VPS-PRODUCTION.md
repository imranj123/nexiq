# NEXIQ single-VPS production (Go cloud)

Production deployment for one **Ubuntu 24.04** server using **Docker Compose**. This path uses the Go `nexiq-cloud` binary (`api`, `gateway`, `worker`, `media-worker`) from `cloud/Dockerfile` — not the legacy Node stack.

Kubernetes Helm deployment remains documented in [deploy/README.md](./README.md). Use **this** guide for the first VPS at `/opt/nexiq`.

---

## Prerequisites

| Requirement | Notes |
|-------------|--------|
| Ubuntu 24.04, **2 vCPU / 8 GiB RAM / ~96 GiB disk** | Resource limits in `deploy/compose/production.yaml` target this size |
| Docker Engine + Compose plugin | Only **80/tcp** and **443/tcp** should be public on the firewall |
| Git clone of this repository on the server | Build context needs repo root (`apps/admin`, `cloud/`, `protocol/`) |
| DNS control for **nexiqcloud.com** | See [DNS records](#dns-records) |
| SMTP relay | `NEXIQ_SMTP_URL` is required in production |
| Secrets generated on the server | Never commit real values; see [Required secrets](#required-secrets) |

---

## Directory layout on the server

Create persistent paths **before** the first `up`:

```bash
sudo mkdir -p /opt/nexiq/{compose,env,postgres/data,media/rustfs,proxy/{certs,caddy-data,caddy-config},backups}
sudo chown -R "$USER:$USER" /opt/nexiq
```

| Path | Purpose |
|------|---------|
| `/opt/nexiq/compose/` | Copy or symlink `deploy/compose/` from the repo ( `production.yaml`, `proxy/`, init scripts) |
| `/opt/nexiq/env/production.env` | Secrets and config (`chmod 600`) — from `.env.production.example` |
| `/opt/nexiq/postgres/data` | PostgreSQL data directory |
| `/opt/nexiq/media/rustfs` | S3-compatible object storage (RustFS) |
| `/opt/nexiq/proxy/certs` | Optional wildcard TLS PEMs (DNS-01); keys stay here, not in Git |
| `/opt/nexiq/proxy/caddy-data` | Caddy ACME account + issued certificates |
| `/opt/nexiq/proxy/caddy-config` | Caddy runtime config |
| `/opt/nexiq/backups/` | Store manual backup artifacts (see [Backups](#backups)) |

Recommended: clone the repo to `/opt/nexiq/src` and symlink:

```bash
ln -sf /opt/nexiq/src/deploy/compose /opt/nexiq/compose
```

Compose file build `context: ../..` resolves to the repository root when `production.yaml` lives in `deploy/compose/`.

---

## DNS records

Point public names at the VPS **IPv4/IPv6** (no IP belongs in application code).

| Host | Purpose |
|------|---------|
| `admin.nexiqcloud.com` | Platform console |
| `app.nexiqcloud.com` | Sign-in / sign-up |
| `api.nexiqcloud.com` | Mobile API (HTTPS + bearer tokens) |
| `devices.nexiqcloud.com` | Device WebSocket **`/v1/connect`** and device HTTP |
| `media.nexiqcloud.com` | Public S3 endpoint (`NEXIQ_S3_PUBLIC_ENDPOINT`) for presigned media URLs |
| `*.nexiqcloud.com` | Organization consoles (`<slug>.nexiqcloud.com`) — **wildcard DNS** (A/AAAA or CNAME to VPS) |

**TLS:** Caddy obtains certificates for the **named** hosts via Let's Encrypt HTTP-01. A **wildcard** cert for tenant hosts requires **DNS-01** (e.g. `certbot certonly --dns … -d '*.nexiqcloud.com'`), then enable the commented block in `compose/proxy/Caddyfile` and place `fullchain.pem` / `privkey.pem` under `/opt/nexiq/proxy/certs/`.

Set `NEXIQ_BASE_DOMAIN=nexiqcloud.com` in `production.env`. If you change the domain, update DNS, `.env`, and `proxy/Caddyfile` together.

---

## Required secrets

Copy the template and edit on the server only:

```bash
cp /opt/nexiq/compose/.env.production.example /opt/nexiq/env/production.env
chmod 600 /opt/nexiq/env/production.env
```

| Variable | Required | Purpose |
|----------|----------|---------|
| `POSTGRES_PASSWORD` | Yes | Postgres superuser (init only) |
| `NEXIQ_DB_PASSWORD` | Yes | App role `nexiq` (ordinary login, no BYPASSRLS) |
| `NEXIQ_DATABASE_URL` | Yes | Must match `nexiq` user/password; use `postgres:5432` hostname inside Compose |
| `NEXIQ_DATA_KEY` | Yes | 32 random bytes, base64: `openssl rand -base64 32` |
| `NEXIQ_SMTP_URL` | Yes | Outbound mail |
| `NEXIQ_S3_ACCESS_KEY` / `NEXIQ_S3_SECRET_KEY` | Yes | RustFS credentials (generate strong values) |
| `NEXIQ_S3_BUCKET` | Yes | Bucket name (created by `s3-init` service) |
| `NEXIQ_S3_PUBLIC_ENDPOINT` | Yes | `https://media.nexiqcloud.com` (must be HTTPS in production) |
| `ACME_EMAIL` | Yes | Let's Encrypt registration |
| `NEXIQ_TRUSTED_PROXIES` | Yes | Default `172.28.0.0/16` matches Compose network |
| `NEXIQ_SIGNUP_ENABLED` | Recommended `false` until Turnstile is configured | |
| `NEXIQ_BILLING_PROVIDER`, `NEXIQ_PAYMENTSLK_*` (or `NEXIQ_STRIPE_*`) / `NEXIQ_TURNSTILE_*` | Optional | Billing (payments.lk needs `NEXIQ_BILLING_CURRENCY=lkr`) / signup |
| `NEXIQ_BLE_GRANT_KEY` / `NEXIQ_BLE_GRANT_KEY_ID` | Optional | Bluetooth setup grants |

**Not used in this stack:** `NEXIQ_AUTO_MIGRATE`, Mailpit, stripe-mock, `NEXIQ_ALLOW_INSECURE`, development data keys, or localhost domains.

---

## First deployment

From the repository root (or set `COMPOSE_FILE` and paths):

```bash
export COMPOSE_FILE=/opt/nexiq/compose/production.yaml
export NEXIQ_ENV_FILE=/opt/nexiq/env/production.env

# 1) Validate compose file (optional, on build machine or server)
bash deploy/compose/validate-production.sh

# 2) Build images (includes admin web embed)
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" build

# 3) Start Postgres + S3 + bucket init
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" up -d postgres s3
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" up s3-init

# 4) Run migrations once (never NEXIQ_AUTO_MIGRATE in production)
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" --profile tools run --rm migrate

# 5) Bootstrap first platform admin (interactive password on stdin)
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" run --rm api \
  nexiqctl create-platform-admin -email you@example.com

# 6) Start application tier + proxy
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" up -d api gateway worker media-worker proxy
```

All services use `restart: unless-stopped` and come back after a VPS reboot once Docker is enabled.

---

## Database migration (updates)

Before each new release:

```bash
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" build
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" --profile tools run --rm migrate
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" up -d api gateway worker media-worker
```

Migrations are forward-only (`cloud/README.md`).

---

## Starting / stopping / restarting

```bash
# Full stack
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" up -d

# Stop (keep data)
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" down

# Restart one role (gateway: expect device reconnects)
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" restart gateway

# Logs
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" logs -f api gateway worker media-worker proxy
```

Postgres and RustFS are **not** published to the host; only the **proxy** binds **80/443**.

---

## Health checks

| Check | Command |
|-------|---------|
| Compose service health | `docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" ps` |
| API ready (internal) | `docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" exec api nexiq-cloud check http://127.0.0.1:9090/readyz` |
| Gateway ready | `docker compose … exec gateway nexiq-cloud check http://127.0.0.1:9090/readyz` |
| Public HTTPS | `curl -fsS https://api.nexiqcloud.com/v1/meta` (after TLS issued) |
| Postgres | `docker compose … exec postgres pg_isready -U nexiq -d nexiq` |

Admin metrics (`:9090`) stay on the Docker network — do not publish them on the public firewall.

---

## WebSocket verification

Devices use **`wss://devices.nexiqcloud.com/v1/connect`** (`daemon/cmd/nexiqd`, `protocol/devicewire`).

After TLS is working:

```bash
# HTTP upgrade probe (expects 101 or protocol-specific response from gateway)
curl -i -N -H "Connection: Upgrade" -H "Upgrade: websocket" \
  -H "Sec-WebSocket-Version: 13" -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" \
  https://devices.nexiqcloud.com/v1/connect
```

Confirm a real screen or `nexiq-sim` connects with `NEXIQ_CLOUD_URL=wss://devices.nexiqcloud.com/v1/connect` (on a test machine, not with `NEXIQ_ALLOW_INSECURE` in production).

---

## Media storage verification

1. `NEXIQ_S3_PUBLIC_ENDPOINT` must match **`https://media.nexiqcloud.com`** and the Caddy route to RustFS.
2. Upload a test asset in the org console; confirm the thumbnail loads (presigned URL + CORS).
3. Bucket CORS is applied by the one-shot **`s3-init`** service from `s3-cors.json`. Organization consoles load from **`https://<slug>.nexiqcloud.com`**, so production CORS must include **`https://*.nexiqcloud.com`** (already in the repo file). After changing CORS, re-run `s3-init`.

Internal endpoint remains `http://s3:9000` (not exposed publicly).

---

## Backups

No automated backup job is included yet. Suggested manual procedure:

**PostgreSQL**

```bash
docker compose -f "$COMPOSE_FILE" --env-file "$NEXIQ_ENV_FILE" exec -T postgres \
  pg_dump -U nexiq -d nexiq -Fc > /opt/nexiq/backups/nexiq-$(date -u +%Y%m%dT%H%M%SZ).dump
```

**RustFS data**

```bash
tar -czf /opt/nexiq/backups/rustfs-$(date -u +%Y%m%dT%H%M%SZ).tar.gz -C /opt/nexiq/media rustfs
```

**Caddy / TLS**

Back up `/opt/nexiq/proxy/caddy-data` and any wildcard material in `/opt/nexiq/proxy/certs`.

Test restore on a non-production host before relying on backups. Launch checklists in `docs/launch/go-no-go.md` assume managed PITR when on cloud providers — on a VPS you own RPO/RTO.

---

## Update / rollback

**Update**

1. Pull or checkout the new release tag in `/opt/nexiq/src`.
2. Set `NEXIQ_VERSION` in `production.env` if you tag images.
3. `docker compose … build`
4. `docker compose … --profile tools run --rm migrate`
5. `docker compose … up -d` (rolling restart via container recreate).

**Rollback**

1. Checkout previous git tag / image tag.
2. Rebuild or retag images.
3. Run `migrate` only if the **new** release already migrated forward — schema is expand/contract; **do not** restore older DB dumps over a newer schema without a planned DB restore.
4. Prefer restoring Postgres from backup to a point before a bad deploy, then redeploy the previous image tag.

Keep at least one known-good `NEXIQ_VERSION` image on the server (`docker images nexiq-cloud`).

---

## Architecture (this stack)

```text
Internet :443/:80
    → Caddy (proxy)
        → api:8787     admin / app / api / (tenant hosts when wildcard TLS enabled)
        → gateway:8787 devices.nexiqcloud.com (/v1/connect WebSocket, /v1/device/*)
        → s3:9000      media.nexiqcloud.com (presigned uploads/downloads)
    → postgres:5432    (internal only)
    → rustfs           (internal only)
```

Processes: **api**, **gateway**, **worker**, **media-worker** (separate containers), **migrate** (one-shot profile `tools`).

---

## Validation in CI / locally

```bash
bash deploy/compose/validate-production.sh
```

---

## Related files

| File | Role |
|------|------|
| `deploy/compose/production.yaml` | Production Compose |
| `deploy/compose/.env.production.example` | Env template |
| `deploy/compose/proxy/Caddyfile` | TLS + routing |
| `deploy/compose/postgres-init-production.sh` | Creates ordinary `nexiq` role |
| `deploy/compose/s3-cors.json` | Browser upload CORS for media host |
| `cloud/Dockerfile` | `nexiq-cloud` and `media-worker` images |

Development stack: root **`compose.yaml`** (unchanged) — do not use for production.
