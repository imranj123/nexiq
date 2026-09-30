# P7 — OS production foundation (A/B, raw env, RAUC, health gate, recovery)

## Context

No unit may ship before P7. The OS still boots slot A only:

- **Partitions.** The layout is 256M/512M/512M/1G, and DATA has a fixed size.
- **Bootloader.** The U-Boot environment is a file on FAT. `boot.cmd` never decrements or saves
  `BOOT_x_LEFT`.
- **Missing pieces.** There is no RAUC, fw_env.config, keyring, recovery.cpio (and no kernel to boot
  it), hardware watchdog, or mark-good. The QEMU image has no U-Boot and no A/B.

ADRs 0007, 0008 and 0009 froze the target, and the older OS spec (immutable boot partition, 512M
slots, FAT env) is superseded by them. P7 builds that target and proves it:

- **In CI:** nightly emulated A/B tests: install, then mark-good; a broken bundle rolls back within
  3 boots; a power cut mid-install recovers.
- **On hardware:** the checklist.

**User decisions (2026-09-27):**

- **Recovery is minimal in P7.** It gets network, runs nexiqd in recovery mode (reported to the
  cloud), and installs a signed bundle from a USB stick. Cloud fetch comes with the P10 OTA agent.
- **A/B tests run on an emulated Pi 3.** The real `rpi3_64_prebuilt` SD image boots under
  `qemu -M raspi3b`: the same U-Boot, raw env, boot-mbr-switch and squashfs slots as the hardware.
  `qemu_aarch64` (virt) stays the quick service smoke test.
- **Hardware.** The checklist runs on Pi 3 / Zero 2 W once they are available; none is available
  yet. Pi 4 and Pi 5 stay open items. P7 counts as done in CI when QEMU A/B is green; the hardware
  sign-off is tracked in the checklist.

**Sandbox limits.** The sandbox has 4.5 GB free, so Buildroot images, QEMU A/B and PKCS#11 run on
the self-hosted runner (user action: register it). Everything else is verified here: `os/tests`,
shellcheck, daemon Go tests, and dev-key and bundle scripts (with a host `rauc` if one can be
installed).

## Decisions

**Layout (ADR 0007), in genimage, with explicit offsets:**

| Range | What |
|---|---|
| 0–4 MiB | MBR, plus the raw env at 1 MiB and 1.25 MiB, 16 KiB each. The initial env comes from `mkenvimage -r -s 0x4000` (`BOOT_ORDER=A B`, both `_LEFT=3`) and is written to both offsets. Its genimage entries are not in the partition table |
| 4 MiB | p1 boot FAT, 256 MiB. The second half of the 512 MiB boot region stays free for boot-mbr-switch |
| 516 MiB | p2 ROOT_A, 1 GiB |
| 1540 MiB | p3 ROOT_B, 1 GiB |
| 2564 MiB | p4 DATA, 64 MiB in the image, grown to the end of the card on first boot |

- **Growing DATA.** `prepare-data.sh` replaces `format-data.sh`. It runs `sfdisk -N 4 ", +"` and
  `partx -u`, then `mkfs.ext4`; an existing filesystem gets `resize2fs` instead. The disk signature
  `0e5f1c2a` is unchanged, so PARTUUIDs are stable.

**Env (ADR 0008):**

- `CONFIG_ENV_IS_IN_MMC`, `SYS_REDUNDAND_ENVIRONMENT`, `ENV_OFFSET=0x100000`,
  `ENV_OFFSET_REDUND=0x140000`, `ENV_SIZE=0x4000`, `SYS_MMC_ENV_DEV=0`. The FAT env is dropped.
- libubootenv, with `/etc/fw_env.config` (`/dev/mmcblk0 0x100000 0x4000`, plus the redundant copy).
- A test asserts the fragment and fw_env.config agree.
- SD boot only in P7; NVMe/USB boot on Pi 5 is noted as a later item.

**`boot.cmd` rewritten in the RAUC U-Boot style:**

1. Take the first slot in `BOOT_ORDER` with `_LEFT > 0`.
2. `setexpr` decrements it, then `saveenv`.
3. `sqfsload` the kernel and boot with `root=PARTUUID=…-0N ro rauc.slot=A|B`.
4. If the load fails, `reset`; the counter already went down.
5. With every slot exhausted, boot the recovery kernel `recovery/Image` and `recovery.cpio.gz` from
   the boot FAT, with `rauc.external nexiq.recovery=1`. Today no kernel exists there, which is the
   gap this closes.

