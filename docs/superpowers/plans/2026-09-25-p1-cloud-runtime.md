# P1 — Cloud Runtime & API Framework — Implementation Plan ✅

**Goal:** Turn the cloud into one operable binary with separate `api`, `gateway`
and `worker` roles. Every HTTP route becomes a typed Huma operation with RFC 9457
errors and a committed OpenAPI 3.1 spec, and both apps call it through
generated clients.

**Spec:** `docs/superpowers/specs/2026-09-25-production-platform-design.md` (P1).

## Decisions made while planning

- **The device bus is pulled forward from P6.** `api` and `gateway` run as
  separate Deployments, so the API cannot reach a device socket in-process.
  P1 adds the primitives P6 planned anyway, as a minimal version:
  - A `device_outbox` table carries messages. NOTIFY is only a doorbell, because
    payloads are capped at 8 KB.
  - `device_sessions` records presence, with a fresh `seen_at` meaning online.
  - Senders get a delivery acknowledgement. Commands and claims return 409 when
    the screen is offline, as they do today; nothing queues for offline devices.
- **The wire format is unchanged** for shipped daemons. The gateway adds a
  `goaway` message: old daemons ignore it and reconnect on the 1012 close.
- **Record storage stays schemaless until P5.** The API surface is typed now:
  Go DTOs derived from what both apps already send. Stored documents keep
  unknown fields, and P5's tables sit behind the same contract.
- **Response conventions** (both clients move in this phase):
  - A single resource is returned as the object itself, with no envelope.
  - Collections return `{items, next_cursor}` and accept `?limit=` (default 100,
    max 500) and `?cursor=`. Cursors are opaque keyset tokens.
  - Errors are `application/problem+json` with the RFC 9457 fields plus two
    extensions: a stable `code` and the `request_id`.
- **No CORS.** The admin is served same-origin, embedded in the image. In
  development, Vite proxies `/v1` to the cloud.
- **Deferred:**
  - The `nexiq-media-worker` image target is deferred to P8, when there is a media worker to build.
  - The Vite multi-page split (org/platform/public) is deferred to P4.

## Tasks

### Task 1 — Runtime skeleton
- [x] `internal/config`: typed env config with `_FILE` secrets, per-environment defaults and validation.
- [x] `internal/obs`:
  - slog JSON or text logging.
  - A Prometheus registry.
  - OTel tracing, used only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set.
- [x] `cmd/nexiq-cloud` with subcommands `api | gateway | worker | all | migrate | openapi | version`, each shutting down gracefully.
- [x] Admin listener on `:9090`, which never faces the internet: `/livez`, `/readyz`, `/metrics` and `/debug/pprof`.
- [x] Delete `cmd/server`; update the Dockerfile, Taskfile, compose file and docs.

### Task 2 — Migrations
- [x] Goose `Provider` with the Postgres session locker, so concurrent `migrate` runs are safe.
- [x] River migrations run in `migrate`.
- [x] Nothing migrates at boot. Readiness fails if the schema is behind, and a newer schema (N-1 rollback) is allowed.
- [x] Dev-only `NEXIQ_AUTO_MIGRATE`.
- [x] `testdb` uses the Provider through a migrated template database, so each test gets a fast clone.
- [x] Test: two concurrent `migrate` runs on one fresh database both succeed.

### Task 3 — HTTP middleware (`internal/httpx`)
- [x] Request ID: accept a valid incoming one, or generate one.
- [x] Real client IP, honoured only from `NEXIQ_TRUSTED_PROXIES`.
- [x] Security headers.
- [x] Panic recovery to a problem+json 500.
- [x] Access log.
- [x] Per-route metrics.
- [x] otelhttp.

### Task 4 — Huma API
- [x] `huma.NewError` returns our Problem type; validation errors are 422 with `errors[]`.
- [x] Authentication and role checks as Huma middleware, driven by each operation's security and `roles` metadata.
- [x] Typed DTOs and operations: every current route plus the inventory routes, with existing behaviour kept (P0 security rules included).
- [x] Keyset pagination for records, devices, inventory and workspaces.
- [x] Existing API tests move to the Huma handler; problem+json shapes are tested.

### Task 5 — Abuse controls
- [x] Login throttle in Postgres, keyed per account+IP and per IP; it works across replicas and answers 429 with Retry-After.
- [x] Argon2 concurrency semaphore sized from the memory limit; answers 503 with Retry-After when saturated.
- [x] The claim limiter moves to the same Postgres throttle.

### Task 6 — Device bus and gateway
- [x] Migration adding `device_sessions`, `device_outbox` and an index on the record keyset.
- [x] `internal/devicebus`: `Send`, `SendAndWait`, `Connected` and `Release` over the outbox plus the NOTIFY doorbell. On LISTEN reconnect it sweeps missed messages.
- [x] A newer session on another replica closes the old one (4409).
- [x] Gateway: a writer goroutine per connection with a bounded queue (a slow consumer is disconnected), acknowledged sends, and a `goaway` drain spread over `NEXIQ_GATEWAY_DRAIN`.
- [x] Device `online` is derived from `device_sessions`.
- [x] Daemon honours `goaway` (`reconnect_after_ms`, capped).
- [x] Tests: two gateway hubs plus an API sender. Cover cross-replica delivery, replacement, release, the offline 409, and claim across replicas.

### Task 7 — Worker
- [x] River client and a periodic maintenance job that purges expired sessions, throttle rows, delivered outbox rows and stale device sessions.

### Task 8 — Contract
- [x] `nexiq-cloud openapi` writes the spec, and `protocol/cloud-openapi.yaml` is committed.
- [x] A Go test fails on drift; `-update` regenerates the file.

### Task 9 — Generated clients
- [x] `openapi-typescript` generates `apps/admin/src/api/schema.gen.ts` and `apps/mobile/src/lib/api/schema.gen.ts`.
- [x] `openapi-fetch` replaces both hand-written clients. The exported functions keep their names, so the pages barely change, and error messages come from `detail`.
- [x] Admin: Vite proxy, relative API base.
- [x] CI drift check for the generated types.

### Task 10 — Image and delivery
- [x] Repo-root build context: a Node stage builds the admin, and the Go stage embeds it (`internal/web`, with an SPA fallback and CSP).
- [x] Root `.dockerignore`.
- [x] Compose runs `nexiq-cloud all`.
- [x] CI: spec and type drift checks; the cloud job builds the image target.

## Notes from the implementation

- Migrators poll the advisory lock instead of blocking in it. A waiter
  blocked in a statement holds a snapshot, which `CREATE INDEX CONCURRENTLY`
  waits for: a deadlock Postgres cannot see.
- Sign-in failures are counted per account and address, never per account
  alone, so nobody can lock a victim out from elsewhere. MFA (P3) covers
  distributed guessing.
- The admin's fonts are self-hosted (`@fontsource`), so the embedded app runs
  under a same-origin content security policy. This was planned for P4 and done early.
- Two parts were verified end to end locally:
  - `api`, `gateway` and `worker` running as three processes with the real
    nexiqd: claim, command, gateway drain and reconnect.
  - The embedded admin in headless Chromium: sign-in with no CSP violations.

## Done when

- The OpenAPI drift test and the generated-type drift check pass.
- Problem+json shapes are covered by tests.
- Concurrent migrations are safe.
- `go test -race ./...` is green, and golangci-lint reports 0 issues.
- Both apps lint, typecheck, test and build against the generated types.
- A device claimed through the `api` process is delivered by a separate `gateway` process, verified by a test.
