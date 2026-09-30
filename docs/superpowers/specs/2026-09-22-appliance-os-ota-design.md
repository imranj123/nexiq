# Appliance OS (Buildroot) & Over-the-Air Updates — Design Spec

Date: 2026-09-22
Status: Approved for planning

## Overview

The NEXIQ signage appliance currently boots **Raspberry Pi OS Lite (arm64)**,
customised at image-build time by a pimod recipe in `os/`. That base gives us
working drivers and `apt`, but at a cost the product can no longer carry: a
~1.5 GB image, a 20–30 s cold boot, a read-write root filesystem that corrupts
when a customer pulls the TV's power, and **no update mechanism of any kind** —
there is not one line of OTA code in the repository today.

This project replaces the base OS and adds field updates:

- A **Buildroot** external tree produces a read-only, ~200 MB appliance image
  that cold-boots into the Flutter player in under 8 seconds and survives
  arbitrary power loss.
- **U-Boot**, chainloaded by the Raspberry Pi firmware, provides A/B slot
  selection with boot-attempt counting, so the mechanism is identical on
  Pi 3, Pi 4, Pi 5 and a future ARM64 custom board.
- **RAUC** delivers signed, atomic A/B updates with automatic rollback,
  gated on an application-level health check rather than merely booting.
- OTA is driven **from the cloud console and from the mobile app**, with the
  phone able to sideload a bundle over SoftAP for venues whose device has no
  usable internet uplink.
- The legacy image trees (`pi-build/`, the Debian-era `os/`) are deleted.

The existing `daemon/` (nexiqd) and `player/` (flutter-pi Flutter app) are
kept and become Buildroot packages. They are not rewritten.

## Goals

1. Cold boot to first player frame in **under 8 seconds** on Pi 4.
2. Image under **250 MB**; read-only root filesystem; power-yank safe.
3. One OS design covering **Pi 3, Pi Zero 2 W, Pi 4, Pi 5** and a future
   ARM64 custom carrier board.
4. **Signed A/B updates with automatic rollback** that never require a site
   visit, including after a double failure.
5. Updates deliverable **from the cloud** (device pulls) **and from the phone**
   (sideload over SoftAP) with the same trust guarantees.
6. Local media cache so the screen keeps playing when the network drops.

## Non-Goals

- **ARMv6 boards** (Pi 1, Pi Zero, Pi Zero W). The Flutter engine cannot be
  built for ARMv6; these boards can never run this player. Hardware floor is
  ARMv7+, and by the decision below, ARM64.
- **32-bit ARMv7 userspace.** Pi 2 is dropped. ARM64 only — one toolchain,
  one engine build, one image family.
- **Staged percentage rollouts / rings.** v1 ships per-device and
  per-org-channel (`stable` / `beta`) targeting. Rings can be added later
  purely cloud-side.
- **Delta / casync bundles.** v1 ships full bundles. Noted as a later
  bandwidth optimisation, especially for the phone path.
- **Bootloader (U-Boot / EEPROM) updates over OTA.** Out of scope for v1;
  the boot partition is immutable to normal updates by design.
- Rewriting `nexiqd` or the player's existing setup/playlist logic.

## Key decisions

| Decision | Choice | Why |
|---|---|---|
| Base OS | **Buildroot**, direct (not staged via Debian) | Size, boot time, read-only root. Chosen knowingly over the lower-risk "Debian read-only first" path. |
| Hardware floor | **ARM64, Pi 3 and newer** | Single toolchain and engine build; Pi 2 not worth the doubled test matrix. |
| A/B mechanism | **U-Boot + RAUC** | `tryboot` is Pi 4/5 EEPROM-only and would fork the boot logic per SoC. U-Boot is chainloaded by the Pi firmware and works identically on Pi 3 → Pi 5 → custom board. |
| Kernel location | **Kernel `Image` inside each squashfs rootfs**, loaded by `sqfsload`; DTBs stay on the boot partition | Kernel and rootfs update atomically together and the boot FAT stays immutable. DTBs must remain with the Pi firmware because it is the stage that applies `dtoverlay=vc4-kms-v3d`, without which there is no KMS and flutter-pi cannot run. See the caveat below. |
| Init | **systemd** | RAUC integrates over D-Bus and expects it; existing units carry over; watchdog and restart supervision for free. Debian's slow boot is *what it starts*, not systemd. |
| Splash | **U-Boot BMP → `quiet logo.nologo` → flutter-pi first frame** | Earlier than Plymouth and fewer moving parts. Plymouth is removed. |
| Update tool | **RAUC** over SWUpdate | Opinionated, strong X.509 signing, clean systemd/D-Bus integration; we do not need SWUpdate's scripting flexibility. |
| Legacy trees | **`pi-build/` and `os/` deleted in spec 0** | Clean slate, per explicit decision. `pi-build/` was tracked and is recoverable from git history; **`os/` was never tracked, so it was archived to a tarball before deletion rather than being recoverable.** |

