# Mobile UX, player fluidity, and appliance hardening

Approved in chat on 2026-09-30. Each task lands separately with explicit paths staged.
Hardware acceptance remains open until measured on the named board; static tests are not bench evidence.

## Product decisions

- Native stack motion; Compose on Android and SwiftUI on iOS. No page-level navigation animation.
- USB/Bluetooth D-pad and phone control. HDMI-CEC and touchscreen kiosks are deferred.
- Remote keys are live-only, ordered, expire within two seconds, and cannot cross socket sessions.
- Rescue installs the latest explicitly approved board/channel release, excluding withdrawn/failed releases.
- DATA recreation requires local owner consent and re-pairing. CM5 hardware identity survives DATA loss;
  legacy software identity cannot survive deletion of its key.
- CM5 is the flagship. Existing legacy images and compatibility identifiers remain supported.
- Official CM5 IO Board and secure-element breakout precede any custom carrier.

## Tasks

- [x] T1 Native mobile navigation and readiness-based launch. Types, palette scope and 83 tests pass; device gate remains open.
  - [x] T1a Removed missed Android auth/onboarding `animation: none` overrides; platform defaults now apply there too. Corrected stale guide advice about page motion and navigator theme remounts. Types, palette and 88 tests pass; native gesture/flow verification remains open.
- [x] T2 Theme updates without navigator remounts. Route context subscriptions and draft-retention regression pass; native-device gate remains open.
- [x] T3 Native iOS remote, labelled controls and scrollable Android remote. Types, palette scope and 84 tests pass; device/flow acceptance remains open.
- [x] T4 Live-only keys: fixed server TTL, captured socket session, write-time expiry, no durable replay, ordered/cancelled mobile queue and accepted-vs-executed outcome. API/store/gateway regressions and 87 mobile tests pass; physical reconnect gate open.
  - [x] T4a Rollback expires accepted commands instead of inventing execution success; reproduced database regression passes.
- [x] T5 Player settings progress/retry, duplicate guards and parent focus retention. Five reproduced failures now pass. Physical setup/playback keys and phone wake added; hardware gate open.
- [x] T6 Removed outer state fades; serialized video disposal/replacement and proof-of-play uploads. Three regressions and existing video suite pass; Pi 3 measurements open.
  - [x] T6a Reproduced video → still → video decoder overlap; new instances wait for asynchronous disposal of unmounted video. Failed disposal prevents another allocation and reports an error. Clean analysis and 92 amd64 tests pass; hardware measurements remain open.
- [x] T7 Clean analysis and 91 amd64 tests. Inspected setup golden: existing compact row heights shifted the centered copy by 12px (not architecture drift); refreshed only that reference.
- [x] T8 Recovery advertises compatibility, resumes approved downloads, reports progress and runs RAUC before restoring counters/reboot. USB/cloud installation lock and strict identity load added; host integration tests pass, bench gate open.
- [x] T9 Independent staff-only audited rescue approval, exact board/channel numeric-version discovery, resumed attempt IDs and download-time revocation checks. Full cloud tests/lint, generated clients, admin 166 and mobile 87 tests pass. Recovery bench gate open.
- [x] T10 Firmware-only anonymous rescue, locally confirmed DATA recreation, initialization guard, Ethernet plus encrypted BLE Wi-Fi backend and distinct native mobile recovery outcome. Focused cloud/daemon regressions, 88 mobile tests and 824 OS assertions pass; built recovery/physical consent and BLE gate open. CM5 identity retention awaits T12 hardware backend.
  - [x] T10a DATA initialization checks fail closed on unreadable/invalid U-Boot state. Branch regression covers fresh/old images, previously initialized DATA and read failures without touching storage.
