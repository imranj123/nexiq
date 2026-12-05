# NEXIQ appliance images

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

NEXIQ OS 1 runs the native shell and a separate signage process on an ARM64
Buildroot image with read-only A/B slots, U-Boot, systemd, and `nexiqd`. The
OS 1 Raspberry Pi targets are `rpi3_64_os1`, `rpizero2w_64_os1`,
`rpi4_64_os1`, and `rpi5_os1`. The password-gated developer profile includes
the Rhea UI, a frame-timing overlay, session-only setup skip, and local entry
to signed recovery. See the [developer runbook](../docs/runbooks/os1-developer.md)
and [Pi 3 B+ pilot runbook](../docs/runbooks/os1-pi3-pilot.md).

The legacy OS 0 targets below run the flutter-pi player. To test a same-board
upgrade with the existing data partition, see [RAUC migration bundles](rauc/README.md).

Supported boards: Pi 3 B/B+/CM3/CM3+, Pi Zero 2 W, Pi 4 B/400/CM4/CM4s,
Pi 5 B/500. ARM64 only — ARMv6 boards (Pi 1, Zero, Zero W) cannot run Flutter,
and 32-bit ARMv7 is not built.

`cm5_prebuilt` is an **unverified development target** for an eMMC CM5 on the official CM5 IO Board,
using its dedicated device tree and the generic ARM64 engine. It retains the legacy image layout
and advertises `nexiq-signage-cm5`; this does not establish verified boot or encrypted DATA.
`NEXIQ_FLAVOR=release` is refused until the CM5 security and bench gates pass. A future verified
image format needs a different compatibility identifier. CM5 Lite and other carriers need their
own validation. Flashing eMMC uses the official IO Board's nRPIBOOT connection and rpiboot.

For secure-element bring-up, select `BR2_PACKAGE_NEXIQ_SECURE_ELEMENT`, rebuild/reconfigure the
target, then build with `NEXIQ_IDENTITY=secure-element`. The image records that choice in
`identity.env`, used by both systemd and recovery. The fixed helper expects bus 1, address 0x60,
slot 0 and locked config/data/slot; factory provisioning is separate. Confirm I²C module/device
tree wiring and least-privilege device access for `nexiq` on the breakout before enabling it.
This opt-in component has Linux host compilation and behavioral tests; its target cross-build
and non-exportable slot policy still need validation. Hardware failure never creates a disk key.

`NEXIQ_DATA_SECURITY=cm5-luks2` selects a CM5 development DATA profile. It mounts only the LUKS2
mapper in normal boot and recovery, using a read-only 64-byte OTP mailbox adapter; secrets stay in
root-only transient files and are removed on exit. It never formats DATA while unlocking. Existing
plaintext images cannot be converted by setting the flag: factory storage must already have a
LUKS2 header and a filesystem, or an owner must explicitly recreate DATA inside recovery. That
operation erases DATA and requires re-pairing. Allocate the final DATA size before encryption;
automatic encrypted partition/filesystem growth is not implemented. The profile has host behavioral
checks and a regular-file cryptsetup smoke test; OTP/firmware, target image and cross-board rejection
remain bench gates. This is not a verified boot chain; CM5 production is still blocked.


## Verification status

Be precise about what is proven, because "the tests pass" does not mean "the
image boots".

| Level | What it covers | State |
|---|---|---|
| **File-level suites** (`os/tests/run-all.sh`) | config fragments, defconfigs, package definitions, units, boot script source, image-assembly scripts, line endings, bring-up checklist | **passing** — also verified in a clean `git worktree` |
| **Build-gated** (`os/tests/verify-image.sh`) | the artefacts a build actually produced: boot partition contents, squashfs contents, compiled `boot.scr`, partition table, rootfs size | **passing for `rpi3_64_prebuilt`** (built on Apple Silicon, `linux/amd64`) |
| **Emulated** (`os/qemu/run-rpi3.sh`) | CI only: the boot chain in QEMU `raspi3b`. The player is skipped (no GPU). We do not keep QEMU disks in the worktree | **CI / runner** — do not run this as a substitute for a Pi |
| **Emulated A/B** (`os/qemu/ab-test.py`, nightly in `os-image.yml`) | CI only: the update path on a Pi 3 image under QEMU | **written; runner nightly** — parts tested here (`os/tests/ab-test.sh`) |
| **Hardware** (`os/tests/hardware-checklist.md`) | **this is how we test.** A Pi 3 B+ on the LAN | **a Pi 3 B+ has booted this image, been set up over Bluetooth, played content, and installed cloud updates.** Serial timings, power-yank, the watchdog and the other boards are still open |