## Verified external facts

These were confirmed during design rather than assumed; each is load-bearing.

- **flutter-pi requires ARMv7+** with KMS/DRI acceleration. Known-good: Pi 2,
  3, 4 (incl. 512 MB), Zero 2 W. Pi 1 / Zero / Zero W are ARMv6 and the engine
  cannot target them.
- **`flutter-pi` and `flutter-engine` are upstream Buildroot packages**
  (`BR2_PACKAGE_FLUTTER_PI`, `BR2_PACKAGE_FLUTTER_ENGINE`, plus
  `host-flutter-sdk-bin`), with input plugins as separate options. Requires a
  glibc toolchain. We are not pioneering this integration.
- **RAUC + U-Boot on Raspberry Pi is an established path.** The Pi firmware
  reads `config.txt` and launches U-Boot, which consumes RAUC's `BOOT_ORDER`
  and `BOOT_<slot>_LEFT` variables and reverts after (by default) three failed
  attempts per slot.
- **U-Boot supports SquashFS upstream** (`CONFIG_FS_SQUASHFS`,
  `CONFIG_CMD_SQUASHFS`, `sqfsload` / `sqfsls`), contributed by Bootlin
  specifically so a kernel and DTB can be loaded from a SquashFS image.
- **The Pi 5's serial console is `ttyAMA10`, not `ttyAMA0`.** Peripheral I/O
  moved to the RP1 controller, so the Linux console is the dedicated 3-pin debug
  connector. `ttyAMA0` on a Pi 5 is the GPIO 14/15 UART and carries no bootrom or
  kernel console output. The console device is therefore per-board.
- **`nexiqd` drives Wi-Fi and SoftAP through `nmcli`**, at 10 call sites in
  `daemon/internal/{wifi,ap}`. NetworkManager is a hard runtime dependency of the
  image, not an optional convenience. It uses wpa_supplicant as its Wi-Fi backend
  including for AP mode, so hostapd is not needed.
- **Video decode is the fragile area.** `flutterpi_gstreamer_video_player`
  reuses the official `video_player` API, but `v4l2h264dec` has documented
  failures that fall back to software silently, it depends on
  `bcm2835_codec.ko`, and **the Pi 5 has no legacy H.264 hardware decode
  block** (HEVC only). A per-board codec policy is required.

## Architecture

### Boot chain

```
SoC ROM
  └─ Pi firmware (EEPROM on Pi 4/5, bootcode.bin on Pi 3)
       └─ reads config.txt → kernel=u-boot.bin, arm_64bit=1
            └─ U-Boot   (receives the firmware-built FDT, overlays already applied)
                 ├─ paints splash.bmp immediately (~0.5 s)
                 ├─ reads BOOT_ORDER, BOOT_A_LEFT, BOOT_B_LEFT
                 ├─ decrements chosen slot's counter, saveenv
                 ├─ imports nexiq-env.txt (per-board console: Pi 5 is ttyAMA10)
                 └─ sqfsload Image from the slot's rootfs, forward ${fdt_addr}
                      └─ Linux (quiet loglevel=0 logo.nologo, root=PARTUUID=… ro)
                           └─ systemd
                                ├─ nexiqd.service        (Wi-Fi/SoftAP, cloud WSS, OTA agent)
                                └─ nexiq-player.service  (flutter-pi; first frame continues the splash)
```

### Partition layout

MBR, not GPT — Pi 3's `bootcode.bin` is the weakest link in GPT support and
the boot chain is not where we take that risk. All references are by
**PARTUUID**, so `mmcblk0` (SD), `nvme0n1` (Pi 5) and eMMC (custom board)
work from one image definition.