**RAUC:**

- **Packages.** `BR2_PACKAGE_RAUC` (JSON output) and `HOST_RAUC`.
- **Kernel fragment.** LOOP, BLK_DEV_DM, DM_VERITY, CRYPTO_SHA256, WATCHDOG and BCM2835_WDT.
- **`system.conf`, generated per board in post-build:**
  - `bootloader=uboot`, `bundle-formats=-plain` (verity only), `data-directory=/data/nexiq/rauc`.
  - Slot `boot.0`: `type=boot-mbr-switch`, `device=/dev/mmcblk0`, `region-start=4M`,
    `region-size=512M`.
  - Slots `rootfs.0` and `rootfs.1`: raw on `/dev/disk/by-partuuid/0e5f1c2a-02` and `-03`,
    bootnames A and B.
- **Compatible strings are per board**, `nexiq-signage-<board>` (the `_prebuilt` suffix dropped).
  The spec's single `nexiq-signage-rpi64` would let an rpi4 bundle brick an rpi5; this is recorded
  in the ADR notes.

**Keys (ADR 0009):**

- `os/rauc/dev-keys/` holds a committed development PKI: root, signing certificate and key, and a
  10-year CRL, made by `gen.sh`. Its `keyring.pem` is the root plus the CRL. `check-crl=true`.
- `release` builds require `os/rauc/release/keyring.pem` (prod root plus CRL). Without it the build
  fails with a pointer to the root-ceremony doc; a release image never falls back to the dev root.
- **Signing.** `os/rauc/build-bundle.sh <board>` writes the manifest (`compatible`, `version` from
  os-release, `format=verity`, `rootfs.squashfs` and `boot.vfat` images). It signs with the dev key
  for nightly and dispatch builds, and with a PKCS#11 URI (`RAUC_PKCS11_MODULE`, repo variable) for
  `device-v*` builds on the runner.

**Handlers,** as nexiqd subcommands, unit-tested in Go:

- `nexiqd rauc pre-install` refuses on anti-rollback: `RAUC_MF_VERSION` older than os-release
  `VERSION_ID` (semver, with prereleases) is rejected. A signed bundle carrying the manifest meta
  `[meta.nexiq] downgrade=allowed` is let through; that is the authorised recovery.
- `nexiqd rauc post-install` writes `/data/nexiq/ota/trial.json {slot, version, installed_at}`.

**Health gate.** Root helpers are `nexiqd system boot|confirm|deadline`, driven by units; nexiqd
itself only raises a flag, as with reboot and poweroff today.

- **Every boot:** `nexiq-ota-boot.service`, an early root oneshot, runs `nexiqd system boot`:
  - No trial pending: `rauc status mark-good` straight away. A good slot never falls back over a
    missing display.
  - A trial exists for another slot: U-Boot fell back. It records `rolled_back`, drops the trial and
    marks the current slot good.
  - A trial exists for the booted slot: the slot is confirming.
