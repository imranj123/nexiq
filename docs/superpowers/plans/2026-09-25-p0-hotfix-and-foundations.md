# P0 — Security Hotfixes & Foundations — Implementation Plan

**Goal:** Close the cross-tenant device takeover and the other critical defects
without changing the wire protocol shipped devices speak, retire the Node dev
shim, and give every component lint/test gates in CI.

**Spec:** `docs/superpowers/specs/2026-09-25-production-platform-design.md` (P0).

## Global constraints

- Wire-compatible with shipped nexiqd builds (query-string credentials still
  accepted; message shapes unchanged). Protocol v1 is P6.
- Test-first for every security fix: a test reproduces the attack and fails
  before the fix.
- `testdb` still fails loudly without `NEXIQ_TEST_DATABASE_URL`.

## Tasks

### Task 1 — Device takeover (cloud) ✅
- [x] `store.AuthenticateDevice` returns an explicit decision (denied / new /
      unclaimed / claimed / released); bootstrap tokens only admit token-less devices.
- [x] Gateway authenticates before upgrading and before any DB write; 401 or 410.
- [x] `UpsertPendingDevice` never touches a device holding a token; shipped
      devices claimable only by their org.
- [x] Claim in one transaction that commits only after `claim_complete` reached
      the device; token no longer returned to the operator.
- [x] One writer per socket, ping/pong, read limits, reconnect-safe session map,
      draining shutdown.
- [x] Tests: `cloud/internal/gateway/takeover_test.go`,
      `cloud/internal/store/device_gateway_test.go`, `cloud/internal/api/devices_security_test.go`.

### Task 2 — Catalog & login (cloud) ✅
- [x] Strip server-owned fields; reject references to other tenants' ids.
- [x] Approvals: pending by default, no self-approval, decided once; publish,
      decide and mesh actions owner-only; templates read-only.
- [x] Uniform login timing (dummy hash); case-insensitive emails (migration 00004).
- [x] Device PATCH: clearable assignments validated per org; content pushed on
      assignment, connect and publish (parity with the retired Node shim).
- [x] Tests: `cloud/internal/api/catalog_security_test.go`.

### Task 3 — Daemon ✅
- [x] Single socket writer; config behind Snapshot/Update; atomic fsync'd writes.
- [x] Credentials in headers; 410/4410 drops a stale token; jittered backoff.
- [x] Remove `/v1/player/claim-token`; verify asset downloads; no path traversal.
- [x] Local API without CORS, method/body limits, input validation.
- [x] Power flags in root-only `/run/nexiq` (units + `os/tests/pkg-nexiqd.sh`).
- [x] First daemon tests (fsutil, config, cache, cloud client, local API, player API, wifi).

### Task 4 — Retire the shim, lint Go ✅
- [x] Delete `cloud/dev-server.mjs`, root `package.json`, dead legacy code, `db.Open`.
- [x] Root `.golangci.yml` (v2); both modules at 0 findings.

### Task 5 — Foundations ✅
- [x] Root `compose.yaml` (Postgres, RustFS S3, Mailpit, stripe-mock, optional cloud),
      `Taskfile.yml`, `.mise.toml`, `.editorconfig`, `.env.example`.
- [x] `.gitattributes` LF rules for units/rules/conf/patch/env/C/SQL; line-endings test.
- [x] Buildroot pinned to `2026.02.3` by tag and commit; builds refuse any other tree.
- [x] Hardened cloud Dockerfile (Go 1.26.8, distroless nonroot).
- [x] `CODEOWNERS`, Renovate, PR/issue templates, ADRs 0001–0010, README.

### Task 6 — App/player/OS lint & test scaffolding ✅
- [x] Admin: ESLint (flat), Prettier, Vitest 5, `lint`/`typecheck`/`test`/`format` scripts.
- [x] Mobile: ESLint (`eslint-config-expo`), `typecheck`, jest-expo, first unit tests.
- [x] Player: deprecation fixes, Dart formatting, committed `pubspec.lock`
      (CI resolves with `--enforce-lockfile`).
- [x] shellcheck clean at warning level (fixed a broken line continuation in
      `os/tests/uboot.sh`); daemon Dockerfile cross-compiles from the vendor tree.

### Task 7 — CI ✅
- [x] `ci.yml`: path-filtered jobs per component (`.github/scripts/changed-components.sh`)
      + `CI OK` aggregator, the one check branch protection requires.
- [x] `security.yml`: gitleaks, Semgrep (diff-aware on PRs), osv-scanner (time-boxed
      exceptions in `osv-scanner.toml`), Trivy, zizmor; CodeQL and dependency review
      gated on `ENABLE_GHAS`.
- [x] `pr-hygiene.yml`: conventional-commit PR titles; area labels for same-repo PRs.
- [x] `image.yml` hardened (read-only token, no persisted credentials, input via env).
- [x] Every tool version pinned in workflow `env` and tracked by a Renovate regex manager.

## Done when

- Every attack vector in `takeover_test.go` fails closed; `go test -race ./...`
  is green in both Go modules; golangci-lint reports 0 issues.
- CI runs lint and tests for every component on each PR, and `ci-ok` gates merges.
- `task dev:deps && task dev:cloud` brings the stack up locally.