boot + ROOT_A + ROOT_B + DATA is **exactly the four primaries MBR allows**, so
no extended partition is needed — an earlier draft of this spec assumed a fifth
partition and an extended container, which turned out to be unnecessary.

| Part | Contents | FS | Size | Written by OTA? |
|---|---|---|---|---|
| p1 | Pi firmware blobs (`bootcode.bin`, `start*.elf`, `fixup*.dat`), base DTBs + overlays, `config.txt`, `u-boot.bin`, `boot.scr`, `nexiq-env.txt`, `splash.bmp`, `recovery.cpio`, `uboot.env` | FAT32 | 256 MB | **No** (env only) |
| p2 | ROOT_A — rootfs **incl. `/boot/Image`** | squashfs, read-only | 512 MB | Yes |
| p3 | ROOT_B — same | squashfs, read-only | 512 MB | Yes |
| p4 | DATA — media cache, device config, persistent journal, NetworkManager profiles | ext4 | remainder | No |

### Where the DTB comes from — and the one caveat it carries

The Raspberry Pi firmware is the stage that reads `config.txt`, loads the base
DTB, **applies `dtoverlay=` overlays**, and hands the resulting FDT to whatever
it launches as "kernel" — here, U-Boot. U-Boot then forwards that
firmware-provided FDT to Linux (`booti ${kernel_addr_r} - ${fdt_addr}`).

We depend on this, because `dtoverlay=vc4-kms-v3d` is how KMS gets enabled, and
**flutter-pi requires KMS to exist at all.** Reimplementing overlay processing
inside U-Boot to avoid it would be a bad trade.

The consequence, stated plainly: the **kernel `Image` is atomically versioned
with the rootfs** (it lives in the slot), but the **DTBs and overlays are not**
— they live on the immutable boot partition. A kernel bump large enough to
require new DTBs therefore cannot be shipped by an ordinary rootfs bundle. The
mitigations are to **pin the kernel series** for the life of a product image,
and to treat "new DTBs" as the same rare, carefully-handled operation as a
bootloader update — which v1 explicitly does not do over OTA. This is a known,
accepted limit rather than an oversight; if it ever becomes binding, the exit is
to `sqfsload` the DTB from the slot and move overlay handling into U-Boot.

The only writable filesystem is the journaled ext4 data partition; `/var`, `/tmp`
and `/run` are tmpfs.

**A read-only `/etc` forces three things onto the data partition** that would
otherwise be silently lost on reboot, each of which is a real bug if missed:
NetworkManager's connection profiles (normally
`/etc/NetworkManager/system-connections`), the systemd journal (normally
`/var/log/journal`, on a tmpfs here), and `nexiqd`'s own device identity and
media cache. `/etc` itself stays read-only inside the squashfs — nothing writes
there. This is what delivers power-yank safety.

### Recovery without a site visit

`recovery.cpio` on the boot FAT is a minimal initramfs containing Wi-Fi
support and `nexiqd` in fetch-only mode. When U-Boot finds `BOOT_ORDER`
exhausted — both slots having failed their attempts — it boots recovery
instead, which joins the last known Wi-Fi and pulls a fresh bundle. A
double-bad update becomes self-healing rather than a truck roll. Recovery
lives on the immutable boot partition precisely so no update can damage it.

### A/B updates

RAUC sees exactly two slots (`rootfs.0`/`A` = p2, `rootfs.1`/`B` = p3) and no
boot slots, because the boot partition is immutable. `compatible =
nexiq-signage-rpi64` prevents a Pi bundle installing on the custom board or
vice versa. Bundles are **verity format, X.509-signed**, verified against a
keyring baked into the rootfs. **Production signing keys never enter the
repository**; only development keys do.

**The cloud path and the phone path terminate in the same RAUC signature
verification.** The phone is a transport, never a trust root: neither a
compromised phone nor a hostile Wi-Fi can inject an image, because neither
holds the signing key. This is the security keystone of the whole feature.

### The health gate

"It booted" is not success. After a slot boots, `nexiqd` withholds
`mark-good` until **the player has rendered a frame** *and* **the cloud WSS
has connected** (or, offline, the local API answers). Only then is the slot
confirmed. If that never happens, the hardware watchdog reboots, U-Boot
decrements `BOOT_<slot>_LEFT`, and after the configured attempts falls back to
the known-good slot. A white screen therefore rolls back exactly like a kernel
panic does — which is the failure mode naive A/B systems ship to the field.

