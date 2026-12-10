# NEXIQ OS: what stands between it and a sale — implementation plan

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

## Overview

A review on 2026-10-23 named six gaps before the OS can be sold: verified boot, rollback
protection, hardware proof, production keys, boot speed, and fleet and compliance work. This plan
closes what the repository can close, and turns what it can't (hardware, OTP, the key ceremony)
into runbooks with scripts, so that a person with the hardware can do it in one sitting and
record the result. It also builds the menu designs approved on the design canvas (Round 5) into
the shell.

Nothing here makes a security claim before it is true. Where a step needs hardware, the plan says
so, and the status line stays open until a recorded run closes it.

## Where things stand (checked in the repository, 2026-10-23)

| Gap | Already there | Missing |
|---|---|---|
| Verified boot | `os/verified-boot/` builds and checks a signed FIT and a dm-verity root offline (ADR 0019) | Wiring into a CM5 build, U-Boot policy, the Pi boot-image signature, recovery; any hardware run |
| Rollback protection | RAUC refuses bundles older than the running version (`min-bundle-version`); the OS version is authenticated in the signed initramfs | A floor that survives storage access (a counter checked at boot); the daemon downloads an older offer before RAUC refuses it |
| Hardware proof | A Pi 3 B+ boots and takes OTA; `os/tests/hardware-checklist.md` | Power cut during install, watchdog, secure-element policy, OTP: all untested |
| Production keys | Release builds stop without a keyring on purpose | The root ceremony and `keyring.pem` |
| Boot speed | An 8 s budget in `os/README.md` | Any measurement |
| Fleet | Staged rollouts, automatic halt on failure or rollback rates, pause, resume, cancel, yank | A fleet-wide freeze that stops every rollout and offer at once |
| Compliance | Cloud images: SBOM, SLSA provenance, Trivy; source: osv-scanner; OS: Buildroot `legal-info` | An OS SBOM, an OS CVE scan, a vulnerability-handling process, the CRA, FCC and CE files |

## Decisions

- **Installs keep today's floor; boots get a second one.** RAUC's `min-bundle-version` (the
  running version) already refuses older bundles on every install path. On top of it, each release
  carries a `security_epoch`, and the verified boot chain refuses a root whose epoch is below a
  monotonic counter. Operations can still roll back between versions of the same epoch, as a new
  signed bundle with a higher version; a release that fixes a vulnerability bumps the epoch and
  closes the door behind it. Recorded in ADR 0027.
- **The counter is the ATECC608's counter 1**, raised by root only after a confirmed boot. Boards
  without the chip (Pi 3, Pi 4 development units) have the install floor only, and the docs say so.
- **Boot target: the repository's existing 8 s, power-on to content,** on every board. Measured in
  stages from systemd's timestamps and the shell's own marks (`nexiqd boot-report`), with a
  stopwatch for the firmware and U-Boot.

## Tasks

Each task is one commit. Checks per area are in the root `AGENTS.md`.

### Phase A — Rollback protection

**Correction (2026-10-23):** the review's "no rollback protection" overstated it. Installs are
already floored: `post-build.sh` writes RAUC's `min-bundle-version` as the running version, so
`rauc install` (from the cloud, a phone or a USB stick) refuses anything older, and `os/tests/rauc.sh`
and the QEMU A/B test check it. Two gaps remain:

1. The floor lives in the root it protects. Someone with storage access can write an old image
   straight to a slot, past RAUC. Only a check inside the verified boot chain, against a counter
   that can't go down, stops that, so it lands with Phase D.
2. The daemon downloads an older offer before RAUC refuses it (`ErrNotNewer` exists but is unused).

- [x] **A1: ADR 0027, a security epoch and a monotonic floor.** *Done.* Every release carries an integer
  `security_epoch` (os-release, the signed slot metadata and the bundle manifest). The verified
  initramfs refuses a root whose epoch is below the floor, and the bootloader falls back. On CM5
  production boards the floor is the ATECC608's monotonic counter 1. Root raises it after a
  confirmed boot of a higher epoch, never before. Boards without the chip keep the install floor
  only, and the docs say so. Threat model: the counter is a new asset. *Size:* S.
