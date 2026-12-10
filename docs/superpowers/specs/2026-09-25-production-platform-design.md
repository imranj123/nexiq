# Production & Commercial Readiness — Program Spec

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Date: 2026-09-25
Status: Approved (supersedes the phasing in the 2026-09-22 specs where they conflict; see docs/adr/)

This is the program-level plan. Each phase gets its own task-level plan in
`docs/superpowers/plans/` before implementation.

2026-09-30 follow-up: [mobile/player/appliance hardening tasks](../plans/2026-09-30-mobile-player-appliance-hardening.md)
extend this program. Native mobile navigation, live remote delivery, player interaction and cloud
recovery have host-tested changes. CM5 development, secure-element signing, opt-in LUKS2 and
offline signed FIT/verity payload tooling are software foundations. Trusted U-Boot/Pi boot-image
integration, independent EEPROM rescue, actual target builds, native-device/Pi measurements and
factory/CM5 failure-path acceptance remain open. No existing phase's status below is evidence that
these newer physical-security gates passed; production CM5 builds remain blocked.


## Context

NEXIQ is a cloud-managed digital-signage product: Go cloud (`cloud/`), React admin (`apps/admin`), Expo mobile
app (`apps/mobile`), Go device daemon (`daemon/`, nexiqd), Flutter TV player (`player/`), Buildroot appliance OS
(`os/`) and protocol contracts (`protocol/`). It works as a demo but is not safe or operable as a public, paid,
multi-tenant product:

