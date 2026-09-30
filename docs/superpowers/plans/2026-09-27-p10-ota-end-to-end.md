# P10 — OTA end to end

Master plan: phase P10 (needs P7). Goal: a rollout over a mixed sim/QEMU/hardware fleet auto-halts on
a deliberately broken bundle, and a sideload over the setup network resumes after Wi-Fi is cut.

## Context (what exists after P7–P9)

- **Wire.** `ota_offer`, `ota_cancel` and `ota_state` exist in `devicewire` with schemas and
  fixtures. The cloud stores `ota_state` as telemetry only; the daemon answers every offer
  `failed/unsupported`.
- **Device.** RAUC is built **without D-Bus** (the recovery initramfs runs the same rauc with no bus;
  `os/tests/rauc.sh` forbids `BR2_PACKAGE_RAUC_DBUS`). `system.conf` sets `compatible=
  nexiq-signage-<board>` (ADR 0007), verity bundles only, `min-bundle-version` anti-rollback. nexiqd
  is unprivileged: it asks root to reboot, power off and mark good through flag files in
  `/run/nexiq` watched by systemd path units. The health gate (`agent/health.go`) confirms a trial
  slot after the first frame and reachability; `nexiqd system boot` records a rollback. Nothing
  downloads or installs a bundle.
- **Player.** `OtaScreen` and the setup flow's update step exist and read `state.ota` over SSE, which
  nexiqd would fill from `DataDir/ota.json`; nothing writes it. Terminal phases are not handled.
- **Local API.** The setup API (PIN session) runs only while the setup network is up.

## Decisions

| Topic | Decision |
|---|---|
| Installing | **Through a root unit, not D-Bus** (the spec said godbus): nexiqd writes `/run/nexiq/install` naming a bundle under its own data directory; `nexiq-install.path` starts `nexiqd system install` as root, which checks the path, runs `rauc install` and writes `/run/nexiq/install-status.json`. This keeps RAUC standalone for recovery, needs no new dependency or bus policy, and matches how nexiqd already asks root to reboot and mark good. RAUC still verifies the signature, compatible and minimum version (ADR 0015) |
| Compatible | Per board, as ADR 0007 has it (`nexiq-signage-rpi4_64`). nexiqd reads it from `/etc/rauc/system.conf` and sends it in `hello` (new optional field) with an `ota` capability; the cloud stores it on the device. Only screens that declare both are offered updates |
| Releases | `os_releases`: one bundle per (compatible, version) on a channel (dev, beta, stable). Staff upload it from the platform console (presigned multipart, as media); the worker reads it back for its sha256 and size before it is ready. Yanking withdraws it and cancels its rollouts. `nexiqctl os-release import` registers a bundle from a file, for CI's runner once it has credentials |
| Rollouts | One active per (compatible, channel). Stages of percent (default 1, 10, 50, 100) with a soak time each; a screen is in a stage when `sha256(rollout:device)` falls under the percent, so stages nest and rollouts pick different first screens. Every minute the engine offers the stage to connected, eligible screens (older version, the channel, not yet offered), up to 250 a minute per rollout |
| Eligibility | Inventory screens follow stable. An organization's policy: channel (stable or beta; dev for NEXIQ's own), automatic updates on or off (mandatory rollouts ignore off), and an install window in the screens' local time (else the rollout's). Beta screens also take stable releases |
| Auto-halt | Over the attempts that finished (succeeded, failed, rolled back), once `min_sample` (5) have: a failure rate over 5% or a rollback rate over 2% halts the rollout and withdraws open offers (`ota_cancel`). An unanswered offer is withdrawn after 6 h, not counted; a screen silent for 2 h while installing, rebooting or confirming counts as failed (`timeout`), which is how a bricked unit halts a rollout |
| Delivery | The offer carries sha256 and size. `GET /v1/device/ota/{offer}/bundle` (device access token) checks the offer is the device's and open, and answers 302 to a presigned GET (1 h). nexiqd downloads to `DataDir/ota/<sha256>.raucb` with Range resume and verifies the checksum |
| Device flow | offered → downloading (progress) → verifying → (deferred until the window, or until the player's "Download"/"Later" choice for optional updates) → installing → reboot_pending → reboot → confirming (trial slot, health gate) → succeeded; or failed (with an error code) / rolled_back (the old slot came back) / cancelled. The offer is persisted, so the result after the reboot is reported against it |
| Sideload | On the setup API (PIN session), for a screen that cannot reach the cloud: `POST /v1/ota/uploads {sha256, size, version}` → `{id, chunk_size, received}`; `PUT /v1/ota/uploads/{id}/chunks/{n}` in order (a re-sent chunk is accepted); `GET …/{id}` gives what arrived, so the phone resumes after the network drops; `POST …/install` verifies the whole file and installs it; `GET /v1/ota/status`. Chunks are 4 MiB; the chunk routes get their own read deadline. The phone gets the bundle from `GET /v1/devices/{id}/update` (a presigned link to the latest release for the screen) while it is online |
| Player | `state.ota` gets a defined shape (`phase, version, progress, mandatory, error`), written by nexiqd to `ota.json`. Terminal phases do not take over the screen |
| Admin | Platform: Releases (upload, yank) and Rollouts (create, pause, resume, halt, cancel; counts and rates). Org: an Updates card in Settings (channel, automatic, window) and each screen's OS version, available update, "Update now" and history |
| Mobile | The screen detail shows the version and an update badge, and "Update now" (cloud) or "Update from this phone" (sideload), with live state |

## Tasks (one commit each; CI green throughout)

- [x] **0. Task plan.** This file.
- [x] **1. Cloud: releases, rollouts, attempts.**
  - Status:
    - A rollout at 100% keeps offering to screens that connect later; it completes when a newer
      rollout for the same board family and channel replaces it (or staff cancel it), not on a timer.
    - Silence: an offer never taken up is withdrawn after 6 h (not counted); a screen quiet for 2 h
      while installing, rebooting or confirming is failed (`timeout`) and counts toward halting; one
      waiting for its window is given 48 h.
    - "Update now" (publishers) offers the newest release on the organization's channel as mandatory,
      in the organization's window. The screen page's `download_url` (publishers and up) is how the
      phone gets the bundle for a sideload.
    - `nexiqctl os-release import` registers a bundle from a file (for the runner, once it has the
      cloud's database and bucket credentials).
    - Media's multipart helpers now take a `multipart` descriptor, shared with release uploads. Migration `00020_ota.sql`; `internal/ota` (cohorts,
  version order, halt rule); store; the `ota_tick` engine and `ota_verify_release` job; the gateway's
  `ota_state` handler and bundle endpoint; `hello.compatible`; platform APIs (releases with upload,
  rollouts), org APIs (update policy, a screen's update and history, update now). Tests: cohorts,
  halting on a broken release across simulated screens, cancels, the bundle endpoint's checks.
- [x] **2. Daemon: the OTA agent.**
  - Status:
    - `internal/ota`: one update at a time, persisted in `DataDir/ota/job.json`. Phases as the
      protocol has them; `verifying` is reported. A bundle failing its checksum is fetched again once,
      then the update fails (`checksum_mismatch`). A 410/404 from the bundle endpoint ends it as
      cancelled. Progress goes to the cloud at most every 5 s and to the TV every MiB.
    - Install windows are daily HH:MM ranges in the screen's zone (one ending before it starts runs
      past midnight); "Later" on the TV puts an optional update off 24 h. A sideload ignores the
      window (someone is standing there).
    - After the reboot the job becomes `confirming`; the health gate's result (`slot.Result` for the
      offered version) is reported as `succeeded` or `rolled_back`; no verdict within 30 min is
      `new_slot_not_booted`.
    - The install request is `/run/nexiq/install` (`slot.InstallRequest`), answered in
      `install-status.json`; `nexiqd system install` accepts only a regular `.raucb` directly in
      `/data/nexiq/daemon/ota` (no symlinks) and leaves the rest to RAUC.
    - `NEXIQ_FAKE_OTA=<compatible>` with the fake HAL pretends to install, for development and the
      simulator. `internal/ota` (offer, cancel, window, download with resume and
  progress, install, report, persist); `hal.Updater.Install` through the install request; the fake
  updater for the simulator (a configurable broken version); `hello` compatible and capability;
  `ota.json` for the player and `ota-choice.json`; results after the reboot. Sideload routes on the
  setup API. Tests with the fake cloud.