A **Pi 3 B+** has booted `rpi3_64_prebuilt`: U-Boot loads the kernel out of the
squashfs slot, the player paints, and a phone sets the screen up over
Bluetooth without joining the screen's Wi-Fi. The same unit has installed
signed updates from a cloud on the LAN (0.0.6 through 0.0.12 on the card;
0.0.13 is the next one offered). That retires the week-one risk that
`sqfsload` would not work on the board. What is still not measured is a
stopwatch boot time, a power cut mid-install, the hardware watchdog, and any
board other than that Pi 3 B+.

A/B slots, RAUC, the health gate and recovery are what those updates used
([Updates](#updates-ab-rauc-recovery)). The player's video path is in
[AGENTS.md](AGENTS.md).

## Build


Requires Docker. Works from Windows, macOS or Linux hosts.

```bash
os/docker/build.sh rpi4_64_prebuilt
```

Production boards use ardera's prebuilt Flutter engine, CPU-tuned per board:
`rpi4_64_prebuilt`, `rpi5_prebuilt`, `rpizero2w_64_prebuilt` and
`rpi3_64_prebuilt`. The same boards without the suffix (`rpi3_64`,
`rpizero2w_64`, `rpi4_64`, `rpi5`) build the engine from source. That takes
tens of GB and many hours; see "The flutter-engine problem" below.

### Channels, flavours and versions

What an image is gets fixed at build time, through environment variables:

| Variable | Values | Effect |
|---|---|---|
| `NEXIQ_CHANNEL` | `dev` (default), `beta`, `stable`, `local` | Which cloud nexiqd connects to. The value is read from `board/nexiq/common/channels/<channel>.env` and installed read-only as `/usr/lib/nexiq/channel.env`. |
| `NEXIQ_LOCAL_CLOUD_URL` | `ws://<lan-ip>:8787/v1/connect` | For `local` only: an appliance image pointed at `task dev:cloud` on the LAN with development signing keys and local console login and preview disabled. `ws://` also sets `NEXIQ_ALLOW_INSECURE=1`. Release builds refuse the local channel. |
| `NEXIQ_FLAVOR` | `development` (default), `release` | Development allows root on the console without a password. Release locks root and masks every getty. `stable` requires `release`. |
| `NEXIQ_OS_VERSION` | `1.2.3` | Stamped into `/etc/os-release`, together with the git revision (`BUILD_ID`), the flavour (`VARIANT_ID`), the channel and the board. |

```bash
NEXIQ_CHANNEL=stable NEXIQ_FLAVOR=release NEXIQ_OS_VERSION=1.4.0 \
  os/docker/build.sh rpi4_64_prebuilt
```

Switching channel or flavour on a board that is already built only reruns the
rootfs finalisation and the image assembly, which takes minutes.
`.github/workflows/os-image.yml` builds nightly and release images this way on
the self-hosted runner.

Two Docker volumes are used, both Linux-native:

| Volume | Contents |
|---|---|
| `nexiq-br-<board>` | that board's Buildroot tree — toolchain and output |
| `nexiq-br-dl` | shared source download cache (`BR2_DL_DIR`) |

The tree deliberately does **not** live in your working tree: Buildroot must
build on a Linux-native filesystem, and a Windows bind mount is both slow and
case-insensitive. The repo is mounted read-only at `/repo`, so a build cannot
modify your checkout.

**Disk:** a board tree runs to roughly 10–15 GB and the download cache several
GB more. Build one board at a time and remove a board's volume when you are
done with it:

```bash
docker volume rm nexiq-br-rpi3_64
```

The first build takes 1–2 hours; later builds are incremental.

## Building on macOS

`os/docker/build.sh` works on macOS unchanged — the Buildroot tree lives in a
Docker named volume (Linux ext4), so macOS's case-insensitive filesystem is not
a problem.

```bash
tar -xzf nexiq-digi-menu-*.tar.gz
cd digi-menu
os/docker/build.sh rpi3_64_bootonly     # boot-chain test image, fast
```

### Apple Silicon

The upstream Raspberry Pi defconfigs use the Bootlin **external** toolchain,
whose binaries are **x86_64-hosted**. Docker on Apple Silicon runs arm64
containers natively, so those binaries will not execute. Two ways round it:

```bash
# 1. run emulated — slower, but nothing to change
NEXIQ_PLATFORM=linux/amd64 os/docker/build.sh rpi3_64_bootonly

# 2. or build a native toolchain from source: in menuconfig set
#    Toolchain -> Toolchain type -> Buildroot toolchain
#    (adds ~30-60 min once, then runs at full native speed)
os/docker/build.sh rpi3_64_bootonly menuconfig
```

Symptom if you skip this: the toolchain unpacks fine and then every compile
fails with `exec format error` or `cannot execute binary file`.

For the **full image with the player**, only option 1 works: Buildroot's
`host-flutter-sdk-bin` is the x86_64 Linux Flutter SDK. Under Docker Desktop with
Rosetta this is the tested path, and a first build took about 5 hours:

```bash
NEXIQ_PLATFORM=linux/amd64 os/docker/build.sh rpi3_64_prebuilt
```

Regenerate defconfigs the same way. Kconfig only offers the Bootlin toolchain on
an x86_64 host, so generating natively resolves a different toolchain and
silently drops systemd and the player:

```bash
NEXIQ_PLATFORM=linux/amd64 os/docker/gen-defconfigs.sh
```

On an Intel Mac, neither applies.

### Disk

A **boot-only** build needs roughly 8-10 GB. A **full** build including the
player needs far more — see the flutter-engine note below.

### The flutter-engine problem

`BR2_PACKAGE_FLUTTER_ENGINE` does not download a prebuilt engine. It
gclient-syncs the whole Flutter engine source tree and builds it with gn/ninja at
Chromium scale: **7.7 GB of source before compiling anything**, and roughly
30-60 GB and many hours to finish. That is why `nexiq_rpi3_64_bootonly` exists.

Do not start a full build casually. Either give it a machine with ~80 GB free and
a long evening, or replace `flutter-engine` with a package that fetches
ardera's prebuilt engine binaries — which is how flutter-pi is normally
deployed, and the right fix for this product.

## QEMU (CI only)

Local testing is a real Pi. QEMU has no VC4/V3D, so the player never paints, and
we do not keep `os/qemu/out` (SD copies, `sd-qemu.img`) in the worktree. The
scripts stay for the self-hosted runner (`os-image.yml`). After a local
`run-rpi3.sh` (rare), delete `os/qemu/out` again.

```bash
brew install qemu dtc                # once, if you must
os/qemu/run-rpi3.sh                  # default variant rpi3_64_prebuilt
NEXIQ_QEMU_VERBOSE=1 os/qemu/run-rpi3.sh   # with the kernel log
```

The script copies the image out of the build volume and boots it on QEMU's
`raspi3b`, with QEMU standing in for the GPU firmware (it loads `u-boot.bin`).
Everything after that is the real chain. The terminal ends at a `nexiq login:`
prompt on `ttyAMA0` (root, no password); Ctrl-A X quits. The window shows the
boot screen at 1920x1080 (`NEXIQ_QEMU_RES=WxH` to change), scaled to fit. The DT
gets config.txt's `miniuart-bt` overlay applied with `fdtoverlay`, as the
firmware would. U-Boot itself stays silent on serial — its PL011 driver only
probes once the firmware has muxed GPIO14/15, which QEMU has no firmware to do.
Only a copy of the card is modified.

A first boot reaches `Startup finished` in ~22 s in QEMU, ~9 s of it formatting
`/data` (later boots skip that).

What QEMU cannot show: the player. There is no VC4/V3D, so `nexiq-player` is
skipped on `ConditionPathExists=/dev/dri/card0`. USB (keyboard, network) does not
enumerate under the Pi kernel either, so nexiqd's cloud link stays offline.

Bugs the QEMU boot found, all fixed and each now covered by a test:

| Symptom | Cause |
|---|---|
| `sqfsload`: "unknown compression type" | U-Boot built without `CONFIG_ZSTD`; the rootfs is zstd |
| `VFS: Unable to mount root fs on unknown-block(179,2)` | Pi kernel builds squashfs as a module; no initramfs (`board/nexiq/common/linux.fragment`) |
| emergency mode on first boot | DATA partition has no filesystem; now formatted on first boot by `nexiq-data-format.service` + `e2fsprogs` |
| first boot stalled ~40 s, boot screen black meanwhile | `x-systemd.makefs` always discards; QEMU's SD model serialises that 1 GiB erase with every other read. Replaced with a no-discard format |
| journal never persisted | `systemd-journal-flush` runs before tmpfiles creates the symlink; now `nexiq-journal-link.service` |
| `Unknown command 'trying'` in U-Boot | unquoted `;` in a `boot.cmd` echo |
| U-Boot hangs before any output when the PL011 is the console | upstream U-Boot 2026.01 NULL dereference in `serial_check_stdout()` when the stdout UART fails to probe; patched in `board/nexiq/common/uboot-patches` |

The last one matters beyond QEMU. On a Pi the firmware normally muxes the
console UART, so the probe succeeds and the bug stays hidden, but any
`config.txt` mistake that leaves GPIO14/15 unmuxed would have hung the board
silently instead of booting without a U-Boot console.

## Updates (A/B, RAUC, recovery)

Every image has two root slots, A and B, and an updatable boot region; updates
are signed RAUC bundles, installed to the slot not running
([`os/rauc/README.md`](rauc/README.md), ADRs 0007–0009):

- U-Boot counts boot attempts in its raw, redundant environment (`fw_printenv
  BOOT_ORDER BOOT_A_LEFT BOOT_B_LEFT`) and falls back to the other slot after 3.
- A new slot is on trial until it proves healthy: nexiqd confirms it once it has
  run 30 s with the player painting (on a unit that painted before) and the cloud
  or player API up. A slot that never confirms is rebooted at its deadline
  (15 min), by nexiqd or, if the update broke nexiqd, by `nexiq-trial-failsafe`.
- The hardware watchdog (15 s) resets a hung board.
- With both slots out of attempts, U-Boot boots recovery from the boot region:
  it mounts DATA, gets a network, reports to the cloud as the unit, and installs
  a bundle from a USB stick or from `/data/nexiq/ota/recovery/`.
- On managed OS 1 builds with recovery support, open **Settings › System ›
  Display recovery › Restore signed software** to enter that same environment.
  Have a signed bundle for the device model available before confirming. The
  boot flag remains set until a signed repair succeeds. A normal signed repair
  preserves DATA.

`os-image.yml` builds a bundle next to every image and runs the emulated A/B
test on the Pi 3 image every night. To run it yourself after a build:

```bash
os/docker/build.sh rpi3_64_prebuilt
os/qemu/ab-prepare.sh out/ab                 # bundles, and the SD copy with them on DATA
python3 os/qemu/ab-test.py out/ab            # ~1 h; console logs in out/ab/logs/
```

A bundle by hand: `os/rauc/build-bundle.sh <board> out/` (development key), then
on a development unit `rauc install /path/to/bundle.raucb` and reboot.

### An update for a Pi already on the bench

Do not rebuild the image from scratch. The board's volume
(`nexiq-br-<board>`) already has the toolchain. Rebuild the packages that
changed, then the root filesystem, and stamp a version **newer** than the one
on the card (`min-bundle-version` in that image's `system.conf`; RAUC refuses
anything older):

```bash
NEXIQ_PLATFORM=linux/amd64 NEXIQ_CHANNEL=local \
  NEXIQ_LOCAL_CLOUD_URL=ws://192.168.1.12:8787/v1/connect \
  NEXIQ_FLAVOR=development NEXIQ_OS_VERSION=0.0.13 \
  os/docker/build.sh rpi3_64_prebuilt \
  nexiq-flutter-pi-dirclean nexiq-flutter-pi \
  nexiq-player-dirclean nexiq-player all
os/rauc/build-bundle.sh rpi3_64_prebuilt out/
```

Keep the same `NEXIQ_CHANNEL` and cloud URL the card was built with, or the
updated screen will look for a different cloud. Publish with
`nexiqctl os-release import` on the channel the organization follows (the demo
org follows `stable`, not `dev`). The screen downloads the bundle from
`NEXIQ_S3_PUBLIC_ENDPOINT`, which must be this machine's LAN address, not
`localhost`. The offer goes out only while the cloud's worker is ticking and
the screen is online. The runbook is
[docs/runbooks/ota.md](../docs/runbooks/ota.md).

## Boot screen

The "nexiq_boot_minimal" design: one screen from power-on to the player, driven
by three programs in turn, with the progress bar only ever moving forward.

| Stage | What draws | Bar |
|---|---|---|
| U-Boot | `splash.bmp`, painted at video init (`CONFIG_SPLASH_SOURCE`); U-Boot text goes to serial only | 0% |
| U-Boot, `boot.cmd` | `splash-08.bmp`, `splash-20.bmp` strips painted over it, before and after loading the kernel | 8%, 20% |
| Linux | `nexiq-splash` on `/dev/fb0`, started as soon as the framebuffer exists | 20% → eases towards 90% |
| Player | `SplashWidget`, continuing from where `nexiq-splash` handed over | → 100% when nexiqd answers |

Without a display the player can drive (no `/dev/dri/card0`, e.g. QEMU),
`nexiq-splash-done.service` completes the bar once nexiqd is up.

Regenerate every asset after changing the design or the mark
(`apps/mobile/assets/images/icon.png`), then commit the outputs:

```bash
assets/brand/boot-splash/make-boot-splash.sh
```

The layout numbers live in the script and in `BootSplashLayout`;
`os/tests/boot-splash.sh` fails if they differ, and checks the U-Boot steps
against `boot.cmd`. Type is Inter, bundled with the player (the image has no
system fonts), rasterised for the still at 4x and reduced in linear light:
drawn directly at 15-18 px it looked thin and dark-edged.

`nexiq-splash --render PCT OUT.ppm` composes a frame without a framebuffer;
against the generator's own render it matches to within 1 grey level at every
fill except the bar's first and last few pixels, where the ends keep their
rounded shape.

U-Boot bugs that surfaced here, patched in `board/nexiq/common/uboot-patches`:
a splash larger than the panel drew as garbage and ignored `m m` (0002).

**Verified in QEMU:** no text on screen at any point; the bar runs 0 → 8 → 20,
then continuously to 100%. There is a short black stretch while the kernel
takes the display over and `nexiq-splash` loads its images (~4 s under QEMU's
CPU emulation; the same work takes well under a second natively). On hardware
the kernel side is vc4 KMS, which QEMU cannot emulate — hardware check 4.

## Get the image out

```bash
docker run --rm -v nexiq-br-rpi4_64:/work -v "$PWD:/out" debian:bookworm-slim \
  cp /work/buildroot/output/images/sdcard.img /out/sdcard-rpi4_64.img
```

Flashable cards and RAUC bundles belong on the Desktop (`~/Desktop/nexiq-images/`),
not in this tree. After a Docker purge, save the Buildroot container with
`os/docker/save-build-image.sh` so the next build does not rebuild Debian.
See [docs/runbooks/docker-and-os-images.md](../docs/runbooks/docker-and-os-images.md).

## Other targets

```bash
os/docker/build.sh rpi4_64 menuconfig          # interactive config
os/docker/build.sh rpi4_64 nexiqd-rebuild      # rebuild just nexiqd
os/docker/build.sh rpi4_64 nexiq-player-rebuild
os/docker/build.sh rpi4_64 shell               # shell inside the tree
```

### If the build runs out of disk

A full build needs roughly **10-15 GB** of volume space, and on Windows the
Docker VHDX grows out of the host `C:` drive — so host free space is the real
constraint. The image itself is ~2.6 GB (4 M for the MBR and U-Boot env, a
2 × 256 M boot region, two 1 G slots and 64 M of DATA, which the first boot grows
to fill the card; see docs/adr/0007). Cards must be 8 GB or larger.

**A build killed by disk exhaustion is not lost.** Buildroot is incremental:
every finished package has a `.stamp_built` and is skipped on the next run. Free
space and re-run the same command; it resumes where it stopped.

```bash
# reclaim what is safe (never touch cloud_nexiq-pgdata — that is Postgres data)
docker volume rm nexiq-br-gen          # defconfig-generation tree, regenerable
docker image prune -a -f               # images not used by a running container
docker volume rm nexiq-br-<other-board>  # a board you are not building now

os/docker/build.sh rpi4_64             # resumes
```

Note that freeing space *inside* the VM lets the build reuse those blocks but
does not return space to `C:` — the VHDX never shrinks. To actually reclaim host
space you need `wsl --shutdown` followed by a VHDX compact, or to remove volumes
before they grow.

Build one board at a time, and remove a board's volume when you are done with it.

### After editing boot.cmd

`boot.scr` is produced by the `host-uboot-tools` package install step, so an
incremental build will **not** regenerate it — the package is already stamped
built and Buildroot has no reason to redo it. Editing
`board/nexiq/common/boot.cmd` and rebuilding therefore leaves the old boot script
in the image, which is a confusing way to lose an afternoon:

```bash
os/docker/build.sh rpi4_64 host-uboot-tools-rebuild
os/docker/build.sh rpi4_64            # re-run to rebuild the image
```

Confirm the change actually landed:

```bash
docker run --rm -v nexiq-br-rpi4_64:/work:ro nexiq-os-build:bookworm \
  strings /work/buildroot/output/images/boot.scr | grep sqfsload
```

### After editing a config fragment

Regenerate the defconfigs — `os/tests/defconfigs.sh` compares a stamped fragment
hash and fails if you forget:

```bash
os/docker/gen-defconfigs.sh            # all boards
os/docker/gen-defconfigs.sh rpi5       # just one
```

## Flash

```bash
sudo dd if=sdcard-rpi4_64.img of=/dev/sdX bs=4M conv=fsync status=progress
```

Or Raspberry Pi Imager's "Use custom" option.

## Serial console

Enabled on every board, and the primary debugging tool during bring-up.
Connect a 3.3 V USB-UART to GPIO14 (TXD, pin 8), GPIO15 (RXD, pin 10) and GND
(pin 6), then:

```bash
screen /dev/ttyUSB0 115200
```

On Bluetooth-capable boards (Pi 3, Zero 2 W, Pi 4) the `miniuart-bt` overlay
gives the console UART0 and moves Bluetooth to the mini-UART; the console device
is `ttyAMA0` on GPIO 14/15.

**The Pi 5 is wired differently.** Peripheral I/O moved to the RP1 controller, so
its Linux console is the dedicated 3-pin **debug connector** and enumerates as
`ttyAMA10` — not `ttyAMA0`, which on a Pi 5 is the GPIO 14/15 UART and carries no
bootrom output. The console device comes from a per-board
`board/nexiq/<board>/uboot-env.txt` that `boot.cmd` imports from the boot
partition, so one boot script serves every board.

## Measured boot times

Budget: cold power-on to first player frame **under 8 s**. Fill these in from
`os/tests/hardware-checklist.md` check 5 — `systemd-analyze` plus an external
timing, since systemd-analyze does not account for the firmware and U-Boot
stages the way a stopwatch does.

| Board | Boot to first frame | sqfsload | Notes |
|---|---|---|---|
| Pi 4 | not yet measured | not yet verified | |
| Pi 3 B+ | boots and plays; time not stopwatch-measured | verified: the board boots from the slot and has taken cloud updates | Bluetooth setup and OTA exercised; undervoltage still throttles a weak supply |
| Zero 2 W | not yet measured | not yet verified | |
| Pi 5 | not yet measured | not yet verified | |

## Known board caveats

- **Pi 5 is the highest-risk board.** U-Boot's BCM2712 support is newer than the
  Pi 3/4 paths, and `rpi_arm64_defconfig` defaults `CONFIG_DEFAULT_DEVICE_TREE`
  to `bcm2711-rpi-4-b`. The firmware-provided FDT should override that, but it is
  an assumption to verify rather than trust. Pi 5 also has no legacy H.264
  hardware decode block, which will matter for the player media engine.
- **`miniuart-bt` is required on Pi 3, Zero 2 W and Pi 4** for a serial console:
  the console needs UART0, so Bluetooth moves to the mini-UART. Keep
  `core_freq=250` or the mini-UART's baud drifts and the phone never sees the
  screen. Legacy advertising is 31 bytes, so the advert is the service UUID
  and the name only. The Pi 5 has a dedicated debug UART connector and must
  **not** set this overlay.
- **Undervoltage throttles a Pi 3** (`hwmon hwmon1: Undervoltage detected!` in
  the journal). The firmware slows the CPU and GPU, and video stalls, until
  the voltage recovers. The supply wants 5.1 V at 2.5 A on a short, thick cable.
- **`gpu_mem` does not apply to Pi 5** and is set only on the older boards.
- **`sqfsload` is the single assumption the boot chain rests on.** There is a
  known abort-bug class in some U-Boot versions. If check 2 of the hardware
  checklist fails, that is a design change (kernel-on-FAT with A/B
  subdirectories), not something to work around on the device.

## Tests

```bash
os/tests/run-all.sh
```

Tests marked `[build-gated]` need a completed build (pass `IMG=<path>` where
noted); `os/tests/hardware-checklist.md` is a manual procedure with the
expected output for each check.

After a build, verify the actual artefacts — FAT boot partition contents, what is
really inside the squashfs, the compiled boot script, and the partition table:

```bash
os/tests/verify-image.sh rpi4_64
```

This is what catches a stale `boot.scr` and a kernel that did not make it into
the slot, neither of which the file-level suites can see.
