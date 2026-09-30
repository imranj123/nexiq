# Mobile — screen updates people can follow

## Context

On a screen's page the Software card said "0.0.3 available · Runs 0.0.2" with two buttons, and
nothing else: no release notes, no size, no sign of what an update does, and while one ran only a
"Downloading" meter. A failure showed nothing the person could act on: the device protocol carries
an error code alone, and the reason stayed in the Pi's journal (the first on-hardware installs all
failed on "Failed creating mount path '/mnt/rauc/bundle'", visible only there).

The cloud already has what the phone needs: the release's notes, size and date (`OSRelease`), the
attempt's phase and progress (`UpdateAttempt`), and the screen's history
(`GET /v1/devices/{id}/updates`).

**Decisions made with the owner (2026-09-29):**

- An **update sheet** and **live steps**, rather than everything on the card.
- In this round too: **update history**, **failure reasons on the phone**, and a **fleet-wide
  "updates available"** line.

## Design

- **Software card** (device page): the version available, its size and the first line of its
  notes, opening the update sheet. While an update runs, the card shows the steps live (the page
  polls `GET /v1/devices/{id}/update` every 3 s while one is in progress): Downloading (with
  progress), Checking the download, Installing, Restarting, Checking it works, then Updated, or a
  plain-language failure with Try again.
- **Update sheet** (`device/[id]/update`, a modal stack screen from the kit): NEXIQ OS <version>,
  released <date> · <size>; What's new (the notes, one bullet a line); what will happen ("The
  screen restarts once, in about two minutes. If <version> doesn't start properly it goes back to
  <current> on its own"); Update now; Update from this phone (for a screen that can't reach the
  cloud).
- **Update history** (`device/[id]/updates`): each attempt's version, when, and how it ended
  (updated, failed and why, rolled back, cancelled).
- **Failure reasons** travel with the failure: `ota_state` gains an optional `error` (the reason in
  words, ≤ 300 characters; additive, with a fixture and schema), nexiqd sends the installer's
  reason, the cloud keeps it on the attempt (`ota_attempts.error`, `UpdateAttempt.error`), and the
  phone shows it under a sentence for the code.
- **Fleet** shows "N screens can update to <version>" when any can, opening the first (or the
  list filtered to them). The device list gains `update_available` (the version, or absent),
  computed once per board family per request.
- `src/lib/update-steps.ts`: the steps for a phase, and a sentence for each error code (the
  runbook's table), with jest tests.

## Tasks (one commit each)

- [x] 1. Protocol and daemon: `ota_state.error`, fixture and schema; nexiqd sends the reason. (`a65ee74`)
- [x] 2. Cloud: keep the reason on the attempt (migration), `UpdateAttempt.error`, the devices
  list's `update_available`; spec and clients regenerated. (`79871fb`)
- [x] 3. Mobile: `lib/update-steps.ts` with tests. (`5917618`)
- [x] 4. Mobile: the Software card (live steps, polling) and the update sheet, on Android, iOS and
  web. (`c348dae`)
- [x] 5. Mobile: update history, and Fleet's "updates available". (`33ccef2`, `e383ce9`)
- [x] 6. On the Pi 3 and the Pixel: an update end to end, and a failed one showing its reason.
  Updates 0.0.5 to 0.0.8 went through on hardware; the runs found and fixed RAUC's mount prefix
  (`0746acf`), the version the post-install records (`d1199ea`), and the reason parsing (`f53e1ec`).

## Verification

Go tests and lint (daemon, cloud), the devicewire fixture tests, `npx tsc --noEmit`,
`npx eslint`, `npm test -- --ci`, `node scripts/check-palette-scope.mjs`, and the device run in
task 6 (Android; no iOS build here, which the report says).
