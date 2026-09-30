# NEXIQ AUTHORITATIVE STACK VERIFICATION

**Repository:** `brother-nexiq`  
**Execution date:** 2026-09-29  
**Host:** WSL2 (Ubuntu on Windows) + Windows npm for Admin re-check  
**Logs:** [`scripts/verify-batch2-logs/`](../scripts/verify-batch2-logs/) (from [`scripts/verify-batch2.sh`](../scripts/verify-batch2.sh))  
**Rules:** Verification only — no application fixes applied in this batch.

---

## Environment

| Tool | Expected | Observed | Status |
|------|----------|----------|--------|
| Go | 1.26.8 | go1.26.8 (mise) | **PASS** |
| Node | 22 | v22.23.3 (mise in WSL) | **PASS** |
| npm | (with Node 22) | 10.9.9 (WSL) | **PASS** |
| Task | 3 | 3.53.1 (mise) | **PASS** |
| Flutter | 3.29.2-stable | 3.29.2-stable (mise) | **PASS** |
| Dart | (with Flutter) | 3.7.2 | **PASS** |
| sqlc | v1.31.1 (CI) | v1.31.1 via `go install` | **PASS** (installed in WSL) |
| Docker | Engine + Compose v2 | 29.1.3 client; **compose plugin missing**; **daemon permission denied** | **BLOCKED — configuration** |
| PostgreSQL client | psql | **MISSING** (apt install timed out / sudo) | **BLOCKED — environment** |
| ffmpeg | for cloud media tests | **MISSING** (same) | **BLOCKED — environment** |
| gcc / CGO | for `go test -race` | **MISSING** | **FAIL — configuration** (tests ran without `-race`; CI uses `-race`) |
| mise | prescribed | Installed to `~/.local/bin` during batch | **PASS** |
| Git (WSL on `/mnt/c/...`) | tracked repo | **Not a git repository** from WSL mount | **FAIL — configuration** (OS tests, `git diff` after sqlc) |

**Windows host Node:** v24.19.0 (not used for WSL Go stack). Admin re-run used Windows npm (see Admin section).

**Required manual steps to unblock Docker/Postgres/ffmpeg:**

1. Enable **Docker Desktop → WSL integration** for this distro; ensure user in `docker` group or socket accessible.
2. Install **docker-compose-v2** (or Docker Desktop compose plugin): `sudo apt-get install docker-compose-v2`.
3. `sudo apt-get install postgresql-client ffmpeg build-essential` (for psql, ffmpeg, and `-race`).
4. Prefer cloning or running verification from a **Linux-native git checkout** (not only `/mnt/c/...`) so OS tests and `git diff` behave like CI.

---

## Database

**Status: BLOCKED — environment**

- `task dev:deps` → **BLOCKED** (docker compose unavailable / daemon not reachable). Log: `phase2-deps.txt`.
- `task dev:migrate` → **NOT RUN** (Postgres not on `:5433`). Log: `phase3-migrate.txt`.
- Migration **00028** (`00028_schedule_layout_target.sql`) **not applied on this machine** — cannot confirm XOR/FK/playlist compatibility live.

**Static review (source):** migration file defines `layout_id`, `schedules_playlist_or_layout` CHECK, `schedules_layout_fkey` — unchanged from prior acceptance doc.

---

## SQLC

**Status: PARTIAL PASS — configuration**

- `sqlc generate`, `sqlc diff`, `sqlc vet` executed from `cloud/` with mise Go PATH. Log: `phase4-sqlc.txt` (no diff/vet errors captured in log body before git noise).
- `git diff --stat` after generate → **BLOCKED** (WSL path not a git repo). **NOT RUN** for committed drift check on this host.

CI equivalent: `sqlc diff` + `sqlc vet` in [`.github/workflows/ci.yml`](../.github/workflows/ci.yml).

---

## Cloud

**Status: FAIL — application (compile) + BLOCKED (integration tests)**

| Check | Result |
|-------|--------|
| `task test:cloud` | **NOT RUN** (no Postgres) |
| `go test ./internal/api/` (OpenAPI spec test) | **FAIL — build** |
| Full `go test ./...` | **NOT RUN** |

**Build failure (blocks all cloud tests including NEXIQ core):**

- **Package:** `cloud/internal/api`
- **File:** `internal/api/menu_csv.go` (lines ~163, ~190)
- **Error:** `cannot use afterAt (type time.Time) as *time.Time` and `afterID (string) as *string` in struct literals — likely **sqlc/API type drift** after query generation changes.
- **Severity:** **Production-blocking** for cloud build and CSV import path.