- **Passing the gate:** while confirming, nexiqd checks that it has been healthy for 30 s, that the
  player painted (required only if `/data/nexiq/daemon/frame-seen` exists, so a unit that never had
  a display isn't rolled back), and that the cloud is connected or the player API is serving. When
  all hold it writes `/run/nexiq/confirm`. `nexiq-confirm.path` then runs `nexiqd system confirm`
  as root: mark-good, and record `succeeded`.
- **Failing the gate:** `nexiq-trial-deadline.timer` fires at `OnBootSec` (15 min, set in
  `/etc/nexiq/ota.conf`; a root-only override in `/data/nexiq/ota/deadline` is what the tests use).
  If the unit is still confirming, it reboots. After 3 boots U-Boot falls back.
- **Reporting.** Results reach the cloud once, as `event` codes `ota.confirmed`, `ota.rolled_back`
  and `recovery.entered`.
- **Hello.** It now carries `slot` from `/proc/cmdline`.

**Watchdog.**

- `system.conf.d/10-nexiq-watchdog.conf`: `RuntimeWatchdogSec=15s` (the bcm2835 maximum) and
  `RebootWatchdogSec=2min`.
- The `bringup-checklist.sh` assertion flips to require it.
- The `pkexec` setuid bit is stripped in a post-fakeroot script (the P6 follow-up).

**Recovery (minimal).** Package `nexiq-recovery` holds `init` and a manifest.

- **Assembly.** Post-image `mk-recovery.sh` builds `recovery.cpio.gz` from `TARGET_DIR`: busybox,
  static nexiqd, rauc, fw_setenv/fw_printenv, wpa_supplicant and e2fsck. Libraries come from the
  cross `readelf` NEEDED closure, plus the Wi-Fi modules and firmware.
- **Boot FAT.** The kernel is copied to `recovery/Image`.
- **What `init` does:**
  1. Mount `/data`.
  2. Bring up Ethernet (udhcpc), or Wi-Fi from the saved NM keyfile.
  3. Start `nexiqd recovery`: hello with `slot=recovery` and an event. OTA offers are answered
     `unsupported` until P10.
  4. Install a `.raucb` from a USB stick with `rauc install` (`rauc.external`). After a successful
     install, reboot.
  5. In `development` images, open a shell on the console.

**QEMU A/B** (`os/qemu/ab-test.py`, stdlib Python). The harness drives the serial console and
restarts QEMU whenever it exits, which stands in for a power cycle. Bundles are placed on a copy of
the image's DATA partition, which the harness pre-formats with `mkfs.ext4 -d` inside the build
container. The deadline override is 180 s. Scenarios:

1. Boot A and confirm it is marked good.
2. Install the good bundle, reboot into B, see `succeeded` and the new `VERSION_ID`. p1 has moved,
   which proves boot-mbr-switch.
3. Install a broken bundle whose nexiqd exits. It rolls back to B within 3 boots and records
   `rolled_back`.
4. Kill QEMU mid-install: the unit boots the old slot, and a second install completes.
5. Exhaust both counters: the unit boots recovery.

## Tasks (one commit each, pushed after each; CI green throughout)

1. **P7.0 Task plan.** The repo copy is `docs/superpowers/plans/2026-09-27-p7-os-production-foundation.md`.
2. **P7.1 Layout, env, boot counting.**
   - genimage, env images, uboot.fragment, fw_env.config plus libubootenv, the `boot.cmd` rewrite,
     `prepare-data.sh` grow and util-linux/e2fsprogs options.
   - Tests: `image-layout.sh`, `uboot.sh` and `verify-image.sh` updated, plus an offsets-agree
     test.
3. **P7.2 RAUC and keys.**
   - Packages, the kernel fragment, per-board `system.conf`, `os/rauc/{dev-keys,build-bundle.sh,README.md}`,
     the release-keyring guard and the pkexec strip.
   - The nexiqd `rauc pre-install|post-install` handlers, with Go tests.
   - A new `os/tests/rauc.sh`.
4. **P7.3 Health gate and watchdog.**
   - Daemon: `internal/slot`, `nexiqd system boot|confirm|deadline`, the agent gate, and hello slot
     plus result events, with Go tests for every branch.
   - OS: the units, `ota.conf`, the runtime watchdog, and the flipped bring-up assertion.
5. **P7.4 Recovery.** The `nexiq-recovery` package, `mk-recovery.sh` (with a readelf-closure test on
   a fake target), `nexiqd recovery` mode, and the recovery kernel on the boot FAT.
6. **P7.5 CI.**
   - `os-image.yml` builds a bundle per board: dev-signed nightly, PKCS#11 on `device-v*`.
   - Release assets gain `.raucb` files and `SHA256SUMS`.
   - A nightly `ab-test` job runs `rpi3_64_prebuilt` under raspi3b, with scenarios 1–5.
   - The `qemu_aarch64` smoke test is kept.
7. **P7.6 Hardware checklist and docs.**
   - Checklist items 12–20: raw env and counter behaviour, A/B install, rollback, a power yank
     during install, a watchdog reset (sysrq), recovery entry, DATA grown, and the boot-region
     switch.
   - Runner README: PKCS#11/KMS setup, the root ceremony, and an optional HIL rig.
   - `os/README`, notes in ADRs 0007–0009 (per-board compatible, key paths, CRL and clock), and
     plan status.

## Critical files

- `os/buildroot/board/nexiq/common/`: `genimage.cfg.in`, `boot.cmd`, `uboot.fragment`,
  `linux.fragment`, `post-build.sh`, `post-image.sh`, and the rootfs-overlay units and scripts.
- `os/buildroot/configs/nexiq_common.fragment`, the regenerated defconfigs and stamps,
  `os/buildroot/package/nexiq-recovery/`, and `os/rauc/`.
- `os/qemu/ab-test.py`, `os/tests/*`, and `.github/workflows/os-image.yml`.
- `daemon/cmd/nexiqd/main.go`, and the new `daemon/internal/slot` and `daemon/internal/health`,
  plus `agent` for the gate and hello slot.

## Reuse

- The `power.Flags` path-unit pattern.
- `fsutil.WriteFileAtomic`.
- The `netmgr` Runner-with-fake pattern, for `rauc` and `fw_*` calls.
- The `os/tests/assert.sh` style and the `release-build.sh` scratch-target helpers.
- The `run-rpi3.sh` raspi3b invocation.
- The existing `nexiq-data-format` ordering and the `boot-smoke.sh` serial checks.

## Verification

- **Here:** `bash os/tests/run-all.sh` and shellcheck; daemon lint and race tests with the 70%
  gate; the dev-key `gen.sh` and a bundle build smoke test if a host `rauc` can be installed;
  `scratchpad/verify/run.sh`.
- **Runner:** image builds for all boards, `verify-image.sh`, and a green nightly `ab-test`.
- **Hardware:** checklist items 1–20 on Pi 3 and Zero 2 W when available.

## Status

- [x] 0. Task plan
- [x] 1. Layout, env, boot counting.
  - genimage has explicit offsets (4M, 516M, 1540M, 2564M) and `fill = true`, so a reflash writes
    through the end of DATA and starts clean. The layout was checked with host genimage + sfdisk.
  - U-Boot: raw redundant env on MMC.
    - Checked against the U-Boot 2026.01 source, which renamed `SYS_REDUNDAND_ENVIRONMENT` to
      `ENV_REDUNDANT` and `SYS_MMC_ENV_DEV/PART` to `ENV_MMC_DEVICE_INDEX` and
      `ENV_MMC_EMMC_HW_PARTITION`.
    - `/etc/fw_env.config` plus libubootenv, and a test that the offsets agree.
  - `boot.cmd` chooses the slot RAUC-style, then decrements and saves before booting. It saves over
    the running U-Boot's defaults (`env default -k -a`, so boot-region updates don't inherit stale
    defaults), passes `rauc.slot=`, and on a load failure resets. When every slot is out, it boots
    `recovery/Image` + `recovery/initramfs.cpio.gz` with `rauc.external`. The recovery files arrive
    in P7.4.
  - `prepare-data.sh` (was `format-data.sh`) grows p4 with `sfdisk -N 4` + `partx -u` (the sfdisk
    step was tested on an 8 GiB image copy), formats if empty, and runs `resize2fs` on a grown
    filesystem.
  - Defconfigs are regenerated natively against the pinned Buildroot tree. The container route
    needs Debian mirrors, which this sandbox's policy blocks. The result is identical to the
    container's, checked on an unchanged board.