### OTA state machine (`daemon/internal/ota/`)

```
idle → offered → downloading → verifying → installing → reboot_pending
     → (reboot) → confirming ──good──→ idle
                          └──fail──→ watchdog → U-Boot rollback → idle(reverted)
```

Progress and terminal states are reported upstream as `ota_state` so the fleet
console reflects reality, including failures and reversions.

### Protocol changes

`protocol/device-gateway.yaml`:

- cloud→device: `ota_offer` (version, URL, SHA-256, size, compatible,
  mandatory, optional install window), `ota_cancel`
- device→cloud: `ota_state` (phase, version, active slot, progress, last error)
- `heartbeat` gains `os_version` and `slot`

`protocol/local-openapi.yaml` (phone sideload over SoftAP):

- `GET /v1/ota/status`
- `POST /v1/ota/upload/init` → `{upload_id}` (version, size, SHA-256, chunk size)
- `PUT /v1/ota/upload/{id}/chunk/{n}` — **resumable**
- `POST /v1/ota/upload/{id}/commit` — verify digest and signature, then install

Chunked and resumable is a requirement, not polish: SoftAP links drop when the
phone's screen sleeps or it hops networks mid-transfer.

### Cloud

New `cloud/internal/api/ota.go`:

- Master-admin bundle registry: register version, compatible string, size,
  SHA-256; object storage for bundle bytes
- Short-lived signed download URLs issued to devices
- Update triggers: per-device, and per-org channel (`stable` / `beta`)

### Mobile (`apps/mobile`)

- Device detail shows `os_version` and an update-available badge
- One-tap cloud update with live progress driven by `ota_state`
- Sideload flow: download bundle to phone → join `NEXIQ-XXXX` → chunked
  resumable upload with progress → watch until the device reports `good`

### Player (`player/`)

- Video through `flutterpi_gstreamer_video_player` behind a **per-board codec
  policy**: Pi 3/4 use `v4l2h264dec` with an explicit software fallback;
  Pi 5 uses HEVC hardware and software H.264.
- **Fallback to software decode must be detected and reported upstream**, not
  silent — a device quietly software-decoding at high CPU should surface in the
  fleet console rather than hide until it drops frames.
- Fluid-animation work concentrates on the onboarding wizard and playlist
  transitions, where motion is actually visible, not on steady-state playback.
- Media cache on p4 with LRU eviction sized to the partition.

## Repository layout

`os/` is deleted and rebuilt as a Buildroot **external tree** (`BR2_EXTERNAL`),
so upstream Buildroot stays a pinned, unpatched checkout:

```
os/
  buildroot/
    external.desc / external.mk / Config.in
    configs/   nexiq_rpi3_64_defconfig, nexiq_rpi4_64_defconfig, nexiq_rpi5_defconfig
    package/   nexiqd/  nexiq-player/  nexiq-recovery/
    board/nexiq/
      common/rootfs-overlay/   systemd units, fw_env.config, rauc system.conf, wpa templates
      common/post-build.sh  post-image.sh  genimage.cfg.in
      rpi3-64/ rpi4-64/ rpi5/  per-board config.txt and DTB bits
    patches/
  rauc/    system.conf, development keys (production keys never in repo)
  docker/  Dockerfile + build.sh
```

`nexiqd` and the Flutter bundle become **Buildroot packages** rather than files
copied in by a shell script — that is what makes them part of a reproducible
image and lets RAUC bundle them atomically.

## Build environment