**Named tests:** **NOT RUN** on this host (Postgres + compile):  
`TestNEXIQCoreMenuToScreenManifest`, `TestNEXIQCoreFlowSafetyCases`, `TestScheduleLayoutTarget`, `TestLayoutScheduleOvernight`, `TestAMenuPublishesTheProductTheScreenShows`, `TestMenuCSVImport*`, scope/device tests, `TestCommittedSpecMatchesTheCode`.

---

## Daemon

**Status: PASS** (without `-race`, matching local workaround)

- Command: `go test -count=1 ./...` in `daemon/` (Task `test:daemon` fails without CGO for `-race`).
- Log: `phase7-daemon.txt` — all packages **ok** (schedule, agent, link, manifest, nexiq-sim, etc.).

---

## Protocol

**Status: FAIL — application**

- Command: `go test -count=1 ./...` in `protocol/devicewire/` (no `-race`). Log: `phase5-protocol.txt`.

| Test | File | Error | Classification | Severity |
|------|------|-------|----------------|----------|
| `TestCommandsAndPhasesMatchTheSchemas` | `devicewire_test.go:242` | Frame with `command.name: "key"` rejected — not in schema enum (`reboot`, `display_power`, … `clear_cache`, …) | **FAIL — application** (schema vs code/fixtures drift) | **High** (remote key commands) |

Other devicewire tests in that run did not complete suite (**FAIL** at first failure).

---

## Flutter

**Status: FAIL — test** (mostly pass)

- `flutter analyze`: 1 warning, 1 info (non-blocking). Log: `phase8-player.txt`.
- `flutter test`: **75 passed, 1 failed**.

| Test | File | Error | Classification | Severity |
|------|------|-------|----------------|----------|
| `device setup shows the setup network, its PIN and a QR code` | `player/test/setup_network_test.dart:52` | Golden `goldens/setup_network.png` — **3.40%** pixel diff | **FAIL — test** (golden; likely font/env on WSL/amd64) | **Low** for menu/NEXIQ core (Mr Burger not touched) |

**MenuBoard / sold-out:** `menu_board_test.dart` ran in suite (included in pass count before failure). No MenuBoard code changes in this batch.

---

## OS

**Status: FAIL — configuration**

- `task test:os` → 632 assertions, **4 suites failing**. Log: `phase9-os.txt`.

| Suite | Cause | Classification |
|-------|--------|----------------|
| `image-layout.sh` | `assets/brand/boot-splash.png` not tracked by git | **FAIL — configuration** (WSL `/mnt/c` not a git checkout) |
| `line-endings.sh` | `git check-attr eol` empty | **FAIL — configuration** |
| `pkg-nexiqd.sh` | daemon paths not tracked | **FAIL — configuration** |
| `pkg-player.sh` | player paths not tracked | **FAIL — configuration** |

On CI (ubuntu + full git), these suites are expected to pass.

---

## E2E

**Status: NOT RUN**

- Requires Postgres, Playwright, ffmpeg, and embedded cloud (`npm run e2e`). Blocked by Docker/Postgres/ffmpeg on this host.
- `task test:e2e` not executed.

---

## Admin

**Status: FAIL — test** (WSL typecheck **PASS**; Windows vitest regression)

| Check | Host | Result |
|-------|------|--------|
| `npm run typecheck` | WSL (mise Node 22) | **PASS** — `phase11-admin-tsc.txt` |
| `npm test` | WSL | **NOT RUN** (full suite) |
| `npm test` | Windows | **FAIL — 2 failed, 147 passed** (149 total) — see below |

**Prior baseline (2026-09-29 earlier):** 149/149 PASS on Windows. Re-run during this batch reported **2 failures** — capture test names from local `npm test` output before fix batch (not fixed here).

---

## Mobile

**Status: PASS** (WSL typecheck; Windows baseline unchanged)

| Check | Host | Result |
|-------|------|--------|
| `npm run typecheck` | WSL | **PASS** — `phase11-mobile-tsc.txt` |
| `npm test` | Windows (prior acceptance) | **PASS** — 96/96 (not re-run in WSL this batch) |

---

## OpenAPI

**Status: FAIL — application (compile blocked spec test)**

- `TestCommittedSpecMatchesTheCode` in `cloud/internal/api` → **did not run**; package **failed to compile** (`menu_csv.go` errors above).
- **NOT RUN:** byte-for-byte YAML regen check.

---

## Full Matrix

| Suite | Result |
|-------|--------|
| `task dev:deps` / migrate | **BLOCKED** |
| sqlc diff/vet | **PARTIAL PASS** (vet/diff ran; git diff N/A) |
| protocol/devicewire | **FAIL** |
| cloud `go test ./...` | **BLOCKED + compile FAIL** |
| daemon tests | **PASS** (no race) |
| player tests | **FAIL** (1 golden) |
| OS tests | **FAIL** (git mount) |
| `task test:e2e` | **NOT RUN** |
| Admin vitest (Windows) | **FAIL** (2 tests) |
| Mobile jest | **NOT RE-RUN** (prior PASS) |