- [x] **A2: `nexiq-se counter` and `raise-counter N`.** *Done:* `secure-element.sh` covers it. It refuses to decrease and needs the configuration
  zone locked. *Accept:* builds in the OS image; a host test with a fake CryptoAuthLib covers the
  refusals. *Size:* S.
- [x] **A3: The epoch in releases, and the raise after confirm.** *Done:* `os/security/epoch`,
  `NEXIQ_SECURITY_EPOCH` in os-release, `System.RaiseFloor`. Deviation: not in the RAUC manifest
  (nothing reads it there yet). `post-build.sh` stamps
  `NEXIQ_SECURITY_EPOCH`; `mkbundle.sh` and `mk-slot.py` carry it into signed metadata.
  `nexiqd system confirm` raises the counter when the confirmed slot's epoch is higher; a failed
  raise is logged and retried, never blocking the confirm. *Accept:* Go tests with a fake counter;
  `os/tests/rauc.sh`. *Size:* M.
- [x] **A4: The daemon refuses an older offer before downloading.** *Done:* `ota/floor.go` compares as
  RAUC does (semver; a 0.0.0 pre-release sets no floor); refusal reports `not_newer`. It uses `ErrNotNewer`, which
  is already in the protocol's codes. *Accept:* table tests. *Size:* XS.
- [x] **A5: The initramfs check.** *Done:* `check_floor`; all 15 verified-boot tests pass with the
  pinned U-Boot 2026.01 tools (built in a container), none skipped. `os/verified-boot/init` reads the floor and refuses a lower epoch
  (restart, so U-Boot falls back). *Accept:* `init_test.py` with the counter faked. On hardware with
  Phase D. *Size:* S.

### Phase B — Boot speed

- [x] **B1: Boot markers and `nexiqd boot-report`.** *Done (on the device):* the shell marks its first frame
  and first content in `/run/nexiq-shell`; `internal/boottime`. Deviation: fleet reporting moves to B1b. The splash records its first frame, the shell
  records its first content frame (monotonic clock), and a small tool prints the four stages with
  `systemd-analyze`, kernel timestamps and the markers, as text or JSON. The daemon sends the
  report with its first heartbeat after a boot, so the fleet can be watched as well as one bench
  unit. *Accept:* a host test against recorded fixtures; the shell test for the marker. *Size:* M.
- [x] **B2: Stopwatch procedure and the budget.** *Done:* checklist check 5.
- [ ] **B1b: Boot stages in the heartbeat.** An additive `boot` object in the device status (schema,
  fixture, cloud storage), sent once a boot, so a fleet's boot times can be watched. *Size:* M. `os/tests/hardware-checklist.md` check 5 rewritten
  around the report and a phone-camera stopwatch (240 fps video of the power LED and the screen),
  with the 10 s and 15 s targets; `os/README.md` table updated as runs land. *Size:* XS.

### Checkpoint 1 — Rollback and boot timing on the bench

- [ ] A Pi 3 B+ refuses an older offer before downloading it; `rauc install` of an older bundle is refused (already true).
- [ ] One recorded boot report and one stopwatch time per available board.

### Phase C — Supply chain and compliance

- [x] **C1: OS SBOM.** *Done:* `build.sh <board> sbom`; `sbom-kernel.py` gives the custom Pi kernel its real
  version after a build. 143 components (65 shipped) for `rpi3_64_os1`. CycloneDX from Buildroot's `show-info` and `utils/generate-cyclonedx`,
  attached to every `device-v*` release next to the `legal-info` manifest. *Accept:* the workflow
  produces a valid CycloneDX 1.6 file; a fixture test checks the nexiq packages and the kernel are
  listed with versions. *Size:* S.