- **No platform (super-admin) console.** Org/user management exists only in the Go store + `nexiqctl`; no HTTP
  routes for orgs/users/team, no UI. Neither client detects subdomains; a master admin can't sign in through
  either app (both hardcode `X-Org-Slug: nexiq`, a slug `seed-demo` doesn't even create).
- **Critical security defects.**
  - Cross-tenant device takeover:
    - The gateway upgrades a socket even when device auth fails (`cloud/internal/gateway/hub.go:38`).
    - It accepts `bootstrap:<id>` for devices that are already claimed (`cloud/internal/store/device_gateway.go:49`).
    - `UpsertPendingDevice` writes device-chosen pairing codes onto claimed rows.
    - `ClaimDevice` has no `org_id IS NULL` guard.
  - Device credential leaks:
    - `POST /v1/devices/claim` returns the device token to the *human* caller.
    - `/command` forwards any message type.
    - The daemon's loopback `/v1/player/claim-token` lets any local process overwrite the credential.
  - Cloud API and access control:
    - Roles are never enforced (`RequireRole` is unused).
    - The catalog allows mass assignment and never checks that referenced ids belong to the caller's org.
    - CORS is `*`.
    - Login leaks timing and has no throttling.
    - Master-admin cross-tenant access is unaudited.
  - Daemon:
    - The local API on `0.0.0.0:8080` is unauthenticated.
    - The asset cache has a path traversal.
    - WebSocket writes are concurrent (can panic).
    - Config writes are torn on power loss, which loses the device identity.
- **Not operable.**
  - Errors are swallowed and logging is stdlib `log`.
  - No metrics, tracing or readiness check.
  - The WebSocket hub only works on a single instance.
  - Migrations run at boot with no lock.
  - The Dockerfile builds with Go 1.22 against a `go 1.26` module and runs as root.
  - No deploy manifests. The only CI is a manual OS-image workflow.
  - Test counts: cloud 83, player 15, daemon/admin/mobile-JS 0.
- **Incomplete product paths.**
  - Media and playback:
    - Media is URL-only or base64; there is no object storage.
    - The player can't show uploads and has no video.
    - The Go claim never delivers the device token.
  - OTA is designed but unbuilt:
    - U-Boot never decrements the boot counters.
    - There is no RAUC.
    - The U-Boot env lives in FAT and would be rewritten on every boot.
    - DATA is fixed at 1 GiB.
    - The boot partition can never be updated.
  - Mobile runs Expo SDK 58 *preview* / RN *RC* against `http://127.0.0.1:8787`, with cleartext allowed app-wide.
  - Protocol files are stale and nothing is generated from them.
- **Toolchain drift.** The OS build clones Buildroot `2026.02`, whose host Go 1.25.7 (compiles nexiqd) lost
  upstream security support when Go 1.27 shipped; LTS point release `2026.02.3` ships Go 1.26.3 and keeps
  Flutter 3.29.2. cloud says Go 1.26, daemon 1.22, Dockerfiles 1.22. `kubernetes/ingress-nginx` reached
  end-of-life on 2026-03-24, so the edge must use Gateway API.
- **Two backends drift** (`cloud/dev-server.mjs`).

**Outcome:** one integrated, secure, observable platform:
- A multi-tenant SaaS with a shadcn/ui platform console.
- Self-serve Stripe billing plus sales-led enterprise orgs.
- Cryptographic device trust.
- Full A/B OTA, from the cloud and by phone sideload.
- Contracts generated from code.
- Tests for every component.
- GitHub Actions that build signed artifacts once and promote them dev → staging → production on Kubernetes.

## Decisions (confirmed with user)

| Topic | Decision |
|---|---|
| Hosting | Kubernetes + Helm (cloud-agnostic), images in GHCR, environments dev / staging / production |
| Commercial model | Both: self-serve signup + Stripe **and** platform-created enterprise orgs with manual billing |
| OTA | Full: RAUC A/B + rollback + recovery, staged cloud rollouts, nexiqd agent, **phone sideload** |
| Node shim | Retire `cloud/dev-server.mjs`; local dev = compose (Go + Postgres + MinIO + Mailpit + Caddy) |
| GitHub plan | **Plan-agnostic CI/CD** (repo is private on a personal account): maintainer-restricted manual prod promotion, OIDC-scoped prod credentials, free scanners; native environments/CodeQL light up if the plan is upgraded |
| OS image builds | **Self-hosted runner** with persistent Buildroot volumes; prod OTA signing never uses a GitHub secret |

## Target architecture

```text
prod: nexiq.app      non-prod: separate registrable domains (e.g. nexiq-staging.app, nexiq-dev.app)
user uploads: separate content domain via CDN (never *.nexiq.app)
             Gateway API: Gateway + HTTPRoutes (Envoy Gateway default) · cert-manager wildcard (DNS-01)
 admin.<d>   app.<d>   <slug>.<d>        api.<d>               devices.<d>
   └──────────┴──────────┴──── nexiq-cloud api (serves embedded SPA + /api) ── HPA/PDB
                                     │ River jobs            nexiq-cloud gateway (WSS) ── HPA/PDB, drain
                          nexiq-cloud worker  +  nexiq-media-worker (ffmpeg)      │ outbox + NOTIFY doorbell
                                     └──── PostgreSQL 16 (managed, RLS, PITR) ────┘
                                           S3-compatible storage (presigned URLs, CDN)
```

- **One Go binary** `cloud/cmd/nexiq-cloud`: `api | gateway | worker | migrate | all | openapi` (separate
  Deployments of one image so API deploys don't drop device sockets and ffmpeg can't starve the API).
  Images: `nexiq-cloud` (distroless nonroot, SPA embedded), `nexiq-media-worker` (+ffmpeg), `nexiq-sim`
  (real nexiqd with fake hardware adapters). `nexiqctl` stays as a break-glass CLI.
- **Web:** the SPA is **embedded in the Go image** as a Vite multi-page build (`org`, `platform`, `public`
  entries, so tenants never download platform code). Go serves `/config.js`, CSP, 301s for renamed slugs,
  and 404s for unknown slugs. Everything is same-origin, so there is no CORS.
- **API:** code-first with **Huma v2** on stdlib ServeMux. It gives typed operations, validation, RFC 9457
  errors and generated **OpenAPI 3.1**. The spec is committed to `protocol/cloud-openapi.yaml` and drift-checked.
  Clients are generated with `openapi-typescript` + `openapi-fetch` in both apps. `oasdiff` gates breaking changes.
- **Identity & tenancy:**
  - Accounts:
    - Global `users` + `memberships(org, user, role, workspace_scope)`, so agencies and resellers can
      belong to many orgs.
    - **Platform staff** are a separate identity: MFA mandatory, sign-in only on `admin.`, and no ambient
      tenant access. They reach a tenant only through time-boxed, audited **support sessions**.
  - Sessions and tokens:
    - Sessions are bound to (user, org, host).
    - Web uses a host-only `__Host-nexiq_session` cookie. CSRF protection is an Origin allow-list plus a
      required custom header; SameSite can't separate tenants, because all tenant hosts are same-site.
    - Mobile gets an org-bound bearer token, chosen after login.
    - One-time **handoff codes** serve `app.` → `<slug>.` redirects, support sessions and slug renames.
  - Roles: `platform_admin`, `platform_support` (staff); `owner`, `admin`, `publisher`, `editor`, `viewer`
    (org) with optional workspace scope.
- **Data:**
  - Typed tables replace `records`.
  - **Composite FKs** on `(org_id, x_id)` make cross-tenant references impossible in the schema.
  - RLS on every tenant table (`FORCE`). Tenant scope is set with a tx-local `set_config('app.org_id', $1, true)`, and policies fail closed when it is unset.
  - Platform, sweeper and job code uses a separate privileged pool, restricted by package boundary.
  - River (Postgres) runs jobs.
  - Device delivery: a `device_commands` outbox is the truth; LISTEN/NOTIFY only rings a doorbell with the device id, behind a bus interface that NATS can replace later.
  - Presence lives in `device_sessions` (epochs); `last_seen` is written at most once every 5 minutes.
  - Migrations follow expand/contract, are linted with `squawk`, and pass an N-1 compatibility gate.
- **Device trust:**
  - Identity: nexiqd generates an **ECDSA P-256** key on `/data`, which keeps a TPM or ATECC608 option open for the custom board. `device_id = b32(sha256(pubkey))[:20]`, so ids can't be squatted.
  - Connection: a challenge in the first WebSocket frame (no RTC is needed); concurrent sessions are detected (cloned SD cards).
  - Pairing codes are server-generated: 40-bit Crockford, 15-minute TTL, rate-limited. The QR carries a 128-bit claim link.
  - Phone **claim intents** are minted *before* the phone joins the SoftAP (it has no internet while on it).
  - Inventory devices can only be claimed by the org they were shipped to.
- **Appliance OS:**
  - Update and recovery: RAUC A/B verity bundles; a **`boot-mbr-switch` updatable boot region**; a raw **redundant U-Boot env on MMC** (not FAT); `recovery.cpio`.
  - Storage and health: DATA grows to fill the card on first boot; hardware watchdog + health gate (first frame, then mark-good).
  - Flavors: `development` (dev keyring, root console) and `release` (prod keyring, no root login).
  - **OTA PKI:** an offline root CA; the intermediate signing key sits in a KMS/HSM and is used over PKCS#11 from the self-hosted runner; a CRL and a minimum version (anti-rollback) go in the keyring policy.
- **Observability:**
  - slog JSON with request, org, user and device ids.
  - Prometheus on an internal port.
  - OpenTelemetry (otelhttp, otelpgx) → OTLP.
  - Sentry for web and mobile (optional DSN).
  - Dashboards and alerts ship in the chart.

## Global constraints (every phase)

- **Build once, promote by digest.** The only per-environment builds are OTA signing flavors and mobile profiles.
- **Both clients update in the same phase as the API change**, so `main` is always releasable. Generated types
  mean drift fails CI.
- **Tenant isolation is tested at three layers:** schema (composite FKs plus an RLS lint), query (RLS
  "no org ⇒ 0 rows"), and HTTP (an operation × role × org matrix that fails for any unpolicied route).
- **Keep existing conventions:**
  - Cloud: module paths; prefixed TEXT ids (`ids.New`, widened to 96 bits); goose, forward-only in prod.
  - Tests: `testdb` still fails loudly without `NEXIQ_TEST_DATABASE_URL`, and now connects as the
    non-superuser app role (superusers bypass RLS).
  - Mobile: the `apps/mobile/AGENTS.md` rules (M3 kit, `src/components/ios/`, `parity.ts`, palette read at
    render time, snackbar/banner errors).
  - OS: the Buildroot external-tree layout and the `os/tests` assertion style.
- **Secrets:**
  - None in the repo (dev OTA keys excepted).
  - Runtime secrets come from the cloud secret manager via External Secrets.
  - GitHub holds only non-prod deploy credentials, `EXPO_TOKEN`, Sentry and smoke credentials, and the dev OTA key.
- **Tool versions are pinned in `.mise.toml`:**
  - Go 1.26 (latest patch), matching Buildroot `2026.02.3`'s host Go. A test asserts the daemon's `go`
    directive stays at or below it, and CI also runs on the newest stable Go.
  - Node 22, Flutter **3.29.2** (the Buildroot/engine pair), golangci-lint, sqlc, helm.
  - Buildroot is pinned by LTS tag **and** commit SHA.
  - Renovate keeps these up to date: it re-vendors `daemon/vendor`, pins digests and action SHAs, and
    watches the Buildroot tag through a regex manager.
- **Irreversible field decisions** (partition layout, env location, key algorithm, PKI, boot-region updates)
  are frozen as ADRs in P0. **No unit ships before P7 is done.**
- **Delivery:**
  - Each phase lands as reviewed commits on `claude/gifted-babbage-e1pvi0` with CI green and docs updated.
  - Each phase first gets a task-level plan in `docs/superpowers/plans/`.
  - From P2 on, every merge to `main` deploys to dev.

## Phases (execute in order; P7 is designed as a parallel track and hardware bring-up can start now)

### P0 — Security hotfixes & foundations
- **Takeover hotfix** (test-first, wire-compatible with today's nexiqd):
  - Upgrade: GET only, and return 401 *before* upgrading on a bad token. A claimed device must present its token.
  - `bootstrap:` is accepted only while `org_id IS NULL`, and registration happens only after a successful upgrade.
  - `UpsertPendingDevice` never touches claimed rows. `ClaimDevice` adds `AND org_id IS NULL`.
  - Stop returning `device_token` to users; push `claim_complete` through the hub instead.
  - Command allow-list. Per-connection write mutex. Fix the reconnect race.
- **Catalog hotfix:**
  - Strip server-owned fields (`status`, `org_id`, reviewer).
  - Referenced ids must belong to the same org.
  - Approvals default to `pending`, with no self-approval.
  - `RequireRole` on mutations.
  - Login hashes a dummy password on unknown users, so timing is uniform.
- **Daemon hotfix:**
  - One WebSocket writer; a mutex on `config.Config`.
  - Atomic, fsync'd config and playlist writes, and `Load` fails loudly on corruption.
  - Remove `/v1/player/claim-token`.
  - Sanitise asset ids and verify sha256.
  - HTTP timeouts.
  - First `daemon/**/*_test.go`.
- **Remove:**
  - `cloud/dev-server.mjs`, the root `package.json` and `package-lock.json`.
  - `cloud/internal/api/api.go` (legacy), `cloud/internal/legacystore/`, `gateway.LegacyHub`, `store.Record`, `db.Open`.
- **Repo foundations:**
  - `compose.yaml`: postgres 16, minio + bucket init, mailpit, stripe-mock, Caddy `tls internal` for
    `*.nexiq.localhost`, and the cloud in `all` mode once P1 lands.
  - `Taskfile.yml`, `.mise.toml`, `.editorconfig`, `.env.example`.
  - `.gitattributes`: LF for `*.conf *.path *.rules *.patch *.env *.c`.
  - `CODEOWNERS`, `renovate.json`, PR/issue templates, and a README for the new dev loop.
- **ADRs** in `docs/adr/`, 0001–0010:
  - auth/cookies, memberships, RLS, Huma code-first, River/outbox, device identity (P-256).
  - OS partition layout with `boot-mbr-switch`, the U-Boot env location, the OTA PKI.
  - push-based Helm CD.
- **Go:**
  - Both modules move to `go 1.26`, and the daemon is gofmt'd.
  - `.golangci.yml` v2 in `cloud/` and `daemon/`: govet, staticcheck, errcheck, gosec, errorlint, bodyclose,
    noctx, sqlclosecheck, rowserrcheck, revive, gocritic, plus gofumpt.
  - Buildroot `2026.02` → `2026.02.3` in `os/docker/build.sh` and `gen-defconfigs.sh`. Tighten
    `os/tests/build-env.sh`. Defconfigs and stamps are regenerated in a Docker-capable CI job.
- **Scaffolding:**
  - Admin: ESLint (flat config, typescript-eslint, react-hooks, jsx-a11y), Prettier, Vitest.
  - Mobile: `eslint-config-expo`, `typecheck`, jest-expo, palette check.
  - Player: commit `pubspec.lock`; fix the deprecations.
  - OS: extend the line-endings test.
- **CI:** `ci.yml` v1, `security.yml`, `pr-hygiene.yml` (see the CI/CD section).
- **Done when:**
  - `cloud/internal/gateway/takeover_test.go` covers every attack vector and passes.
  - Mass-assignment tests pass.
  - CI is green for every component, and `ci-ok` is the gating check.
  - `task dev` brings the stack up.

### P1 — Cloud runtime & API framework
- **Binary:** `cloud/cmd/nexiq-cloud` with subcommands `api | gateway | worker | migrate | all | openapi`.
- **New packages** under `cloud/internal/{config,obs,httpx,jobs}`:
  - Typed config, with `_FILE` secrets.
  - slog, metrics on `:9090`, OTel, pprof, `/livez` and `/readyz`.
  - Security headers, body limits, trusted-proxy real IP.
  - A login throttle (Postgres) and an **argon2 concurrency semaphore** (64 MiB per hash would otherwise OOM the pod).
- **Every route moves to Huma** with RFC 9457 errors and cursor pagination `{items, next_cursor}`.
  `nexiq-cloud openapi` writes `protocol/cloud-openapi.yaml`.
- **Generated clients:** `apps/admin/src/api/schema.gen.ts` and `apps/mobile/src/lib/api/schema.gen.ts`
  replace every hand-typed DTO, and both apps compile against them.
- **Migrations:** a goose `Provider` with the Postgres session locker; no more migrating at boot. River
  scaffolding with `rivermigrate` inside `migrate`.
- **Gateway:**
  - A writer goroutine per connection with a bounded queue.
  - Ping/pong, deadlines, `SetReadLimit`.
  - `goaway` drain on SIGTERM.
- **`cloud/Dockerfile`:**
  - Build stages: Node for the SPA, then Go with cache mounts, `-trimpath` and version ldflags.
  - Runtime: distroless nonroot, with a media-worker target; `.dockerignore`.
- **Done when:**
  - The spec drift check (`nexiq-cloud openapi | diff`) passes, and problem+json shapes are tested.
  - Concurrent `migrate` is safe.
  - `go test -race ./...` is green, and both apps build.

### P2 — Packaging & continuous delivery (+ OS pipeline v1)
- **Chart and cluster:**
  - `deploy/charts/nexiq/` (layout below) and `deploy/environments/{dev,staging,production}.yaml`.
  - `deploy/cluster/helmfile.yaml`: Gateway API CRDs + Envoy Gateway, cert-manager (Gateway API + DNS-01),
    external-dns, external-secrets, kube-prometheus-stack, Loki, Tempo (and CNPG and MinIO optionally, for dev).
- **Workflows:** `images.yml`, `deploy.yml`, `release.yml`.
- **Docs:** `deploy/README.md` (bootstrap, DNS, OIDC trust per provider, rollback runbook) and
  `deploy/runners/README.md` (self-hosted runner).
- **OS pipeline v1:**
  - `os-image.yml` runs on the self-hosted runner.
  - Prebuilt-engine defconfigs become the production variants for **every** board: `rpi4_64` (CPU_PI4),
    `rpi5` (generic), `rpizero2w_64` (CPU_PI3), and `rpi3_64`. Update `os/tests/defconfigs.sh`.
  - `NEXIQ_OS_VERSION` + git SHA are stamped into `os-release`.
  - A per-channel `/usr/lib/nexiq/channel.env` replaces the prod URL hardcoded in `nexiqd.service`.
  - `development` and `release` flavors; `verify-image.sh`, QEMU boot smoke, and release assets.
- **Done when:**
  - Chart: `helm lint` and kubeconform (including the Gateway API CRDs) pass; kind install + `helm test` smoke run in CI.
  - Images: every deploy runs `cosign verify` first; images carry SBOM and provenance.
  - Deploys: once the user supplies a cluster, a merge reaches dev in under 20 minutes; a failed migration aborts the deploy; a rollback to the previous digest has been rehearsed.
  - OS: nightly images are published once the runner is registered.

### P3 — Identity, tenancy & platform APIs
- **Migrations:**
  - Global users, `memberships`, and `platform_staff`.
  - Org-bound sessions for web and mobile, with idle and absolute expiry.
  - `handoff_codes`, `email_tokens`, `invites`, `audit_log` (append-only), `slug_history`.
  - Org `deleted_at` and `suspension_reason`.
  - A one-shot migration of existing users.
- **Host-based tenant resolution** (and `X-Org-Slug`, which must match a bearer session). Cookie auth + CSRF.
  Roles and the authz policy table live in `cloud/internal/authz`.
- **Account flows:**
  - TOTP MFA + recovery codes, mandatory for staff and owners and enforceable per org.
  - argon2 rehash.
  - SMTP email via River, with templates embedded in `cloud/internal/mail`.
  - Flows: invites, email verification, forgot/reset password, change password, session list + revoke-all,
    find-my-workspaces (emails the list, so nothing is enumerable).
- **Platform APIs:**
  - Org CRUD: create (owner invite), rename, slug change with a 301 via `slug_history`, suspend/reactivate,
    soft delete + 30-day purge job, and an export job (zip → S3 via `cloud/internal/storage`).
  - Also: staff management, device inventory (CSV import, linking by serial), audit search, dashboard stats,
    support sessions.
- **Both apps** move to the new login: web on each host; mobile does email/password (+MFA), then picks an
  org, then gets an org-bound token.
- **Done when:**
  - The authz matrix covers every Huma operation × role × (same org / other org / staff).
  - Origin/CSRF, session rotation and every email flow are tested (via the Mailpit API).
  - Both apps log in on dev.

### P4 — Admin web rebuild: shadcn/ui, platform console, org console
- **Stack** (`apps/admin`):
  - Vite multi-page build + React 19 + strict TypeScript.
  - UI: **Tailwind v4 + shadcn/ui** (Radix), lucide icons, sonner toasts, cmdk, dnd-kit.
  - Routing and data: react-router 7 (data router with lazy routes), TanStack Query + Table, react-hook-form + zod.
  - shadcn charts (Recharts).
  - `openapi-fetch`.
  - Self-hosted IBM Plex via `@fontsource`, which keeps the CSP strict.
- **Structure:**
  - `src/entries/{org,platform,public}`
  - `src/api/`
  - `src/components/ui/` (shadcn)
  - `src/components/`: AppShell, DataTable, StatCard, StatusBadge, ConnectedList, PageHeader, EmptyState, ConfirmDialog
  - `src/features/*`
- **Design system:**
  - NEXIQ brand on `--primary`. Dark by default, plus light and system.
  - The M3-Expressive layer: pill primary actions, tonal status badges, grouped `ConnectedList` rows, larger radii, motion.
- **Shell:** a collapsible grouped sidebar with Quick Create, breadcrumbs, a workspace switcher, ⌘K, and a user
  menu (MFA, sessions, theme).
- **States:** a support-session banner, skeletons, empty states, 403/404 pages, error boundaries.
- **Platform console (`admin.`):**
  - Dashboard:
    - KPIs: orgs, active devices, online %, MRR/ARR, new orgs.
    - Charts: activations and online-over-time.
    - Recent audit and system health.
  - Organizations:
    - A data table with search, filters and pagination.
    - Create wizard: name → slug availability → plan → owner invite.
    - Detail tabs: Overview/usage, Members, Devices, Workspaces, Billing, Audit.
    - Actions: rename; slug change, which warns first; suspend; type-to-confirm delete; open a support session.
  - Device inventory: register, CSV bulk import, filters, assign/ship/unassign/retire; detail shows telemetry and OTA history.
  - Staff (MFA status), Audit (filters, CSV export).
  - Plans (P9) and Releases (P10).
- **Org console (`<slug>.`):**
  - All 17 existing pages, restyled:
    - Displays with a stat-card row and trend badges.
    - Content + folders.
    - Playlist editor with media items and drag reordering.
    - Layout editor, with the pointer-drag logic reused.
    - Widgets now editable; Schedule gains edit/delete, targets, timezone and a calendar view.
    - Reports with charts and CSV.
  - New: Team (memberships, roles, workspace scope), Security (MFA, sessions), Settings (profile, branding),
    Claim (code or QR), onboarding checklist, and Billing (P9).
- **Public (`app.`):** find-your-workspace, email verification, legal pages, and signup (P9).
- **Tests:**
  - Vitest + RTL + MSW, with handlers typed from the spec.
  - Playwright against compose: login on each host, platform creates org → owner accepts the invite, role
    limits, support session, axe accessibility checks.
- **Done when:** `styles.css` and the hand-written `api.ts` are deleted and e2e is green.

### P5 — Typed content & RLS (the `records` table goes away)
- **Tables** (each with **composite FKs**):
  - playlists + items, media assets, folders, layouts + zones, widgets
  - schedules, device groups + members, approvals, walls, mesh servers
- **Other deliverables:**
  - A one-shot migration out of `records`, then drop it.
  - sqlc queries in `cloud/sql/`, used only for the new tables; working store code is not rewritten.
  - Postgres roles: owner, app, and platform.
  - API: ETag/If-Match (409 on conflict), `Idempotency-Key`, the approvals state machine
    (editor → publisher/admin), and feature flags per plan.
  - **Walls and Mesh stay flagged off until they are complete** (walls need frame-synchronised playback).
  - Both clients handle conflicts.
- **Done when:**
  - The schema lint passes: every `org_id` table has RLS enabled and forced, plus composite FKs.
  - Every table returns 0 rows when no org is set.
  - Migration from a seeded `records` fixture works, and the sqlc drift check passes.

### P6 — Device protocol v1, trust & daemon (cloud + daemon + player + mobile)
- **Protocol:** `protocol/device/{schemas,fixtures}` (JSON Schema 2020-12 is the source of truth), with
  `asyncapi.yaml` referencing it. A shared `protocol/devicewire` Go module holds the wire types and is vendored
  into the daemon.
- **Cloud (`cloud/internal/devicegw`):**
  - Trust and pairing: P-256 challenge; enrollment (TOFU plus an optional factory allow-list); pairing codes; claim intents; inventory lock.
  - Delivery: outbox + NOTIFY; `device_sessions`; manifest endpoint with ETag.
  - Commands, telemetry, and proof of play into monthly `play_events` partitions (created by River).
  - Replaces `/v1/device/ws` with `/v1/connect`.
- **Daemon:** rebuilt behind hardware-abstraction interfaces (wifi, ap, player, power, rauc).
  - Identity: P-256, stored with atomic writes.
  - Connection: jittered exponential backoff; `sd_notify` watchdog.
  - Content: on-device schedule engine; proof-of-play journal.
  - Structure: `internal/netmgr` wraps nmcli.
  - **Local API lockdown**, which also fixes the SoftAP bugs (random PSK, 10.42.0.1):
    - A per-device WPA2 PSK, shown on the TV and as a QR code.
    - Bound to the AP interface only, with a setup PIN.
    - Off once provisioned, and no `cloud_url` override.
  - Runs as a non-root `nexiq` user, with a polkit rule for NetworkManager.
  - Logs with slog to journald.
- **Player:**
  - Gets state over SSE (`/v1/player/events`) instead of 2 s polling.
  - Pairing screen with code + QR; `/v1/player/frame` feeds the health gate.
  - Service tests against a fake daemon, plus goldens.
- **Mobile:**
  - Claim intents in `use-pairing.ts`.
  - A local native module `modules/nexiq-wifi`: Android `WifiNetworkSpecifier` + `bindProcessToNetwork`;
    iOS `NEHotspotConfiguration` + the Local Network permission.
- **`nexiq-sim` in compose.**
- **Done when:**
  - Protocol fixtures validate against the schemas in both the cloud and the daemon.
  - Daemon coverage is at least 70%.
  - e2e passes: enroll → code → claim → manifest applied → proof of play in reports, across **two gateway replicas**.
  - k6 holds 10k sockets through a rolling gateway restart (staging; the sandbox runs a small-scale version).

### P7 — OS production foundation (parallel track; must finish before any unit ships)
- **Layout and boot** (the ADR-frozen partition layout):
  - `boot-mbr-switch` region, larger A/B slots, and DATA grown on first boot.
  - Raw redundant U-Boot env + `fw_env.config`.
  - `boot.cmd` decrements `BOOT_x_LEFT` and runs `saveenv`.
- **Update and recovery:**
  - RAUC (`system.conf`, `compatible=nexiq-signage-rpi64`, verity bundles).
  - A `nexiq-recovery` package that builds `recovery.cpio` (Wi-Fi + nexiqd in fetch-only mode).
- **Health:** hardware watchdog; health gate (first frame + cloud or local API reachable) → mark-good.
- **Keys:** keyrings with a dev CA in the repo and only the prod CA certificate. `os/rauc/build-bundle.sh` is
  wired into `os-image.yml`: nightly signs with the dev key, `device-v*` signs through PKCS#11 on the runner.
- **QEMU:** `qemu_aarch64` rebuilt as U-Boot + A/B + RAUC.
- **Tests:** new `os/tests` suites for layout, env and RAUC.
- **Done when:**
  - Nightly QEMU install → mark-good passes, a broken bundle rolls back within 3 boots, and a power cut
    mid-install recovers.
  - The hardware checklist passes on at least 2 boards. A HIL rig (SDWire + smart plug on the runner) is recommended.

The OS 1 development pilot has a built Pi 3 B+ image and automated image checks.
The pilot keeps its own compatibility ID while the production OS 0 to 1 migration
and rollback are qualified. Pi frame timing, power-loss and recovery evidence
and the two Rockchip production board gates are tracked in the
[appliance experience plan](../plans/2026-10-31-nexiq-os-experience.md).

### P8 — Media & playback
- **Uploads:** presigned multipart uploads (no more base64 from mobile).
- **Worker** (`nexiq-media-worker`):
  - Streamed sha256 + size check; MIME sniffing + an allow-list.
  - ffprobe, thumbnails.
  - **Server-side transcodes into device-class renditions**: H.264 1080p for Pi 3/4, HEVC for Pi 5.
  - Quotas; optional ClamAV scan.
- **Delivery:** user-content domain + CDN. `GET /v1/device/assets/{sha256}` → 302 to a presigned URL with Range support.
- **nexiqd content-addressed cache:** verify on write, LRU, pin scheduled assets, traversal-safe.
- **Player:** plays from the local cache. Video uses `flutterpi_gstreamer_video_player`: flutter-pi is rebuilt
  with `BUILD_GSTREAMER_VIDEO_PLAYER_PLUGIN=ON`, GStreamer is enabled in the OS, and a software-decode
  fallback event is reported.
- **Done when:** a 1 GB video uploaded from the phone plays offline on a Pi 4. Tests use worker fixture media,
  gofakes3, cache traversal/corruption/eviction cases, and a 24 h hardware soak.

### P9 — Billing & self-serve (done: plans/2026-09-27-p9-billing-and-self-serve.md)
- **Plans and entitlements:** device, seat, storage and feature limits, locked per row.
- **Stripe:**
  - Checkout, Customer Portal and Tax.
  - The webhook stores events in `stripe_events` (unique by id); a River job re-fetches the object from Stripe.
  - Screen quantity syncs on claim/release; trials.
- **Signage-aware dunning (screens are never blanked):**
  - Day 0: banner.
  - Day 14: editing locked.
  - Day 30: content frozen.
- **Enterprise:** manual-billing plans, managed in the platform console.
- **Signup on `app.`:** Turnstile, terms acceptance recorded, slug availability, verify → handoff to `<slug>.`.
- **Admin:** Billing pages; Plans; MRR on the dashboard.
- **Done when:** in Stripe test mode, signup → checkout → claim 3 screens → quantity 3 works; webhooks are
  tested with duplicate and out-of-order fixtures.

### P10 — OTA end to end (needs P7; done: plans/2026-09-27-p10-ota-end-to-end.md)
- **Cloud:**
  - An `os_releases` registry with channels dev/beta/stable.
  - **Staged rollouts** (1% → 100% by device-hash cohorts) with maintenance windows and auto-halt on failure
    or rollback rate.
  - `ota_offer`/`ota_cancel`/`ota_state`, and a bundle endpoint that redirects to a presigned URL.
- **Daemon `internal/ota`:**
  - RAUC through a root path unit, not D-Bus (RAUC is built without D-Bus; ADR 0015).
  - Resumable Range download + sha256.
  - Install window; health gate.
  - Local sideload API: `POST /v1/ota/uploads` → `PUT …/chunks/{n}` → `POST …/install`, plus `GET /v1/ota/status`.
- **Admin:** Releases & rollouts (platform); the org's update policy.
- **Mobile:** update badge, one-tap update with live state, and a **chunked resumable sideload over SoftAP**.
- **Player:** the OTA screens are bound to real states.
- **Done when:** a rollout over a mixed sim/QEMU/hardware fleet auto-halts on a deliberately broken bundle, and
  sideload resumes after Wi-Fi is cut.

### P11 — Mobile store readiness (done, pending the first tagged run: plans/2026-09-27-p11-mobile-store-readiness.md)
- **SDK and config:**
  - SDK 58 GA once published (it's `next`/preview.7 today). Don't downgrade: `@expo/ui` and expo-widgets need 58.
  - Re-validate the `expo-widgets` patch.
  - `app.config.ts` per `APP_ENV`, with bundle-id suffixes.
- **Builds and updates:** `eas.json` profiles + Update channels; `runtimeVersion` policy `fingerprint`.
  CI blocks production builds while any dependency is a prerelease.
- **Runtime:** Sentry; a minimum-version gate (`GET /v1/meta`); 401 re-authentication; cleartext only for the
  SoftAP host.
- **Store compliance:**
  - iOS privacy manifest.
  - **In-app account deletion** (Apple 5.1.1(v)).
  - A reviewer demo org with simulated screens.
- **Cleanup:** remove dev-only UI (adb hints, the cloud URL row) and template assets.
- **Tests:** jest-expo + RNTL; nightly Maestro smoke.
- **Done when:** a `mobile-v*` tag produces TestFlight and Play internal builds, and an approved update
  promotion works.

### P12 — Launch readiness (repository work done; the go/no-go items need people and accounts: plans/2026-09-28-p12-launch-readiness.md, docs/launch/go-no-go.md)
- **Security:** threat model (`docs/security/threat-model.md`), an OWASP ASVS L2 pass, an external pen test,
  `security.txt` and a disclosure policy.
- **Load tests** (k6): 500 rps on the API, 20k sockets, and a reconnect storm.
- **Operations:**
  - SLOs: 99.9% API; manifest propagation p95 under 30 s.
  - Alerts, runbooks (`docs/runbooks/`), status page.
  - Edge: WAF, HSTS preload.
  - Cost dashboards.
- **DR:** Postgres PITR (RPO 5 min, RTO 1 h) with an **automated monthly restore into staging**; bucket
  versioning and object lock on backups.
- **Legal:** ToS, Privacy, DPA, subprocessor list, acceptable-use policy with a takedown process,
  retention (play events 13 months, audit 2 years), GDPR export/delete, and a license/EULA decision (there is
  no root LICENSE today).
- **Done when:** the go/no-go checklist passes, the restore drill beats the RTO, and pen-test criticals are closed.

### P13 — Bluetooth setup (repository work done; the bench run needs boards and phones: plans/2026-09-28-p13-ble-setup.md, ADR 0018)
- **Protocol:** `protocol/ble-setup.md`, an application-layer channel (a signed ECDH handshake, commit-then-reveal,
  AES-GCM records) with shared vectors that Go, the cloud and the app's TypeScript all pass.
- **Screen:** BlueZ over D-Bus (`hal/bluez`); the setup service while unclaimed, and a private owner beacon after.
  The setup network becomes the fallback: "Set up another way", or boards without a radio.
- **Cloud:** setup grants for inventory shipped to the caller's organization (no code), owner grants, and the
  organization's beacon key in `welcome`.
- **TV:** "Bring your phone close", the code to compare, progress; the old chooser behind "Set up another way".
- **Phone:** `modules/nexiq-ble` (CoreBluetooth and AccessorySetupKit, BluetoothGatt and CompanionDeviceManager,
  background scans with "screen nearby" notifications); `use-ble-setup`; the Add Screen sheet over Bluetooth first.
- **Done when:** hardware checks 25–30 pass on each board with an iOS 18, an iOS 17 and an Android phone.

## CI/CD & environments

| Workflow | Trigger | Jobs |
|---|---|---|
| `ci.yml` | PR, push `main` | `changes` (paths-filter) feeds `ci-ok` (the gating check) and these jobs: |
| | | **cloud:** golangci-lint, `test -race` with a PG16 service, govulncheck, squawk, N-1 schema gate |
| | | **daemon:** lint, test, arm64 build, vendor drift, `go` directive ≤ Buildroot host Go |
| | | **admin:** lint, typecheck, vitest, build |
| | | **mobile:** lint, typecheck, jest, expo-doctor, `expo export`, palette check |
| | | **player:** Flutter 3.29.2 format/analyze/test |
| | | **os-static:** shellcheck, `run-all.sh` |
| | | **contracts:** Redocly lint; drift checks for OpenAPI, generated TS and sqlc; `oasdiff breaking` against base; device fixtures validated |
| | | **helm:** lint, kubeconform, kind install + `helm test` |
| | | **other:** hadolint, actionlint; e2e (compose + Playwright + `nexiq-sim`) |
| `security.yml` | PR, main, weekly | Free on any plan: gitleaks, Semgrep CE, osv-scanner, Trivy fs/config, zizmor (Actions). CodeQL + dependency-review run only when `ENABLE_GHAS=true` |
| `pr-hygiene.yml` | PR | Conventional-commit PR title, labeler |
| `images.yml` | push `main`, `workflow_call` | buildx multi-arch images `nexiq-cloud`, `nexiq-media-worker`, `nexiq-sim` pushed to GHCR, tagged `sha-*`; SBOM + provenance attestations; cosign keyless signing; Trivy gate (fixable CRITICAL) |
| `release.yml` | dispatch(train: platform, device, mobile) | git-cliff (`--include-path`) computes version + changelog; a **GitHub App token** creates the tag and Release (GITHUB_TOKEN tags don't trigger workflows); platform releases **retag the tested main digest** (`buildx imagetools create`), with no rebuild |
| `deploy.yml` | `workflow_run`(images, main) → dev · `platform-v*` → staging · dispatch(`production`, version) | `cosign verify` → OIDC to the cloud → `helm upgrade --install --atomic --timeout 15m` (digest pinned) → smoke (readyz, canary login, sim connect). **Staging** adds Playwright, the N-1 gate, and marks the digests `staging-verified`. **Production** runs only on dispatch by a `PROD_DEPLOYERS` actor, for a `staging-verified` version. `helm rollback` on failure |
| `os-image.yml` (replaces `image.yml`) | nightly (all boards, incremental), `device-v*`, dispatch | Runs on the self-hosted runner (never on PRs), with persistent `nexiq-br-*` volumes. Build → `verify-image.sh` → QEMU A/B OTA test → sign (dev key nightly; KMS/PKCS#11 on release) → Release assets (`sdcard.img.xz`, `.raucb`, SHA256SUMS, legal-info/SBOM) → register the bundle (dev channel nightly; staging beta on release; production via a dispatch) |
| `mobile.yml` | main (mobile paths), `mobile-v*`, dispatch | `@expo/fingerprint` chooses `eas update` (preview channel) or `eas build`; `mobile-v*` runs `eas build --profile production`; submit and production-channel promotion only via dispatch by a `PROD_DEPLOYERS` actor |

**Plan-agnostic protections:**
- Per-environment repo secrets are named `DEV_*`, `STAGING_*` and `PROD_*`.
- **Prod cluster access is by OIDC trust conditions only.** The trust is limited to `deploy.yml` running on `refs/tags/platform-v*` (`job_workflow_ref`), so no long-lived prod credential exists in GitHub.
- Jobs also declare `environment:` when `USE_GH_ENVIRONMENTS=true`, so native approvals light up after a plan upgrade.
- Actions are SHA-pinned, with least-privilege `permissions:` and concurrency groups.
- Runtime secrets (DB, Stripe, SMTP, S3, session keys) never live in GitHub.

**Helm chart layout (`deploy/`):**
```
charts/nexiq/{Chart.yaml, values.yaml, values.schema.json}
charts/nexiq/templates/
  _helpers.tpl  configmap.yaml  externalsecret.yaml  serviceaccount.yaml
  api-{deployment,service,hpa,pdb}.yaml               # serves the embedded SPA too
  gateway-{deployment,service,hpa,pdb}.yaml           # grace 120s, preStop → goaway
  worker-{deployment,pdb}.yaml  media-worker-deployment.yaml
  migrate-job.yaml   # hook pre-install,pre-upgrade; weight -10; goose + river
  gateway-api.yaml   # optional Gateway; HTTPRoutes admin / app / *.tenant / api / devices (WS idle timeouts via policy)
  certificate.yaml   # wildcard, DNS-01
  networkpolicy.yaml  servicemonitor.yaml  prometheusrule.yaml  grafana-dashboards.yaml
  tests/smoke.yaml
environments/{dev,staging,production}.yaml
  # domains, replicas/HPA, resources, digests, Stripe test/live, flags, platform-console CIDR allow-list
cluster/helmfile.yaml
runners/README.md
```

## Device ↔ cloud protocol v1

**Connection:**
- `wss://devices.<domain>/v1/connect`, with WebSocket subprotocol `nexiq.v1`. Nothing secret goes in the URL.
- Envelope: `{v, id (ULID), type, ts, re?, payload}`.
- Limits: 256 KiB per message; ping every 25 s with a 60 s deadline; 10 s to authenticate.
- Close codes: 4401 auth, 4403 retired, 4409 replaced, 4426 upgrade required, 1012 restart.

| Group | Messages (direction: key fields) |
|---|---|
| Session | `challenge` (C→D): `nonce`, `server_time` |
| | `hello` (D→C): `device_id`, `sig(nonce‖device_id‖host)`, `pubkey`/`serial`/`board` (only on enroll), `versions{os,daemon,player,proto}`, `slot`, `capabilities`, `manifest_version`, `pop_acked_seq`, `claim_intent?` |
| | `welcome` (C→D): `state` (unclaimed/claimed/retired), `org?`, `device_name`, `config`, `manifest_version`, `access_token{tok,exp}` |
| | `goaway` (C→D): `reconnect_after_ms` (jittered) |
| | `error`: `re`, `code`, `retryable` |
| Pairing | `pairing_code` (C→D): `code`, `claim_url`, `expires_at` |
| | `pairing_code_request` (D→C) |
| | `claimed` / `claim_rejected` / `released` (C→D) |
| Content | `manifest_available` (C→D): `version`, `etag`. The device then calls `GET /v1/device/manifest` with a bearer token and `If-None-Match` |
| | `manifest_applied` (D→C): `version`, `status`, `missing_assets`, `error` |
| Commands | `command` (C→D): `command_id`; `name` is one of reboot, display_power, identify, screenshot, refresh, clear_cache, upload_logs, factory_reset; `args`, `expires_at` |
| | `command_result` (D→C) |
| Telemetry | `status` (D→C, on change): net, display, ntp, storage, playing |
| | `metrics` (D→C, every 60 s): cpu, temp, throttle, mem, decoder hw/sw |
| | `event` (D→C): `level`, `code`, `ctx` |
| Proof of play | `pop_batch` (D→C): `batch_seq`, `events[{seq, started_at, duration_ms, playlist/item/layout/zone, asset_sha256, outcome}]` |
| | `pop_ack` (C→D): `up_to_seq` |
| OTA | `ota_offer` / `ota_cancel` (C→D): `offer_id`, `version`, `channel`, `compatible`, `bundle{sha256,size}`, `mandatory`, `window` |
| | `ota_state` (D→C): `phase` (offered → downloading → verifying → installing → reboot_pending → confirming → succeeded / failed / rolled_back / deferred / cancelled), `progress`, `slot`, `error_code` |

**Other endpoints:**
- **Device HTTPS** (authenticated with `access_token`): `GET /v1/device/assets/{sha256}` and
  `GET /v1/device/ota/{offer}/bundle`. Both return a 302 to a presigned URL.
- **Local API** (phone over SoftAP):
  - `GET /v1/info`, `POST /v1/session {pin}`, `GET /v1/wifi/networks`
  - `POST|GET /v1/provision {wifi, claim_intent, tz, name}`
  - The OTA upload routes listed in P10.
- **Player API** (loopback):
  - SSE `/v1/player/events`
  - `/v1/player/manifest`, `/v1/player/pop`, `/v1/player/frame`
  - setup, power and ota; `claim-token` is removed.

## Reuse (extend, don't rewrite)

- **Cloud:**
  - `auth.HashPassword`/`VerifyPassword` and `auth.NewToken`/`HashToken` (`cloud/internal/auth/`). The token
    helpers are reused for sessions, invites, handoff codes and claim intents.
  - `httpmw.Authenticate`/`RequireRole`/`RequireMasterAdmin`/`PrincipalFrom` (`cloud/internal/httpmw/auth.go`)
    evolve into the authz layer, and its 13 tenancy tests are kept.
  - `testdb`, `ids.New`, and the existing store queries (`cloud/internal/store/*.go`) stay as they are.
  - The report helpers `uptimeWithin`, `telemetrySeconds`, `unfile` and `recordDecision` (+ tests) from
    `cloud/internal/api/catalog.go`.
  - `nexiqctl` becomes idempotent, runs migrations, and reads the password from stdin.
- **Device:**
  - `daemon/internal/wifi` + `internal/ap` sit behind the `netmgr` interface.
  - Player: `ota_state.dart`, `ota_screen.dart`, `setup_flow.dart`, the splash handoff.
  - OS: the `os/tests/assert.sh` suites, the `os/docker/build.sh` named volumes (the runner's cache), and the
    `assets/brand` splash pipeline.
- **Apps:**
  - Mobile: the `src/components/m3` kit, `parity.ts`, `src/lib/use-pairing.ts`.
  - Admin: the `LayoutEditor.tsx` pointer-drag logic and `src/lib/format.ts`.

## Verification

| Where | What can be verified |
|---|---|
| **This sandbox** | Go tests for both modules against local Postgres 16 (`pg_ctlcluster 16 main start`, running as the non-superuser app role) with `-race`; golangci-lint v2, govulncheck, sqlc (gcc present); Huma spec drift, oasdiff, Redocly, openapi-typescript; authz/RLS suites; `nexiq-sim` against a local gateway (small k6); admin lint/typecheck/vitest/build + Playwright (Chromium at `/opt/pw-browsers`) against `nexiq-cloud all` + Vite; mobile lint/typecheck/jest/`expo export`; `os/tests/run-all.sh`; `helm template` + kubeconform + actionlint (via `go install`) |
| **CI only** | Docker/buildx images, Trivy, cosign, Flutter analyze/test, kind chart install, compose e2e, Buildroot images, QEMU A/B OTA, EAS |
| **Hardware only** | SoftAP/nmcli on real Wi-Fi chips, KMS player on vc4, video decode per board, watchdog, power yank, U-Boot env on SD, phone provisioning, boot time < 8 s (the checklist is extended every phase) |

**Needs user action:**
- Infrastructure: Kubernetes cluster(s), DNS zones (including the separate non-prod and user-content domains), OIDC trust for GitHub, and a KMS key for OTA signing.
- GitHub: a GitHub App for releases, registration of the self-hosted runner, and repo variables/secrets (`PROD_DEPLOYERS`, `DEV_*`/`STAGING_*`).
- Accounts: Stripe (test + live), an SMTP provider, S3 buckets, Expo/EAS, and Apple and Google developer accounts.
- Hardware: Pi units for bring-up.

## Risks

| Risk | Mitigation |
|---|---|
| Scope (14 phases) | Each phase is shippable. P0–P5 alone give an operable, sellable SaaS console; device work follows |
| Irreversible field decisions (layout, env, PKI, key algorithm) | ADRs frozen in P0; P7 finishes before any unit ships; QEMU A/B mirrors the Pi |
| Nothing has booted on hardware yet | Bring-up now, in parallel; HIL rig; the checklist gates P7 |
| Tenant-isolation regressions | Composite FKs, RLS with tx-local settings, authz matrix, pen test |
| RLS context leaking across pooled connections | Only `set_config(..., true)` inside the tx helper; privileged pool restricted by package boundary; schema lint |
| NOTIFY global commit lock / 8 KB payloads / poolers | Used only as a doorbell (ids only, never from telemetry); dedicated direct listener connection; outbox is the truth; bus interface (NATS later) |
| Reconnect storms, protocol skew with devices in the field | Jittered backoff, `goaway`, PDB; subprotocol negotiation (current + previous major); 20k-socket soak |
| OTA bricking or key compromise | A/B, boot counting, health gate, recovery, auto-halting staged rollouts, KMS/HSM, CRL, anti-rollback |
| Pairing brute force / device theft / SD cloning | 40-bit codes + rate limits, inventory lock, concurrent-session detection |
| Uploaded video Pis can't decode | Server-side renditions plus decoder telemetry |
| SoftAP quirks on phones | Bluetooth setup first (P13, ADR 0018); the setup network with the native `nexiq-wifi` module stays as the fallback |
| No native environment protection on the current GitHub plan | OIDC-scoped prod access, actor allow-list, `staging-verified` digests, prod OTA key in KMS |
| Self-hosted runner (single point of failure / attack surface) | Trusted triggers only (never PRs), documented rebuild, dispatch fallback to hosted runners for dev images |
| Expo SDK 58 still in preview | CI blocks production store builds until GA; internal builds continue |
| Toolchains pinned by Buildroot fall behind upstream support | Renovate regex manager tracks `2026.02.x`; Flutter upgrades are a planned engine+SDK bump |