**Overall authoritative stack:** **NOT VERIFIED** — Postgres/cloud integration and cloud compile block the authoritative path.

---

## Actual Failures

1. **Cloud compile** — `menu_csv.go` pointer/type mismatch (**FAIL — application**, production-blocking).
2. **Protocol** — `TestCommandsAndPhasesMatchTheSchemas` / `key` command vs schema (**FAIL — application**, high).
3. **Flutter golden** — `setup_network_test.dart` (**FAIL — test**, low for menu parity).
4. **OS git suites** — four scripts (**FAIL — configuration**, WSL `/mnt/c` checkout).
5. **Admin vitest** — 2 tests on Windows re-run (**FAIL — test** or **application** — identify by name in CI/local log).

No fixes applied in this batch.

---

## Environment Blockers

- Docker Compose plugin missing; Docker daemon **permission denied** in WSL.
- Postgres `:5433` never started → no migrate, no `test:cloud`, no E2E DB.
- `psql`, `ffmpeg`, `gcc` not installed (sudo timeout).
- WSL working copy on `/mnt/c/...` not visible as git repo to Linux git.
- `go test -race` disabled locally (CI parity gap).

---

## Production Blockers

1. **Cloud does not compile** (`menu_csv.go`) — blocks API, CSV, OpenAPI spec test, all integration tests.
2. **Devicewire schema** rejects `key` command — protocol/remote control drift.
3. **Unverified** migration 00028 on real Postgres and **unverified** NEXIQ core cloud e2e (Postgres blocked).
4. **Unverified** ffmpeg/media worker tests and **unverified** E2E Playwright path.
5. Admin test regression (2 failures) — must be triaged before release.

---

## Recommended FIX BATCH

1. Fix **`menu_csv.go` / sqlc types** so `cloud` builds and `TestCommittedSpecMatchesTheCode` runs.
2. Align **devicewire command schema** with `key` (or update fixtures/tests) — run `protocol/devicewire` tests with `-race` on CI-like Linux.
3. **Unblock WSL dev stack:** Docker Desktop integration, compose v2, psql, ffmpeg, `build-essential`; run `task dev:deps`, `task dev:migrate`, verify **00028** via psql.
4. Re-run **`task test:cloud`** and NEXIQ-named integration tests on Postgres.
5. Re-run **`task test:e2e`** (or CI `npm run e2e`) after cloud green.
6. Run verification from **native git clone** (or fix `/mnt/c` git) and re-run **`task test:os`**.
7. Update or re-baseline **player golden** `setup_network.png` on amd64/WSL if intentional.
8. Triage **Admin 2 vitest failures** (compare to 149/149 baseline).
9. Document **local parity script** (mise + sqlc v1.31.1 + ports 5433 + race) matching CI.
10. Full sign-off: `task test` + `task test:player` + optional `test:e2e` on clean Linux agent.

---

## End-to-end flows (A–J)

| Flow | Status | Evidence |
|------|--------|----------|
| A Basic menu → manifest | **BLOCKED** | Cloud compile + no Postgres |
| B Sold out | **BLOCKED** | Cloud tests not run; player MenuBoard unit in pass set |
| C CSV | **FAIL — application** | Cloud compile in `menu_csv.go` |
| D Multiple menus | **BLOCKED** | Cloud not run |
| E All day | **BLOCKED** | Cloud not run |
| F Daypart | **PARTIAL** | Daemon schedule tests **PASS** |
| G Overnight | **PARTIAL** | Daemon schedule tests **PASS**; cloud overnight test **NOT RUN** |
| H Idempotency | **NOT RUN** | Cloud/Admin e2e not run this batch |
| I Stale daypart | **NOT RUN** | Cloud not run |
| J Offline/LKG | **PARTIAL** | Daemon agent/assets/link tests **PASS**; full disconnect **NOT RUN** |

---

## Production readiness (read-only)

| Area | Verdict |
|------|---------|
| Auth/RBAC (cloud) | **REQUIRES FIXES** — not tested (compile/DB) |
| Migrations 00028 | **BLOCKED** — not applied here |
| OpenAPI sync | **REQUIRES FIXES** — spec test not reached |
| Device protocol | **REQUIRES FIXES** — schema test failed |
| Media pipeline | **BLOCKED** — ffmpeg + cloud tests |
| Daemon/player unit | **READY** (daemon pass; player 1 golden fail) |
| Admin/Mobile TS | **PARTIAL** — typecheck pass; Admin 2 vitest fail |
| Deploy docs | **READY** (docs present; not executed) |

**Production-ready:** **NO** — fix compile + protocol + run cloud integration on Postgres before go-live.