- [x] **C2: OS CVE scan.** *Done:* `os/security/cve-scan.py` runs Grype (CPE matching) on what ships,
  honours CVEs Buildroot patched and dated waivers; releases fail, other builds warn; weekly on the
  latest release. Deviation: Grype rather than Trivy, because Buildroot's SBOM has CPEs, not purls.
- [ ] **C2b: Clear today's criticals.** The first real scan (`rpi3_64_os1`, 2026-10-23) found 15
  critical findings without a waiver: libcurl 8.20.0 (fixed in 8.21.0), libopenssl 3.6.2 (3.6.4),
  U-Boot 2026.01 (2026.04), FFmpeg 6.1.5, gst1-plugins-good 1.24.13 and GLib 2.86.5. Buildroot
  2026.02.3 is already the newest LTS point release, so bump these packages in the external tree
  (or take 2026.02.4 when it lands), rebuild, and rescan. The kernel is scanned only after a
  build. *Size:* M.
- [x] **C3: Vulnerability handling and the CRA.** *Done:* `docs/security/vulnerability-handling.md`. `docs/security/vulnerability-handling.md`: intake
  (security.txt, security@), triage SLAs by severity, fixing and the epoch bump, coordinated
  disclosure, the support period, and the CRA's reporting duties (an early warning within 24 hours
  of becoming aware of an actively exploited vulnerability, a notification within 72 hours, a final
  report within 14 days of a fix, through ENISA's single reporting platform; these duties apply
  from 11 September 2026). *Size:* S.
- [x] **C4: Certification file.** *Done:* `docs/compliance/README.md`. Deviation: radio equipment is
  covered for safety and EMC by RED itself, so LVD and the EMC directive are not listed alongside it. `docs/compliance/`: what applies and what is evidence for each.
  - CE: RED (radio, with the cybersecurity requirements of article 3.3 d, e and f through EN 18031),
    EMC, LVD and RoHS.
  - FCC: Part 15 subpart B for the board, plus the radio module's grant.
  - CRA: from December 2027.

  The SBOM, the update process and the vulnerability process are cross-referenced as evidence.
  Lab testing stays a launch item. *Size:* S.
- [x] **C5: Fleet-wide OTA freeze.** *Done:* `PUT/DELETE /v1/platform/ota-freeze` (platform admins), the
  job stands still while frozen, resume/new rollouts/updates by hand refused; banner and switch on
  the Rollouts page. Lifting leaves paused rollouts paused. One platform switch that pauses every running rollout and stops
  new offers, with an audit entry, plus the reverse; shown on the admin releases page.
  It changes `protocol/cloud-openapi.yaml`, `cloud/internal/api/types.go` and the generated
  clients, which have the owner's uncommitted work: stage only this task's hunks. *Size:* M.

### Phase D — Verified boot on the CM5 (build side)

- [ ] **D1: A `nexiq_cm5_verified` defconfig.** U-Boot built with FIT signature enforcement, the
  control DTB from `mk-slot.py` built in, no unsigned boot script, a restricted environment; the
  kernel fragment with built-in dm-verity; the signed slot layout in RAUC. Development keys only.
  *Accept:* the image builds; static checks of the U-Boot configuration (signature required,
  `CONFIG_ENV_*` restricted, no `source` of unsigned scripts). *Size:* L. Break it down when we get here.
- [ ] **D2: The Pi boot image signature.** `boot.img` and its signature with the customer key (the
  Pi `rpi-eeprom-digest` flow), an EEPROM configuration that requires it, and the steps to program
  the key hash into OTP, kept **out of** any script that runs by default. *Size:* M.
- [ ] **D3: Signed independent recovery.** The recovery image signed and checked the same way, and
  reachable when both slots fail. *Size:* M.

### Phase E — Production keys