The build host is Windows 11, and Buildroot requires Linux. It **must** build
on a Linux-native filesystem — never a bind mount to `C:\`. A Windows bind
mount is both very slow and case-insensitive, which breaks Buildroot in
confusing ways hours into a build. `os/docker/build.sh` enforces a Docker
**named volume** (or a WSL2 ext4 home) so this cannot be got wrong by accident.

## Testing strategy

- **QEMU** (`qemu_aarch64_virt`) covers `nexiqd`, the OTA state machine and
  RAUC logic. Anything touching DRM/KMS or codecs requires real hardware.
- **Serial console (`enable_uart=1`) from the first commit.** Headless
  Buildroot bring-up without UART is debugging blind.
- **`sqfsload` is validated on hardware in week one.** There is a known class
  of `sqfsload` abort bugs in some U-Boot versions, and the entire boot design
  depends on it; the pinned U-Boot version must be proven early, not late.
- **Rollback is proven by deliberately building a broken image** and confirming
  unattended recovery — including the double-failure path into `recovery.cpio`.
- **Power-yank loop** against the read-only rootfs and ext4 data partition.
- Per-board codec validation on actual Pi 3, Pi 4 and Pi 5 units.

## Risks

| Risk | Mitigation |
|---|---|
| Buildroot bring-up loses what Debian gave free: Wi-Fi firmware + regdomain, wpa_supplicant/SoftAP, BT, tz/locale, watchdog, log persistence, NTP without RTC | Explicit checklist in spec 1; each item a named task with a hardware acceptance test |
| No `apt` for field hotfixes | Mitigated by the OTA system itself — this is why specs 2–3 follow immediately |
| `sqfsload` U-Boot bug class | Validate on hardware in week one against the pinned version; fall back to kernel-on-FAT with A/B subdirectories if it proves unreliable |
| DTBs are not atomically versioned with the kernel (they live on the immutable boot partition so the Pi firmware can apply `vc4-kms-v3d`) | Pin the kernel series for the life of a product image; treat new DTBs as a rare bootloader-class operation, out of v1 OTA scope; documented exit is `sqfsload` of the DTB plus overlay handling moved into U-Boot |
| Pi 5 lacks H.264 hardware decode | Per-board codec policy; software H.264 on Pi 5 with reported fallback |
| Pi 5 differs from earlier boards in more than the SoC: its console is the RP1 debug UART `ttyAMA10` and `miniuart-bt`/`gpu_mem` do not apply | Per-board `uboot-env.txt` and defconfig fragment; the bring-up checklist names the debug connector explicitly for Pi 5 |
| `nexiqd` depends on NetworkManager (`nmcli`) rather than wpa_supplicant directly, so a minimal image silently loses all Wi-Fi provisioning | NetworkManager selected by nexiqd's own Config.in; covered by `os/tests/bringup-checklist.sh` |
| State that must survive reboot is easy to lose to the read-only root (NM profiles, journal, device identity) | All three relocated to the data partition, each asserted by a test, each with a reboot-survival hardware check |
| Silent software-decode fallback | Detect and report upstream as a device health signal |
| Debugging a novel OS *and* a novel update mechanism at once (accepted risk — direct-to-Buildroot was chosen over the staged path) | Serial console from commit one; milestone-ordered bring-up; `recovery.cpio` so no failure needs physical access; the deleted `os/` Debian recipe archived as a tarball (it was untracked, so git history does not hold it) |
| A/B doubles rootfs storage | 512 MB slots against a ~200 MB image leaves generous headroom |

## Decomposition

Five sequenced specs plus cleanup. Each is independently demonstrable, and
each gets its own spec → plan → implementation cycle.

| # | Spec | Done when |
|---|---|---|
| 0 | **Cleanup** — delete `pi-build/` and `os/`, update README and `.gitignore` | Repo clean; ~4.9 GB reclaimed on disk |
| 1 | **OS foundation** — external tree, 3 board defconfigs, U-Boot chainload, squashfs root, splash, systemd, nexiqd + player packages, serial console, Docker build wrapper | A real Pi 4 cold-boots to the player in under 8 s |
| 2 | **A/B + RAUC + recovery** — partitioning, U-Boot boot script and env, RAUC config, bundle build and signing, `recovery.cpio`, health gate, watchdog | A deliberately broken bundle rolls back unattended |
| 3 | **OTA control plane** — protocol additions, cloud bundle registry, `nexiqd` OTA agent (cloud pull) | A device updates from the cloud console |
| 4 | **Phone sideload + mobile OTA UI** — local API chunked upload, Expo OTA screens | A device with no internet updates from the phone |
| 5 | **Player media engine** — gstreamer video, per-board codec policy, fallback reporting, cache eviction, animation pass | 1080p plays on Pi 3/4/5 with fallback correctly reported |

Spec 1 is the next thing to plan in detail.