- [x] 2. RAUC and keys.
  - RAUC 1.15.2 is built standalone (no D-Bus, so recovery can run it), with JSON output, host
    rauc and host libp11.
  - Kernel: loop, MD, dm, dm-verity and SHA-256 built in.
  - `post-build.sh` writes `system.conf` per board:
    - `compatible=nexiq-signage-<board>`, `bootloader=uboot`, verity only;
    - `data-directory=/data/nexiq/rauc`, `check-crl`, `check-purpose=codesign`;
    - a boot-mbr-switch region at 4M/512M, and raw rootfs slots A and B.

    It installs the flavour's keyring; a release build without `os/rauc/release/keyring.pem`
    stops with a pointer to the root ceremony. It also adds a `usr/lib/clock-epoch` floor.
  - **Deviation:** anti-rollback is RAUC's built-in `min-bundle-version` (the image's own
    version), not a pre-install handler. The authorised recovery is a signed bundle with a higher
    version. Only the post-install handler exists: `nexiqd rauc post-install` puts the new rootfs
    slot on trial (`daemon/internal/slot`).
  - Keys: the dev PKI (`os/rauc/dev-keys/gen.sh`) is backdated to 2020 for no-RTC clocks, and its
    signer is codeSigning-only. `.gitleaks.toml` allowlists that directory, verified with gitleaks
    8.30.1.
  - `os/rauc/mkbundle.sh` and `build-bundle.sh` build a verity bundle and verify it as a unit
    would. Tested with host rauc for dev signing and for PKCS#11 signing through SoftHSM (key in
    the token).
  - The pkexec setuid bit is stripped in `post-fakeroot.sh`, the P6 follow-up.
  - Tests: `os/tests/rauc.sh`. CI installs rauc, squashfs-tools and dosfstools for its real-bundle
    part. `verify-image.sh` checks the RAUC files and that pkexec isn't setuid.
  - Also fixed: the P6.14 `nexiq-sim` test raced one screen's welcome against the other's code.