- [x] **E1: Key ceremony runbook and scripts.** *Done:* `os/rauc/release/ceremony/`, `docs/runbooks/key-ceremony.md`,
  rehearsed by `os/tests/key-ceremony.sh`, which also verifies the committed keyring from then on. `docs/runbooks/key-ceremony.md`: roles, an air-gapped
  machine, the offline root, intermediate signing keys, the customer boot key, backups (split
  across two places), the transcript and the hash of every public key; scripts that generate
  `keyring.pem` and refuse to run on a networked machine. *Size:* M.
- [ ] **E2: The ceremony itself.** Done by the owner, with a witness. Release builds start working
  after it. *Needs people.*

### Phase F — Hardware proof (needs the bench)

- [x] **F1: Power-cut harness.** *Done (script):* `os/tests/hil/power_cut.py`, tested with fakes. The bench run
  stays open (F2's record). `os/tests/hil/power-cut.py` drives a USB relay, cuts power at
  random points during an install, and checks after each boot that the screen runs a good slot.
  Default run: 200 cycles. *Size:* M (script); the run needs a bench.
- [~] **F2: Watchdog, secure element and OTP runbook.** *Runbook done:* `docs/runbooks/hardware-acceptance.md`.
  Running it needs the bench.
  - Watchdog: hang PID 1 and the shell, and check the reset.
  - Secure element: slot and counter policy, positive and negative.
  - OTP: on **sacrificial units only**, with every fallback path tried before a production unit.
  *Needs hardware.*

### Phase G — The approved menus in the shell

- [x] **G1: Menu templates in the program.** *Done:* as style presets, no protocol change (see below). An additive `template` field on the menu board: `spot`
  (kinetic scenes) and `full` (the full list with a featured item synced to its row). Fixtures in
  `protocol/shell-preview/`. *Size:* S.
- [x] **G2: The full-menu template.** *Done:* `full_board`; featured hero, caption and row dot turn
  every `cycle` seconds; tests in `menu_board_test.cpp`. Sections, rows, two price columns, notes, the featured cycle,
  and the row dot, from the Round 5 boards 5–7. *Accept:* goldens at three moments of the cycle.
  *Size:* M.
- [~] **G3: The spot template.** *Part done:* colour circle, word, product drop and price per scene,
  landscape and portrait. Still to do: the photo-filled word and the scrolling word rows (renderer
  primitives), and the frame budget on a Pi 3. Scenes, the colour wipe, the product drop, the photo-filled word
  split and the scrolling word rows, from boards 1–4; transforms and opacity only. *Accept:* goldens
  per scene, and the frame budget on a Pi 3. *Size:* L. Break it down when we get here.

## Risks

| Risk | Impact | Mitigation |
|---|---|---|
| The counter is raised before a release proves itself, and a bad release can't be left | High | Raise only after the confirmed boot; a bad release in the same epoch can still be rolled back |
| A floor file on boards without a secure element gives false comfort | Medium | Documented as development-only; production boards require the counter |
| OTP programmed wrong | Irreversible | Sacrificial units first, and the OTP step is never in a default script |
| The CRA's reporting duties already apply | High | C3 lands early, with named owners |

## Open questions

- None open. The owner chose (2026-10-23): menus first (Phase G before A), and C5 goes ahead with
  only its own hunks staged, leaving the uncommitted cloud and admin work as it is.

## Status and deviations

- **Order (owner, 2026-10-23):** Phase G first, then A, B, C, D, E and F.
- **G1 needs no protocol change.** A menu's `style` is already free-form JSON from the cloud to the
  shell, so `preset: "full"` and `preset: "spot"`, with `featured`, `cycle`, `footnote` and
  `scene_colors`, are new values rather than new fields. G1 and G2 land together. G3 is smaller than
  planned: the spot is built from the existing enter animations (a growing colour circle, the word,
  the product's drop, the price) rather than new motion primitives. The photo-filled word and the
  scrolling word rows wait for a mask and a marquee primitive in the renderer.
- **Fonts:** Inter ExtraBold and Black (same 4.1 release as the shipped cuts) added as
  `Weight::heavy` and `Weight::black` for display type.