- [x] T11 Admin-only boot_recovery command persists U-Boot flag before reboot; optional GPIO read bypasses slot trials. Release root audit is wired to built squashfs verification; rescue/emergency/gettys masked, autoboot interruption disabled, recovery watchdog activated. API/protocol/daemon regressions and OS static checks pass; GPIO, built-image and watchdog bench gates open.
- [ ] T12 CM5 build target/eMMC, hardware signer, LUKS2 and verified root images.
  - [x] T12a Development-only official CM5 IO Board target, dedicated eMMC DTB, generated defconfig, separate compatibility identifier and production build refusal. Static wiring checks pass; image build/boot remains open.
  - [ ] T12b Non-exportable secure-element signer in normal boot/recovery; no disk-key fallback.
    - [x] T12b1 Explicit hardware backend shared by normal boot/recovery/inventory/BLE; fixed digest-only helper, locked config/data/slot checks, bounded/verified signatures and concurrent signing guard. Pinned official library compiled on Linux; host regressions pass. Opt-in package only; target cross-build, I²C permissions and physical slot policy validation remain open.
  - [ ] T12c LUKS2 with board-secret unlock in normal boot/recovery and explicit factory formatting.
    - [x] T12c1 CM5 opt-in encrypted DATA profile, read-only OTP adapter, strict LUKS2 unlock and secret cleanup shared by boot/recovery; local-consent recreation helper and no plaintext fallback. Host behavioral checks and real cryptsetup on ephemeral file pass. Factory allocation/initialization, target image, OTP read and cloned-storage rejection remain open.
  - [ ] T12d Authenticated boot configuration, signed kernel/initramfs/root hash and installed dm-verity; new verified image format/identifier.
    - [x] T12d1 Offline CM5 signed FIT/verity payload tooling and fail-closed root initramfs. Twelve host regressions pass with pinned U-Boot tools. Payload tests do not satisfy U-Boot/EEPROM, target build or hardware acceptance.
      - [x] T12d1a Separate verity root artifact builder; real squashfs/cryptsetup regressions reject modified root/hash blocks and substituted root hash. Metadata remains unsigned build input until embedded in an authenticated FIT; current images unchanged.
      - [x] T12d1b Signed configuration binds kernel/initramfs/CM5 DTB; signed metadata drives read-only verity mount with no direct-root fallback. Pinned U-Boot 2026.01 host tests reject changed images/configuration, missing signatures and wrong required keys. Parser/storage/PID1 regressions and zstd mismatch guard pass. Payload tooling is separate; U-Boot policy, boot image, RAUC layout, actual target build and hardware gates remain open.
- [ ] T13 Independently versioned signed EEPROM rescue and dry-run factory provisioning.
  - [x] T13a Factory dry-run planner verifies RSA2048 signed OS/rescue artifacts, explicit independent versions, canonical unit identity, bound evidence and immutable draft records. Five cryptographic/record regressions pass; no flashing, registration or OTP operation is executed. Actual rescue generation/approval, sacrificial-unit and shipped-unit evidence remain open.
- [x] T14 ADRs/threat model/runbooks/carrier roadmap and status reconciliation. Documentation records software foundations and open target/physical gates; it does not close those gates.
  - [x] T14a ADRs 0019–0022 and threat model distinguish implemented controls from pending CM5/physical guarantees. No platform hardware phase marked complete.
  - [x] T14b Official-board/factory and mobile/player acceptance runbooks plus later carrier roadmap. Existing RTC reviewed; PCB review/order, device measurements and electrical sign-off remain open.
  - [x] T14c Platform checkpoint and threat model reconcile opt-in encryption, offline signed payloads and factory draft verification. Actual boot-chain, rollback, EEPROM and shipped-unit guarantees remain unverified. Corrected mobile guide's obsolete theme-remount/page-motion instructions in T1a.

## Acceptance gates

- [ ] Real Android/iOS: back cancellation, rapid navigation, sheets, appearance/draft retention,
  large text, screen readers and offline/reconnected remote.
- [ ] Pi 3: input feedback <=100 ms; p90 build/raster <=33.3 ms, video transitions, failure/reconnect handling.
- [ ] CM5: official-board bring-up and 60 fps measurement; tampered kernel/root rejection,
  board-bound DATA, non-exportable identity, cloned-storage rejection and both-slot recovery.
- [ ] Recovery: corrupt/wrong-board/revoked signatures, interrupted fetch/install, lost DATA,
  manual trigger, watchdog and unavailable network/storage.
- [ ] Factory: sacrificial-unit verification before production OTP; evidence attached to each serial.

## Baseline

Mobile: 83 tests/types/palette pass. OS: 817 static assertions pass. Player: 82 passing tests,
one 3.4% setup-network golden mismatch on amd64; ten analysis issues. Working tree initially clean.

## Progress and deviations

Implementation in progress. Pi 3 is the only confirmed bench board; CM5/OTP and native-device
acceptance cannot be marked complete from host/container checks.

2026-09-30 Android follow-up: connected Pixel 6 Pro loaded a freshly built current Metro bundle
and reached an authenticated editor after local services were restored. Left its content unchanged.
Full gesture, large-text, screen-reader and offline-remote acceptance is still pending; this records
source delivery, not completion of that gate.

2026-09-30 verification checkpoint: mobile types/palette and 88 tests; player clean analysis and
92 amd64 tests; full cloud tests/lint and Linux daemon tests/lint pass. OS has 855 passing
assertions, including 12 offline payload regressions with U-Boot 2026.01 host tools. No target
image/physical security or frame-latency guarantee follows from these host checks.

Remaining software before CM5 production: trusted U-Boot policy/control-DTB integration, signed
Pi boot image and CM5 counter-signature, verified raw RAUC slot layout and independent EEPROM
rescue generation/approval. Then run the explicit target/board/native-device and factory gates.
