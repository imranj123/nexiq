# P6 — Device protocol v1, device trust, daemon rebuild

## Context

Today a device connects to `/v1/device/ws` with a self-chosen id (`nexiq-<machine-id>`). It proves
nothing:
- Until it is claimed it presents a `bootstrap:<id>` token.
- It makes up its own 6-digit pairing code.
- The cloud hands it a long-lived bearer token over the socket.

Other problems:
- **Pushed content.** The cloud pushes content (`set_playlist`/`set_layout`) with no versioning and no
  schedules, and nothing reports proof of play (`/v1/reports/plays` is always empty).
- **Daemon.** nexiqd runs as root, with an **unauthenticated local API on 0.0.0.0:8080** that is open
  forever. Its SoftAP has an unknown random PSK and the wrong address (10.42.0.1 vs the phone's
  192.168.4.1). It calls nmcli directly, with no hardware interfaces.
- **Player** polls every 2 s. **Mobile:** the user must join the SoftAP by hand.

P6 replaces all of this with the v1 protocol from the spec:
- P-256 device identity and server-issued pairing codes, QR links and claim intents.
- An ETag'd manifest (schedules included), commands with results, and telemetry.
- Proof of play in monthly partitions, and a daemon rebuilt behind hardware interfaces with a locked-down
  setup API.
- Player on SSE with a QR pairing screen, and a mobile native Wi-Fi join.
- A `nexiq-sim` simulator and end-to-end tests across two gateway replicas.

**User decisions:**
- Replace the legacy wire outright (no `/v1/device/ws`, no `bootstrap:`, no device-made codes; old code
  and tests deleted).
- Build the native mobile Wi-Fi module now, with a manual-join fallback (it can't be compiled in the
  sandbox).

## Decisions

- **Module layout.** `protocol/devicewire/` is a Go module, with the JSON Schemas (2020-12) and fixtures
  inside it (`schemas/`, `fixtures/`) so `go:embed` can reach them. This departs from the spec's
  `protocol/device/`.
  - The cloud and daemon use it via `replace ../protocol/devicewire`. The daemon also vendors it, so the
    Buildroot local build of `daemon/` alone still works.
  - `cloud/Dockerfile` copies the module in before `go mod download`.
- **Schema validation.** `santhosh-tekuri/jsonschema/v6`, in test code only (`devicewire/wiretest`).
  - The module tests every fixture.
  - The cloud and daemon tests validate every frame they actually send.