- [x] **3. OS.**
  - Status: `nexiq-install.path` (enabled by post-build) starts `nexiq-install.service`
    (`nexiqd system install`, root, 1 h timeout) when nexiqd raises `/run/nexiq/install`. RAUC stays
    without D-Bus. Fixtures use a per-board compatible and bootname `B`. The health-gate suite passes
    in Linux; post-build needs GNU sed, so it cannot run on macOS. `nexiq-install.path`/`.service`, `nexiqd system install`, tests in `os/tests`.
  Fixtures with real compatibles and bootnames.
- [x] **4. Player, admin, mobile.**
  - Status:
    - Player: `OtaState.finished`; finished and deferred updates never take over the screen, installing,
      rebooting and confirming always do (the rest only while the screen is idle).
    - Admin: platform Releases (multipart upload through the shared `lib/multipart.ts`, yank) and
      Rollouts (create, pause, resume, halt, cancel, with rates); the organization's Updates card in
      Settings; a Software card on each screen with "Update now" and the last five attempts.
    - Mobile: a Software card in all three device views (`describeUpdate` in `device-format.ts`);
      "Update now" for a connected screen, "Update from this phone" (`update/[id]`, kit-only) for one
      with a download link. `useSideload` downloads while online, checks the setup network is the same
      screen, carries the bundle with `carryBundle` (resumes from what the screen reports) and follows
      the install until the screen restarts. A claimed screen raises its setup network only when asked
      at the TV. Player `state.ota` shape and terminal phases (tests); admin
  Releases, Rollouts, Updates card and screen update panel; mobile update badge, update now and the
  sideload flow (`use-sideload`, tested).
- [x] **5. Docs and end to end.**
  - Status: ADR 0015; `docs/runbooks/ota.md`; the protocol README's OS updates section. The done-when
    is `devicegw/ota_e2e_test.go`: 30 simulated screens take a staged rollout, fetch and check the
    bundle through the gateway, install, restart and roll back; the rollout halts before 100%, the
    screens still downloading are told to stop and get 410 for the bundle, and nothing more is
    offered. The sideload half is the daemon's `TestASideloadResumesAfterTheNetworkDrops` and the
    phone's `carryBundle` and `useSideload` tests. ADR 0015, `docs/runbooks/ota.md`, protocol docs; the done-when as a
  test: a rollout over simulated screens halts on a broken bundle; a sideload resumes after the
  connection drops. QEMU A/B and hardware runs stay on the runner and the bench.