- [x] 3. Health gate and watchdog.
  - Root side: `daemon/internal/slot` System, as `nexiqd system boot|confirm|deadline`.
    - **boot** marks good a slot not on trial, records `rolled_back` when a different slot booted
      than the one on trial, and leaves the trial slot to confirm.
    - **confirm** runs mark-good and records `succeeded`. On failure the flag stays, so the path
      unit retries.
    - **deadline** reboots a slot still on trial after 15 min of uptime, overridable in
      `/data/nexiq/ota/confirm-deadline`. Each reboot spends one of U-Boot's 3 attempts, so a
      broken slot falls back.
  - nexiqd (unprivileged, `internal/agent/health.go`) raises `/run/nexiq/confirm` through
    `hal.Updater.Confirm` once:
    - it has run for 30 s;
    - the player has painted, but only on a unit that has painted before (`frame-seen`), so a
      headless unit isn't rolled back;
    - the cloud is online or the player API is serving.

    It reports `ota.confirmed` / `ota.rolled_back` events once each, and hello now carries the
    booted slot.
  - Units: `nexiq-ota-boot.service` (sysinit), `nexiq-confirm.path/.service`,
    `nexiq-trial-deadline.timer/.service`.
  - Hardware watchdog: `RuntimeWatchdogSec=15s` and `RebootWatchdogSec=2min`, with the BCM2835
    driver built in. `bringup-checklist.sh` now requires it.
  - Tests: every System branch, the agent gate (confirm, frame required only after a first frame,
    another slot's trial, the report marker), CLI, and `os/tests/health-gate.sh`. Daemon coverage
    is 82.5%.
- [x] 4. Recovery.
  - `board/nexiq/common/recovery/`:
    - `mk-recovery.py` (Python stdlib) writes the newc cpio itself: every entry is root-owned and
      `/dev/console` exists without privileges.
    - It reads `files.txt` (paths and globs, `optional:`, `modules:` resolved through
      `modules.dep`, and busybox `applets:`), then follows each ELF's interpreter and NEEDED
      libraries with the cross `readelf`.
    - A required file that is missing fails the build by name.
  - `init` (busybox sh):
    1. Mounts DATA and sets the clock floor from `clock-epoch`.
    2. Loads the Wi-Fi modules.
    3. Brings up Ethernet (udhcpc), or else the newest saved NM Wi-Fi keyfile that isn't the
       setup AP (wpa_supplicant).
    4. Keeps `nexiqd recovery` running with the unit's own identity.
    5. Polls USB sticks for a `.raucb`, installs it with `rauc install`, and reboots.

    Development images also get a console shell.
  - `nexiqd recovery` (`internal/recovery`): hello with `slot=recovery`, a `recovery.entered`
    error event, and commands and OTA offers answered as unsupported until P10.
  - post-image puts `recovery/Image` (its own copy of the kernel) and
    `recovery/initramfs.cpio.gz` into the boot region.
  - Tests:
    - `os/tests/recovery.sh` assembles an archive from a fake target of host ELFs and reads it
      back.
    - `verify-image.sh` checks the files on the boot FAT, what the initramfs contains, and that
      its keyring matches the rootfs keyring.
- [x] 5. CI: bundles, signing, and the nightly A/B test on raspi3b.
  - `os-image.yml` builds a `.raucb` next to every Pi image with `build-bundle.sh`.
    - Signing: the dev key for nightly and dispatch builds; PKCS#11 for `device-v*` tags. The URI and
      module come from repository variables or the runner's environment, never a secret.
    - Release-flavour builds that aren't tags get no bundle.
    - The release step already writes `SHA256SUMS` over every asset.
    - `build-bundle.sh` passes the KMS module's config and credentials into the container
      (`NEXIQ_PKCS11_MOUNTS`, `NEXIQ_PKCS11_ENV`).
  - `os/qemu/ab-prepare.sh` (container part `ab-bundles.sh`) builds from the Pi 3 volume:
    - a 4 GiB SD copy;
    - a good bundle (99.0.1) and a broken one (99.0.2), both repacked from the image's own rootfs; the
      broken one's nexiqd exits;
    - both bundles on a 1 GiB DATA partition in the SD copy, which the first boot grows to the end
      of the card. The P7.6 change: USB does not enumerate under the Pi kernel in QEMU.
    - USB stick images of the same bundles, used by the hardware checklist.
  - `os/qemu/ab-test.py` runs QEMU once per boot with `-no-reboot` and logs in on the serial console.
    Its five scenarios run in sequence: first boot; update A→B with confirm and the boot region
    switched; power cut mid-copy; broken update with 3 attempts, then fallback recorded as
    `rolled_back`; recovery installing the bundle left for it on DATA, then confirm.
  - The `ab-test` job runs nightly (and on a Pi 3 development dispatch) after a fully green build,
    and uploads console logs.
  - Found while building it:
    - An update that breaks nexiqd would never have reached its deadline, because the check was
      nexiqd itself. `nexiq-trial-deadline.service` now has `OnFailure=nexiq-trial-failsafe`, a
      shell script with the same rule.
    - Recovery had no udev, so no `/dev/disk/by-partuuid` links for rauc to resolve slots through.
      The init script now makes them from `system.conf`.
    - Recovery messages now go to every active console (screen and serial).
  - Tests: `os/tests/ab-test.sh` covers the harness console against a local shell, and the bundles
    and sticks from a fake build. Also the failsafe cases in `health-gate.sh`, the links in
    `recovery.sh`, and the workflow wiring in `rauc.sh`.
  - Not run here: QEMU and the Pi image exist only on the runner, which still has to be registered.
    The first nightly is the harness's first real run.
- [x] 6. Hardware checklist and docs.
  - `os/tests/hardware-checklist.md` checks 12–20 cover:
    - the raw env and counters;
    - DATA filling the card;
    - install and confirm;
    - the firmware following the boot-region switch, which only hardware can prove;
    - rollback of a broken update;
    - a power yank during an install;
    - recovery from USB and from DATA;
    - the watchdog (sysrq panic);
    - refused bundles (older, other board, foreign signer).

    There is a results table per board. `ab-prepare.sh <board>` makes the test bundles and USB stick
    images for any board.
  - Correction to P7.5: the A/B harness now puts the bundles on DATA, because the README records
    that USB doesn't enumerate under the Pi kernel in QEMU. Recovery also installs a bundle left in
    `/data/nexiq/ota/recovery/` (and removes it after installing), and no longer retries a refused
    bundle every 5 s.
  - `deploy/runners/README.md` gained:
    - the A/B test's needs (qemu, dtc, scratch space);
    - release signing over PKCS#11: the root ceremony, per-provider modules, variables vs runner
      `.env` (the PIN never in GitHub), config passthrough, and a rehearsal;
    - an optional HIL rig (SDWire, switchable power, UART).
  - `os/README.md`: the verification table has an emulated A/B row, and hardware checks now run
    1–20. The "out of scope" note is replaced by an Updates section.
  - `os/rauc/README.md` covers the health gate and recovery. ADRs 0007–0009 have implementation
    notes:
    - per-board compatible strings;
    - offsets;
    - recovery files;
    - U-Boot 2026.01 symbol names;
    - `env default -k -a`;
    - no initial env image;
    - key paths;
    - codeSigning purpose;
    - clock and CRL horizon;
    - `min-bundle-version` replacing the install handler.

## P7 status

Done in code and CI. Waiting on user action:
- **Register the self-hosted runner.** The first nightly is the first real run of the image builds,
  the bundles and the emulated A/B test. Expect to adjust timeouts or RAUC message patterns once,
  from its console logs.
- **Hardware checks 1–20 on a Pi 3 and a Zero 2 W** (sign-off for units to ship). Pi 4 and Pi 5 stay
  open until boards are available.
- **The root ceremony and the KMS signing key** before the first `device-v*` tag
  (`os/rauc/release/README.md`, `deploy/runners/README.md`).