- **Identity.**
  - Key: ECDSA P-256 in `identity.key` (PKCS#8, 0600).
  - `device_id = lowercase base32(sha256(SPKI))[:20]`.
  - Hello signs `sha256(nonce‖device_id‖host)`.
  - Enrollment: `NEXIQ_DEVICE_ENROLL=tofu` by default; `allowlist` means the unit must be in inventory,
    registered by its public key (read with `nexiqd identity --json`).
- **Access token.** Stateless HMAC (`device_id|exp`), keyed by HKDF of the existing data key, with a 1 h
  TTL. It is issued in `welcome` and refreshed by an `access_token` message. It is used only for
  `GET /v1/device/manifest`.
- **Pairing.**
  - Codes: 8 Crockford characters (40 bits), shown as `XXXX-XXXX`, with a 15 min TTL. Stored hashed in
    `device_pairing` with a 128-bit claim-link token. Issuance is rate-limited.
  - Claims: a claim is a pure database state change, so the 409 `device_offline` error goes away.
  - Inventory lock: a shipped unit can be claimed only by its organization; a retired one never.
- **Claim intents.** The phone mints one online (`POST /v1/claim-intents`, 128-bit, 30 min) before it joins
  the SoftAP. It hands it over in `POST /v1/provision`, the device presents it in `hello`, and the cloud
  binds it inside the welcome transaction.
- **SoftAP.** 192.168.4.1/24 (NM `ipv4.addresses`, shared).
  - Security: WPA2 with a per-device 12-character PSK.
  - Setup PIN: 6 digits, new each setup session, 5 tries then an exponential lockout.
  - Scope: the setup API is bound to `192.168.4.1:8080` only, and is off once provisioned.
  - Hand-off: SSID, PSK and PIN are shown on the TV and in a `nexiq://setup?...` QR.
- **Content.**
  - The cloud sends `manifest_available{version, etag}`; the device fetches `GET /v1/device/manifest`
    (`If-None-Match` → 304).
  - Assets carry `sha256: null` until P8, and the assets endpoint moves to P8.
  - The daemon resolves schedules itself (device beats group; later start wins; timezone, DST, overnight).
- **Commands.** A new `device_commands` table queues them even when the device is offline. The names are
  the spec's set:
  - supported now: reboot, display_power, identify, refresh, clear_cache;
  - answered `unsupported` until later phases: screenshot, upload_logs, factory_reset.
- **Proof of play.** `play_events` is partitioned by month on `started_at`, with RLS forced on the parent
  and on every partition.
  - A daily River job creates partitions 3 months ahead and drops those older than 13 months.
  - Ingest is idempotent on `(device_id, seq, started_at)`, and the gateway acks with `pop_ack`.
- **Presence.** `device_sessions` carry epochs, and `last_seen` is written at most every 5 minutes.
  - Clone detection: a takeover with a different `boot_id` within 5 minutes is a strike; 3 strikes in an
    hour set `clone_suspected_at`, write audit and increment a metric.
- **Expand/contract.** New columns and tables come first (00015/00016). The legacy columns
  `device_token_hash`, `pairing_code`, `online` and old-format device rows are dropped last (00017).

## Tasks (one commit each, pushed after each; every commit keeps CI green)

1. **P6.0 Task plan.**
   - Repo copy of this plan, with a status line per task.
2. **P6.1 `protocol/devicewire`.**
   - Schemas:
     - `defs`, `envelope`, `manifest`;
     - session: `challenge`, `hello`, `welcome`, `access_token`, `goaway`, `error`;
     - pairing: `pairing_code`, `pairing_code_request`, `claimed`, `claim_rejected`, `released`;
     - content and commands: `manifest_available`, `manifest_applied`, `command`, `command_result`;
     - telemetry: `status`, `metrics`, `event`;
     - proof of play: `pop_batch`, `pop_ack`;
     - OTA: `ota_offer`, `ota_cancel`, `ota_state`.
   - Valid and invalid fixtures for each.
   - Go:
     - `Envelope{V, ID(ULID), Type, TS, Re, Payload}`, typed payloads and constants (subprotocol
       `nexiq.v1`, 256 KiB, ping 25 s, deadline 60 s, auth 10 s, close codes 4401/4403/4409/4426/1012);
     - `identity.go` (`DeviceID`, `SignedBytes`, `Verify`);
     - `ulid.go`, `crockford.go` (`NewCode`, `NormalizeCode`: I/L→1, O→0), `wiretest`.
   - `asyncapi.yaml` and `README.md`.
   - Tests: fixtures pass or fail against the schemas, each Go type round-trips with
     `DisallowUnknownFields`, and id vectors.
   - CI: the cloud job lints and tests the module.
3. **P6.2 Cloud schema and trust store (`00015_device_protocol_v1.sql`).**
   - `devices` gains:
     - identity: `public_key`, `board`, `enrolled_at`, `timezone`, `versions`, `slot`;
     - manifest: `manifest_etag`, `manifest_version`, `applied_manifest_version`, `manifest_status`;
     - sessions: `pop_acked_seq`, `session_epoch`, `clone_suspected_at`.
   - `device_sessions` gains `epoch` and `boot_id`.
   - New tables:
     - `device_pairing` (platform only);
     - `claim_intents` and `device_commands`: org tables with RLS and composite FKs.
   - New `store/device_trust.go`: `EnrollDevice`, `IssuePairing`, `ClaimByCode`, `ClaimByLink`,
     `CreateClaimIntent`, `RedeemClaimIntent`, `BeginSession`, `TouchLastSeen`.
   - New `store/device_commands.go`.
   - Tests: TTL, normalization, single use, the inventory lock, retired devices, allowlist mode, and the
     no-org checks.
4. **P6.3 `cloud/internal/devicegw` replaces `gateway`.**
   - `/v1/connect`: the `nexiq.v1` subprotocol, then challenge → hello → welcome within 10 s.
   - Refusals: 4401 bad signature, 4403 retired, 4426 unsupported protocol.
   - Session: the single writer and drain are reused from `gateway/session.go`, and the goaway/1012 drain
     stays.
   - Handlers: `pairing_code_request`, `command_result`, `status`/`metrics`/`event` (into telemetry),
     `ota_state` (logged).
   - Access-token mint and refresh; clone detection.
   - `devicegw/devicetest`: an in-process fake device.
   - devicebus: messages become v1 envelopes, and session epochs are stored.
   - Claim API: `POST /v1/devices/claim {pairing_code | claim_token, name, workspace_id}`.
   - Delete `cloud/internal/gateway/*` and the legacy `store/device_gateway.go` functions. Port the
     takeover and replica tests onto `devicetest`.
   - Clients:
     - admin ClaimDialog takes `XXXX-XXXX`, and mobile `pair.tsx` gets 8 boxes;
     - regenerate the spec and TS clients.
5. **P6.4 Claim intents, commands, inventory keys.**
   - Claim intents: `POST /v1/claim-intents`, `GET /v1/claim-intents/{id}`.
   - Commands:
     - `POST /v1/devices/{id}/commands`, and `GET` for history. The reboot endpoint maps onto it, and the
       old `/command` route is removed.
     - Expiry runs in Maintenance.
   - Inventory registration takes `public_key`.
   - The authz matrix gains the new operations; regenerate the clients.
6. **P6.5 Manifest and notifications.**
   - `cloud/internal/manifest.Build`, with sqlc queries in `sql/queries/manifest.sql`:
     - schedules via `schedule_devices` and via groups (`devices.group_id`);
     - published snapshots, expanded layouts, widgets and assets;
     - the etag is sha256 of canonical JSON.
   - `GET /v1/device/manifest` on the gateway role: 304, 401 for an expired token, 403 while unclaimed.
   - `api/push.go` Pusher becomes Notifier (same hooks, plus `Schedule`):
     - it bumps `manifest_version` and sends `manifest_available` only when the etag changes;
     - on connect, a device whose `hello.manifest_version` differs is notified;
     - `manifest_applied` is recorded;
     - the `set_playlist`/`set_layout` pushes are removed.
7. **P6.6 Proof of play (`00016_play_events.sql`).**
   - `play_events`, partitioned, plus the `play_events_ensure_partitions(months)` and
     `play_events_drop_before(date)` SQL functions. Both apply RLS to each partition.
   - The RLS lint covers relkind `p`.
   - The `pop_batch` handler: deduplicate, update `pop_acked_seq`, send `pop_ack`.
   - River: a daily `PlayPartitions` job.
   - `/v1/reports/plays` gets real queries (from, to, device, playlist, paging).
8. **P6.7 Daemon foundations.**
   - New packages:
     - `internal/identity` (P-256 key; `nexiqd identity --json`);
     - `internal/state` replaces `config`: no token and no `cloud_url` override;
     - `internal/hal` interfaces (Net, Power, Updater stub, Clock);
     - HAL implementations: `hal/netmgr` (nmcli behind a Runner, with a fake; WPA2 AP at 192.168.4.1/24;
       PSK via `passwd-file`), `hal/power` (keeps the flag-file names), `hal/fake`;
     - `internal/sdnotify` (READY, WATCHDOG).
   - Logging: slog JSON to journald.
   - Delete `internal/{wifi,ap,nmcli}`; point `os/tests/pkg-nexiqd.sh` at `hal/power/power.go`.
9. **P6.8 Daemon v1 agent.**
   - `internal/link`:
     - dial `/v1/connect`, challenge/hello, typed dispatch;
     - backoff: jittered 1 s up to 5 min, and 1 h after 4403;
     - goaway handling, refreshing the access token, and requesting a new pairing code when it expires.
   - `internal/manifest` (fetch, then store atomically, then send `manifest_applied`) and
     `internal/schedule` (a pure `Resolve` and `NextChange`, using `time/tzdata`).
   - `internal/pop`:
     - an append-only journal, sequence numbers and an acked marker;
     - batches of at most 500, and a 50 MB cap that raises an event.
   - `internal/playerapi`: SSE `/v1/player/events` (state, program, command, power), `/manifest`, `/pop`,
     `/frame`, `/setup`, `/power`, `/ota`.
   - `internal/agent` orchestrates. `ws://` is refused unless `NEXIQ_ALLOW_INSECURE=1`.
   - Delete `internal/{cloud,pair,config,cache}` and the old `player.go`.
   - Tests:
     - `link` against an httptest cloud that validates every frame;
     - schedule DST tables, pop crash/replay, and SSE.
   - Gates: 70% coverage in CI, plus a vendored build of `daemon/` on its own.
10. **P6.9 Local setup API lockdown.**
    - `internal/setup` replaces `localapi`. It runs only in setup mode, on `192.168.4.1:8080`.
    - Routes:
      - no auth: `GET /v1/info`, `POST /v1/session {pin}`;
      - with the session: `GET /v1/wifi/networks`,
        `POST|GET /v1/provision {wifi, claim_intent, tz, name}`.
    - Provision flow: stop the AP, join, reconnect with the intent. On failure, bring the AP back and
      report `failed`.
    - Rewrite `protocol/local-openapi.yaml`.
11. **P6.10 OS.**
    - `nexiqd.service`: `User=nexiq`, `Type=notify`, `WatchdogSec=30s`, `NoNewPrivileges`, and the AP-bound
      local API environment.
    - `nexiqd.mk`: `NEXIQD_USERS`.
    - Polkit: `select BR2_PACKAGE_POLKIT`, plus
      `usr/share/polkit-1/rules.d/50-nexiq-networkmanager.rules`.
    - tmpfiles ownership; NM keyfiles move to `/data/network/connections`.
    - `channel.env` URLs change to `/v1/connect`.
    - Tests: `pkg-nexiqd.sh` and `release-build.sh` assertions.
12. **P6.11 Player.**
    - Add the `qr` package (pure Dart).
    - The SSE client replaces the pollers; add `postPop` and `postFrame`.
    - Setup screen: AP name, PSK, PIN and a setup QR.
    - Pairing screen: `XXXX-XXXX`, a claim-link QR and a countdown.
    - Play from the SSE `program`, posting pops and the first frame.
    - The daemon drops `/v1/player/state`.
    - Tests: a fake-daemon SSE server test, goldens for setup and pairing, and `tv_flow` updates.
    - `protocol/player-openapi.yaml`.
13. **P6.12 Mobile.**
    - `modules/nexiq-wifi` (Expo module):
      - Kotlin: `WifiNetworkSpecifier` + `bindProcessToNetwork`;
      - Swift: `NEHotspotConfiguration`;
      - a config plugin for the entitlement and local-network usage string;
      - JS fallback: manual join, then polling `/v1/info`.
    - API: setup-API functions and claim intents.
    - `use-pairing` flow:
      1. Credentials, from the deep link or typed in.
      2. Mint an intent while online.
      3. Join the SoftAP.
      4. Enter the PIN.
      5. Choose a Wi-Fi network and provision.
      6. Leave the SoftAP and poll the intent.
      - A code path covers screens that are already online.
    - Routes and views:
      - a `nexiq://setup` route, `provision.tsx`/`pair.tsx` and the iOS mirrors;
      - `parity.ts`.
    - Jest: the hook and the client.
14. **P6.13 Admin.**
    - Claim-link mode: `/claim?c=` on the tenant host; `app.` routes it through the org picker.
    - Screen detail: commands menu, history, and a clone-suspected badge.
    - Inventory form: public-key field.
    - Reports: real plays.
    - MSW and vitest updates.
15. **P6.14 `nexiq-sim`, compose, e2e.**
    - `daemon/cmd/nexiq-sim`: N agents on `hal/fake`; status at `127.0.0.1:7070/devices`; a `sim` Docker
      target; a compose service.
    - Go e2e (`cloud/internal/app/device_e2e_test.go`), with two gateway replicas and the API. The device
      goes through:
      1. enroll;
      2. get a code and be claimed;
      3. publish, then `manifest_available` and a fetch;
      4. send `pop_batch`;
      5. goaway, then reconnect to the other replica and get `pop_ack`;
      6. show up in the plays report.
    - Playwright `claim.spec.ts`: the simulator's code is claimed in the UI and the screen shows online.
16. **P6.15 Load test.**
    - `deploy/load/k6-devices.js` (k6 WebCrypto P-256) and its README.
    - Targets: 10k sockets on staging, and a small Docker run in the sandbox, both through a rolling
      restart.
17. **P6.16 Contract and docs.**
    - Migration `00017`: drop the legacy device auth columns and old-format rows.
    - Delete `protocol/device-gateway.yaml`.
    - ADR 0012 (device protocol v1 and local setup), plus notes in 0005 and 0006.
    - `protocol/README.md` and runbooks: enrollment, clone suspected, partitions, setup troubleshooting.
    - Update the plan status and resume point.

## Critical files

- Cloud:
  - `cloud/internal/devicebus/{bus,gateway}.go`, `cloud/internal/gateway/*` (replaced),
    `cloud/internal/api/{push,devices,inventory,reports}.go`;
  - `cloud/internal/store/device_*.go`, `cloud/internal/jobs/jobs.go`, `cloud/internal/app/assemble.go`,
    and new migrations 00015–00017.
- Daemon: `daemon/cmd/nexiqd/main.go` and `daemon/internal/*`.
- OS: `os/buildroot/package/nexiqd/*`, the rootfs overlay units and channels, and `os/tests/pkg-nexiqd.sh`.
- Clients: `player/lib/{services/daemon.dart,screens/setup_screen.dart}`,
  `apps/mobile/src/lib/{api/index.ts,use-pairing.ts}`, and `apps/admin/src/features/org/{displays,screen-detail}.tsx`.

## Reuse

- **Cloud:**
  - `auth.NewToken`/`HashToken` (claim links and intents);
  - `store.Hit` (rate limits);
  - `ids.New`;
  - `devicebus` outbox, doorbell and presence;
  - `gateway/session.go` writer and drain logic;
  - `fakeLink`;
  - `auditIn`;
  - `store.Content` with sqlc;
  - the Maintenance and periodic-job pattern;
  - testdb.
- **Daemon:**
  - `fsutil.WriteFileAtomic`;
  - the backoff and goaway logic in `cloud/client.go`;
  - nmcli parsing (`splitTerse`, `parseScan`);
  - the power flag-file mechanism.
- **Clients:** the `modules/nexiq-*` Expo module pattern, the M3 kit and `parity.ts`, the admin
  `ClaimDialog`/`useWrite`, and the existing `qr` usage in admin.

## Verification

- **Per commit:**
  - cloud: lint, `sqlc diff`/`vet`, `go test -race ./...` (non-superuser database), spec drift and
    `gen:api`;
  - protocol module tests;
  - daemon: vendor drift, lint, race tests with the 70% gate, an arm64 build, and a vendored build of
    `daemon/` on its own;
  - player: `/root/sdk/flutter/bin/flutter analyze && flutter test`;
  - mobile: tsc, jest, and `expo prebuild` into a scratch copy to inspect the plugin output;
  - admin: vitest and Playwright (with the simulator);
  - `os/tests/run-all.sh`.
- **Whole phase:**
  - `scratchpad/verify/run.sh`, extended with the protocol module and the simulator;
  - compose with the simulator, run by hand;
  - a small k6 run.
- **Needs a device run** (listed in the task plan and carried to P7/P11): Kotlin and Swift compilation,
  a real SoftAP join, nmcli/polkit/NetworkManager and sd_notify on a Pi, and flutter-pi rendering.

## Status

- [x] 0. Task plan
- [x] 1. `protocol/devicewire`
- [x] 2. Cloud schema and trust store
- [x] 3. `devicegw` replaces `gateway`
- [x] 4. Claim intents, commands, inventory keys
- [x] 5. Manifest and notifications
- [x] 6. Proof of play
- [x] 7. Daemon foundations
- [x] 8. Daemon v1 agent. `internal/{link,manifest,assets,schedule,pop,playerapi,agent,sysinfo,state}`,
  and `internal/cloudtest`, a fake cloud that checks every frame against the schemas. The old
  `cloud`, `config`, `cache`, `pair`, `wifi`, `ap` and `nmcli` packages are gone.
  - Deviations: `/v1/player/state` stays, with a legacy `playlist` built from the program, until the
    player moves to SSE (P6.11). A claimed welcome whose manifest version differs from the device's
    triggers a fetch, so the device doesn't rely on `manifest_available` alone. OTA offers are
    answered `failed`/`unsupported` until P10.
  - Coverage: 81% across packages (CI gate 70%).
  - Smoke-tested against a real `nexiq-cloud all` (enroll, code, claim, manifest applied, play
    stored and acked).
- [x] 9. Local setup API lockdown. `internal/setup` ships in the same commit as 8.
  - The setup network: `NEXIQ-XXXX`, a 12-character PSK kept in state, and a 6-digit PIN new each
    time. It comes up after a 20 s grace when a never-provisioned screen can't reach the cloud, or
    on request from the TV (`POST /v1/player/network-setup`).
  - Provisioning: a failed join or no welcome within 2 min brings the network back with the same
    PIN and sessions. The request refuses unknown fields, so there is no cloud override.
  - `protocol/local-openapi.yaml` is rewritten.
- [x] 10. OS. `nexiqd.service` runs as `nexiq`, with `Type=notify`, `WatchdogSec=30s`,
  `NoNewPrivileges` and the other `Protect*` settings, and the setup API bound to 192.168.4.1:8080.
  - `nexiqd.mk` creates the user. `Config.in` selects polkit (with its toolchain dependencies), and
    `50-nexiq-networkmanager.rules` lets only `nexiq` use NetworkManager.
  - The channels point at `/v1/connect`. Hardware check 11 covers the setup network.
  - Deviation: NetworkManager's keyfiles stay in `/data/nexiq/network-connections`. NM refuses
    keyfiles root doesn't own, so nexiqd moves instead, to its own `/data/nexiq/daemon`
    (tmpfiles `d` + `Z`).
  - Follow-up for P7 hardening: polkit ships `pkexec` setuid. It can't simply be deleted, because
    makedevs fails on a missing file; strip the bit in a post-fakeroot script.
- [x] 11. Player. `DaemonService` follows the SSE stream (with reconnect) instead of polling, and a
  `Program` model turns targets into the slides the existing widgets draw.
  - Screens:
    - Setup shows the setup network (SSID, passphrase, PIN and a `nexiq://setup` QR code), then an
      add-display step with the claim-link QR code, the code and a countdown.
    - Standby shows the pairing screen while the display is unclaimed.
    - Settings gains "Set Up Wi-Fi Again". Identify shows a banner, and display off blanks the
      screen.
  - Reporting: plays are posted every 30 s, and the first frame is reported.
  - The daemon drops `/v1/player/state` and its legacy playlist. `protocol/player-openapi.yaml`
    documents the loopback API.
  - Tests:
    - A fake-daemon SSE server test, program conversion, and widget tests.
    - Goldens `pairing.png` and `setup_network.png`. Both QR codes decode to the expected URLs.
  - Also fixed: `TvStage` shared row GlobalKeys between the outgoing and incoming step.
- [x] 12. Mobile.
  - `modules/nexiq-wifi`: Kotlin `WifiNetworkSpecifier` plus `bindProcessToNetwork`, and Swift
    `NEHotspotConfiguration`. Its config plugin adds the Hotspot entitlement, the Local Network
    string and `NSAllowsLocalNetworking`, verified with `expo config --type introspect`.
  - `lib/api`: the setup API client (`LocalError` carries the problem code and `Retry-After`), and
    claim intents.
  - `usePairing` runs connect → wifi → joining → done, with the pair-by-code fallback. The TV's
    `nexiq://setup` QR code opens `/add-screen` through `+native-intent.tsx`.
  - Both add-screen sheets gain a Connect step, signal is now 0–100, and the Android code length is
    fixed at 8. The old `provision` screen is gone.
  - Jest: the hook and the setup client. `test-renderer` was added, which RNTL 14 needs.
  - Deviations:
    - Android cleartext is still app-wide; limiting it to 192.168.4.1 is P11, with store
      readiness.
    - The native Kotlin and Swift code is unverified until an EAS build and a device run.
- [x] 13. Admin.
  - Claim link:
    - `app./claim?c=` asks which organization adds the screen and hands the link through the
      hand-off, which honours a same-origin `next`.
    - `<slug>./claim?c=` opens the add-screen dialog in link mode (`claim_token`, no code).
  - Screen detail:
    - Identify, command history, a clone-suspicion alert with "Mark as checked" (new
      `DELETE /v1/devices/{id}/clone-suspicion`, admin, audited).
    - Hardware, software versions and content state.
    - Health reads the v1 status and metrics telemetry.
  - Cloud: `Device` now carries `board`, `versions`, `manifest_version`,
    `applied_manifest_version`, `manifest_status` and `clone_suspected_at`.
  - Inventory registration takes the public key. Reports gain a day, week or month period, with
    the "until proof of play ships" wording gone.
  - Tests: vitest for the claim link, the hand-off `next`, and screen detail; a Go test for clone
    suspicion shown and cleared.
- [x] 14. `nexiq-sim`, compose, e2e.
  - `daemon/cmd/nexiq-sim`: N real agents on `hal/fake`, each with its own key and state under
    `-data`. Status at `GET /devices` (code, claim link, claimed, playing), and each screen's player
    API at `/screens/{i}/`. Plays are recorded per slide, so reports fill.
  - Packaging: a `sim` target in `daemon/Dockerfile` (distroless, built for the host platform), the
    compose `sim` service (profile `app`, `NEXIQ_SIM_SCREENS`), and `task dev:sim`.
  - Go e2e `cloud/internal/app/device_e2e_test.go`: an API process and two gateway replicas on one
    database. The screen enrolls on A, is claimed by code through the API, gets
    `manifest_available` once a published playlist is assigned, fetches it and reports it applied,
    and has a play acked. A drains with `goaway`; the screen welcomes claimed on B, a second play
    is acked there, and both show in the plays report.
  - Playwright `claim.spec.ts` builds and starts the simulator, adds its screen in the console by
    code, sees it online, and checks the screen heard the claim. The CI e2e job now also runs on
    daemon changes.
- [x] 15. Load test. `deploy/load/k6-devices.js`.
  - What each simulated screen does: WebCrypto P-256 keys, the real hello proof (DER signature over
    the digest's preimage), enrollment, a pairing code, periodic `metrics`.
  - How it reconnects: it follows `goaway` to the next URL, or backs off after a drop.
  - Thresholds: every screen welcomed, handshake p95 < 2 s, reconnect p95 < 10 s, no refusals,
    drops ≤ 1%.
  - How to run it: `task test:load` (k6 2.3.0 image, pinned for Renovate), and the README covers
    the staging procedure and cleanup.
  - Sandbox results: two replicas rolled one after the other, up to 2,000 screens, with 0 drops and
    handshake p95 23 ms. A SIGKILL control run fails the drop threshold, as it should.
  - The 10k staging run waits for a staging cluster.
- [x] 16. Contract migration and docs.
  - Migration `00017_device_legacy_contract.sql` drops `device_token_hash`, `pairing_code` (and its
    index) and `online`, and the old daemon's self-named rows. Keyless `dev_` inventory records
    stay. The store no longer touches those columns, and the sqlc models are regenerated.
    `TestLegacyDeviceContract` covers it.
  - Deviation: expand and contract ship together, allowed only because nothing was deployed. The
    migration's comment records the N-1 rule for later.
  - `protocol/device-gateway.yaml` is deleted. `protocol/README.md` indexes the four contracts and
    how each is checked and changed.
  - ADR 0012 (device protocol v1 and local setup), with P6 implementation notes in 0005 and 0006.
  - Runbooks in `docs/runbooks/`: enrollment, clone suspected, play event partitions, and screen
    setup. The README's setup and security sections are rewritten.

**P6 is complete.** What still needs hardware or store builds is listed below.

### Needs a device run

Carried to P7 (hardware bring-up) and P11 (mobile store readiness):

- The `nexiq-wifi` Kotlin and Swift code, first compiled by an EAS build.
- A real SoftAP join from a phone.
- nmcli, polkit and NetworkManager as the `nexiq` user on a Pi.
- `sd_notify` and the watchdog under systemd.
- flutter-pi rendering of the QR and pairing screens.
