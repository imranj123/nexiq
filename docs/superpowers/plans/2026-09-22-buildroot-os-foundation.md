# Buildroot OS Foundation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the Raspberry Pi OS Lite image with a Buildroot appliance image that cold-boots ARM64 Raspberry Pis into the existing flutter-pi player from a read-only squashfs root, via a chainloaded U-Boot.

**Architecture:** A Buildroot `BR2_EXTERNAL` tree in `os/buildroot/` builds four board images (Pi 3, Zero 2 W, Pi 4, Pi 5) from one common config fragment. The Raspberry Pi firmware chainloads a single `rpi_arm64` U-Boot binary, which loads the kernel `Image` out of the squashfs rootfs with `sqfsload` and forwards the firmware-built FDT to Linux. `nexiqd` (Go) and the player (Flutter) become Buildroot packages so the image is reproducible. A/B slot selection, RAUC and OTA are **out of scope here** — this plan boots slot A only and leaves the partition table and boot script shaped so spec 2 can add A/B without re-cutting them.

**Tech Stack:** Buildroot 2026.02, U-Boot `rpi_arm64`, Linux (Buildroot's rpi kernel), systemd, squashfs/zstd, flutter-pi + flutter-engine (upstream Buildroot packages), Flutter SDK 3.29.2 (pinned by Buildroot's `host-flutter-sdk-bin`), Go 1.22, genimage, Docker.

**Spec:** `docs/superpowers/specs/2026-09-22-appliance-os-ota-design.md`

## Global Constraints

Copied verbatim from the spec. Every task's requirements implicitly include these.

- **ARM64 only.** Hardware floor Pi 3 and newer. Targets: Pi 3 B/B+/CM3/CM3+, Pi Zero 2 W, Pi 4 B/400/CM4/CM4s, Pi 5 B/500. No 32-bit ARMv7 userspace. Pi 2 is dropped. ARMv6 (Pi 1 / Zero / Zero W) can never run Flutter.
- **Image under 250 MB.** Cold boot to first player frame **under 8 seconds** on Pi 4.
- **Root filesystem is read-only squashfs.** Only p4 (ext4) is writable; `/var`, `/tmp` and `/run` are tmpfs.
- **Boot partition is immutable to OTA.** Contents: Pi firmware blobs, base DTBs + overlays, `config.txt`, `u-boot.bin`, `splash.bmp`, `recovery.cpio`, `uboot.env`. Only `uboot.env` is ever written.
- **Kernel `Image` lives inside the squashfs slot**, loaded via `sqfsload`. DTBs stay on the boot partition because the Pi firmware is the stage that applies `dtoverlay=vc4-kms-v3d`, without which there is no KMS and flutter-pi cannot run.
- **`dtoverlay=vc4-kms-v3d` is mandatory.** flutter-pi requires KMS/DRI.
- **Serial console from the first commit.** On Bluetooth-capable Pis (Zero 2 W, 3, 4, CM4) this requires `dtoverlay=miniuart-bt` to hand UART0 to the console; Bluetooth moves to the mini-UART.
- **systemd is mandatory, not a preference.** `BR2_PACKAGE_FLUTTER_PI` hard-depends on `BR2_PACKAGE_SYSTEMD`.
- **glibc toolchain required.** `BR2_PACKAGE_FLUTTER_PI` depends on `BR2_TOOLCHAIN_USES_GLIBC`, `BR2_INSTALL_LIBSTDCPP`, `BR2_USE_WCHAR`, `!BR2_STATIC_LIBS`, gcc ≥ 5 (host and target), `BR2_PACKAGE_HAS_LIBGBM`, `BR2_PACKAGE_HAS_UDEV`.
- **Buildroot must build on a Linux-native filesystem.** Never a bind mount to `C:\` — a Windows bind mount is slow and case-insensitive and breaks Buildroot hours into a build.
- **Partition sizes:** p1 FAT32 256 MB, p2 ROOT_A squashfs 512 MB, p3 ROOT_B squashfs 512 MB, p4 DATA ext4. MBR, not GPT — exactly four primaries, so no extended partition. All references by PARTUUID.
- **Flutter app install path** follows Buildroot's Flutter convention: `/usr/share/flutter/<pkg_name>/<runtime_mode>/` containing `lib/libapp.so` and `data/flutter_assets/`.

## A note on testing this kind of work

Buildroot and bootloader work has no unit-test surface. The honest analogue of TDD here, used throughout this plan:

- **Automated, cheap (seconds):** assertions over config files, defconfigs, package files and generated scripts. These run without a build and are the tests written first.
- **Automated, build-gated (30–120 min):** assertions over the *produced image* — squashfs contents, boot partition contents via `mdir`, partition table via `sfdisk -l`. Marked **[build-gated]**.
- **Manual, hardware:** boot behaviour, serial output, boot timing, `sqfsload` correctness. Marked **[hardware]** with an exact procedure and expected output. These cannot be faked and must not be claimed as passing without the serial log.

Never report a **[build-gated]** or **[hardware]** step as passing without pasting its actual output.

## File Structure

| Path | Responsibility |
|---|---|
| `os/docker/Dockerfile` | Debian build container with Buildroot's host dependencies |
| `os/docker/build.sh` | Entry point; refuses non-Linux-native build dirs; pins Buildroot version |
| `os/buildroot/external.desc` | `BR2_EXTERNAL` name/desc |
| `os/buildroot/external.mk` | Includes our package `.mk` files |
| `os/buildroot/Config.in` | Sources our package `Config.in` files |
| `os/buildroot/configs/nexiq_common.fragment` | Every NEXIQ-specific Buildroot symbol, shared by all boards |
| `os/buildroot/configs/nexiq_{rpi3_64,rpizero2w_64,rpi4_64,rpi5}_defconfig` | Generated per-board defconfigs |
| `os/buildroot/scripts/gen-defconfig.sh` | Regenerates a board defconfig from upstream + fragment |
| `os/buildroot/board/nexiq/common/uboot.fragment` | U-Boot symbols Buildroot's `rpi_arm64` lacks (squashfs, bootcount, splash) |
| `os/buildroot/board/nexiq/common/boot.cmd` | U-Boot boot script source (slot select + `sqfsload` + splash) |
| `os/buildroot/board/nexiq/common/genimage.cfg.in` | Partition layout template |
| `os/buildroot/board/nexiq/common/post-build.sh` | Rootfs fixups (fstab, machine-id, os-release) |
| `os/buildroot/board/nexiq/common/post-image.sh` | Builds `splash.bmp`, expands genimage template, runs genimage |
| `os/buildroot/board/nexiq/common/rootfs-overlay/` | systemd units, tmpfs mounts, sysctl |
| `os/buildroot/board/nexiq/<board>/config.txt` | Per-board Pi firmware config |
| `os/buildroot/package/nexiqd/` | Go daemon as a Buildroot package |
| `os/buildroot/package/nexiq-player/` | Flutter app as a Buildroot package |
| `os/tests/assert.sh` | Shared assertion helpers |
| `os/tests/*.sh` | One test script per task |
| `os/README.md` | How to build and flash |

---

### Task 1: Delete the legacy image trees

Spec 0. Nothing depends on these; doing it first means every later task works in a clean tree.

**Files:**
- Delete: `pi-build/` (entire tree, 11 tracked files, ~4.9 GB untracked on disk)
- Delete: `os/` (entire existing tree — `pimod/`, `plymouth/`, `scripts/`, `systemd/`)
- Modify: `.gitignore` (drop the now-meaningless `pi-build/emu/*.qcow2` line)
- Modify: `README.md:55` and `README.md:170-172`
- Test: `os/tests/no-legacy.sh`

**Interfaces:**
- Consumes: nothing.
- Produces: an empty `os/` namespace for Task 2. **The old `os/systemd/*.service` files are deleted but their content is reproduced verbatim in Task 6 and Task 7** — do not try to recover them from git; the replacements differ.

- [ ] **Step 1: Write the failing test**

Create `os/tests/assert.sh`:

```bash
#!/usr/bin/env bash
# Shared assertion helpers for NEXIQ OS tests.
set -uo pipefail

_fails=0

fail() { printf 'FAIL: %s\n' "$1" >&2; _fails=$((_fails+1)); }
pass() { printf 'ok: %s\n' "$1"; }

assert_absent() {
  if [ -e "$1" ]; then fail "$1 should not exist"; else pass "$1 absent"; fi
}

assert_file() {
  if [ -f "$1" ]; then pass "$1 exists"; else fail "$1 missing"; fi
}

assert_grep() { # file pattern description
  if grep -qE "$2" "$1" 2>/dev/null; then pass "$3"; else fail "$3 (pattern '$2' not in $1)"; fi
}

assert_no_grep() { # file-or-dir pattern description
  if grep -rqE "$2" "$1" 2>/dev/null; then fail "$3 (pattern '$2' still present in $1)"; else pass "$3"; fi
}

finish() {
  if [ "$_fails" -gt 0 ]; then printf '\n%d assertion(s) failed\n' "$_fails" >&2; exit 1; fi
  printf '\nall assertions passed\n'; exit 0
}
```

Create `os/tests/no-legacy.sh`:

```bash
#!/usr/bin/env bash
# Task 1: the legacy image trees are gone and nothing references them.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

assert_absent pi-build
assert_absent os/pimod
assert_absent os/plymouth
assert_absent os/scripts/install-kiosk.sh
assert_absent os/systemd

assert_no_grep .gitignore 'pi-build' '.gitignore has no pi-build entry'
assert_no_grep README.md  'pi-build' 'README has no pi-build reference'
assert_no_grep README.md  'Plymouth|plymouth' 'README no longer mentions Plymouth'
assert_no_grep README.md  'pimod' 'README no longer mentions pimod'

finish
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `bash os/tests/no-legacy.sh`
Expected: FAIL — `pi-build should not exist`, `os/pimod should not exist`, plus the README/gitignore assertions failing.

- [ ] **Step 3: Delete the trees**

```bash
git rm -r --quiet pi-build
git rm -r --quiet os/pimod os/plymouth os/scripts os/systemd
rm -rf pi-build          # remove the ~4.9 GB of untracked QEMU artifacts too
```

- [ ] **Step 4: Remove the stale .gitignore entry**

In `.gitignore`, delete the line:

```
pi-build/emu/*.qcow2
```

Leave every other line untouched — `*.img`, `*.img.xz`, `build/` and `daemon/nexiqd` all still apply.

- [ ] **Step 5: Update the README**

Replace the repository-layout line at `README.md:55`:

```text
pi-build/              Legacy digi-menu image tooling (superseded by os/)
```

with:

```text
os/buildroot/          Buildroot external tree: appliance OS image (ARM64 Pi 3+)
os/docker/             Containerised build environment for the OS image
os/tests/              Image and config assertions
```

Replace the whole `## Legacy digi-menu` section (`README.md:170-172`) with:

```markdown
## Appliance OS

The device runs a Buildroot-built appliance image: a read-only squashfs root,
U-Boot chainloaded by the Raspberry Pi firmware, systemd, `nexiqd`, and the
flutter-pi player. There is no Debian, no `apt`, no Chromium and no desktop
session on the appliance. See `os/README.md` to build and flash it.

The previous Raspberry Pi OS Lite + pimod recipe and the older Node + Chromium
kiosk tooling have both been removed.
```

Also update the two stale claims earlier in the README: the boot-flow section that describes Plymouth, and the `os/` rows in the component and layout tables. Every remaining mention of Plymouth, pimod or `install-kiosk.sh` must go — the test enforces this.

- [ ] **Step 6: Run the test to verify it passes**

Run: `bash os/tests/no-legacy.sh`
Expected: PASS — `all assertions passed`.

- [ ] **Step 7: Commit**

```bash
git add -A .gitignore README.md os/tests
git commit -m "chore(os): remove legacy pimod and digi-menu image trees

Deletes pi-build/ (legacy Node + Chromium kiosk plus QEMU artifacts) and the
Raspberry Pi OS Lite pimod recipe in os/. Both are superseded by the Buildroot
appliance image. pi-build/ remains in git history; os/ was untracked and was archived to a tarball before deletion.

Adds os/tests/ assertion helpers and a regression test that keeps references
to the removed trees from coming back.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_015CUyN3f2QMujmFs3xSxeC7"
```

---

### Task 2: Containerised build environment

Buildroot needs Linux and a Linux-native filesystem. This task makes the wrong thing impossible rather than documented.

**Files:**
- Create: `os/docker/Dockerfile`
- Create: `os/docker/build.sh`
- Create: `os/README.md`
- Test: `os/tests/build-env.sh`

**Interfaces:**
- Consumes: nothing.
- Produces: `os/docker/build.sh <board> [make-args…]`, where `<board>` is one of `rpi3_64`, `rpizero2w_64`, `rpi4_64`, `rpi5`. It guarantees `$BR_WORKDIR=/work` inside the container is a Docker **named volume** called `nexiq-br-<board>`, and that the repo is mounted read-only at `/repo`. Later tasks assume Buildroot lives at `/work/buildroot` and output at `/work/buildroot/output/images/`.
- Produces: `BUILDROOT_VERSION=2026.02` as the single pinned version, defined in `os/docker/build.sh`.

- [ ] **Step 1: Write the failing test**

Create `os/tests/build-env.sh`:

```bash
#!/usr/bin/env bash
# Task 2: the build wrapper exists and refuses non-Linux-native build dirs.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

assert_file os/docker/Dockerfile
assert_file os/docker/build.sh
assert_file os/README.md

assert_grep os/docker/build.sh 'BUILDROOT_VERSION=2026\.02' 'Buildroot version is pinned to 2026.02'
assert_grep os/docker/build.sh 'nexiq-br-' 'build.sh uses a named volume per board'
assert_grep os/docker/build.sh '/repo:ro|:/repo:ro' 'repo is mounted read-only'
assert_grep os/docker/build.sh 'rpi3_64|rpizero2w_64|rpi4_64|rpi5' 'build.sh validates the board argument'

# The guard must reject a Windows-style or bind-mounted build dir.
if grep -qE 'BR_WORKDIR|refuse|bind mount' os/docker/build.sh; then
  pass 'build.sh documents/enforces the Linux-native volume rule'
else
  fail 'build.sh has no Linux-native volume guard'
fi

# Dockerfile must install Buildroot's mandatory host packages.
for p in build-essential bc rsync cpio unzip file wget python3 bzip2 git; do
  assert_grep os/docker/Dockerfile "$p" "Dockerfile installs $p"
done

if [ -x os/docker/build.sh ]; then pass 'build.sh is executable'; else fail 'build.sh is not executable'; fi

# An unknown board must be rejected without touching Docker.
out=$(bash os/docker/build.sh bogus_board 2>&1)
if printf '%s' "$out" | grep -qiE 'unknown board|usage'; then
  pass 'unknown board is rejected'
else
  fail "unknown board was not rejected (got: $out)"
fi

finish
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `bash os/tests/build-env.sh`
Expected: FAIL — `os/docker/Dockerfile missing`, `os/docker/build.sh missing`, `os/README.md missing`.

- [ ] **Step 3: Write the Dockerfile**

Create `os/docker/Dockerfile`:

```dockerfile
# Build environment for the NEXIQ appliance OS image.
# Buildroot requires Linux; this container is how the image is built from
# Windows or macOS hosts. The Buildroot tree itself MUST live on a Linux-native
# filesystem (a Docker named volume) — never a bind mount from the host.
FROM debian:bookworm-slim

ENV DEBIAN_FRONTEND=noninteractive

# Buildroot's mandatory and recommended host packages, plus what our
# post-image steps need: genimage deps, mtools (mdir/mcopy for FAT
# assertions), squashfs-tools, netpbm + imagemagick for splash conversion,
# and go for the nexiqd package's host build.
RUN apt-get update && apt-get install -y --no-install-recommends \
      build-essential \
      bc \
      bison \
      flex \
      bzip2 \
      cpio \
      file \
      git \
      gzip \
      libncurses-dev \
      libssl-dev \
      patch \
      perl \
      python3 \
      python3-setuptools \
      rsync \
      sed \
      tar \
      unzip \
      wget \
      xz-utils \
      ca-certificates \
      dosfstools \
      mtools \
      squashfs-tools \
      e2fsprogs \
      parted \
      fdisk \
      imagemagick \
      netpbm \
      libconfuse-dev \
      pkg-config \
    && rm -rf /var/lib/apt/lists/*

# Buildroot refuses to run as root.
RUN useradd -m -u 1000 -s /bin/bash br
RUN mkdir -p /work && chown br:br /work

USER br
WORKDIR /work
```

- [ ] **Step 4: Write the build wrapper**

Create `os/docker/build.sh`:

```bash
#!/usr/bin/env bash
# Build a NEXIQ appliance OS image inside the build container.
#
# Usage: os/docker/build.sh <board> [extra make args...]
#        <board> = rpi3_64 | rpizero2w_64 | rpi4_64 | rpi5
#
# The Buildroot tree lives in a Docker NAMED VOLUME (nexiq-br-<board>), never
# a bind mount from the host. A Windows bind mount is case-insensitive and very
# slow, and breaks Buildroot in confusing ways hours into a build. The repo is
# mounted read-only at /repo so a build can never mutate your working tree.
set -euo pipefail

BUILDROOT_VERSION=2026.02
IMAGE_TAG=nexiq-os-build:bookworm

usage() {
  cat >&2 <<'EOF'
usage: os/docker/build.sh <board> [extra make args...]
  board: rpi3_64 | rpizero2w_64 | rpi4_64 | rpi5

examples:
  os/docker/build.sh rpi4_64                 # full build
  os/docker/build.sh rpi4_64 menuconfig      # interactive config
  os/docker/build.sh rpi4_64 nexiqd-rebuild  # rebuild one package
EOF
  exit 2
}

BOARD="${1:-}"
case "$BOARD" in
  rpi3_64|rpizero2w_64|rpi4_64|rpi5) ;;
  ""|-h|--help) usage ;;
  *) echo "unknown board: $BOARD" >&2; usage ;;
esac
shift

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
VOLUME="nexiq-br-${BOARD}"
BR_WORKDIR=/work

docker build -q -t "$IMAGE_TAG" "$REPO_ROOT/os/docker" >/dev/null

docker volume create "$VOLUME" >/dev/null

# BR_WORKDIR is a named volume — Linux-native ext4 inside the VM. /repo is
# read-only. If you are tempted to bind mount the host here: don't.
docker run --rm -it \
  -v "${VOLUME}:${BR_WORKDIR}" \
  -v "${REPO_ROOT}:/repo:ro" \
  -e "BUILDROOT_VERSION=${BUILDROOT_VERSION}" \
  -e "BR2_EXTERNAL=/repo/os/buildroot" \
  -e "NEXIQ_BOARD=${BOARD}" \
  -w "${BR_WORKDIR}" \
  "$IMAGE_TAG" \
  bash -euo pipefail -c '
    if [ ! -d buildroot/.git ]; then
      echo "==> cloning Buildroot ${BUILDROOT_VERSION}"
      git clone --quiet --depth 1 --branch "${BUILDROOT_VERSION}" \
        https://gitlab.com/buildroot.org/buildroot.git buildroot
    fi
    cd buildroot
    git fetch --quiet --depth 1 origin "tag" "${BUILDROOT_VERSION}" 2>/dev/null || true
    git -c advice.detachedHead=false checkout --quiet "${BUILDROOT_VERSION}"

    if [ ! -f .config ]; then
      echo "==> configuring nexiq_${NEXIQ_BOARD}_defconfig"
      make BR2_EXTERNAL="${BR2_EXTERNAL}" "nexiq_${NEXIQ_BOARD}_defconfig"
    fi

    exec make BR2_EXTERNAL="${BR2_EXTERNAL}" "$@"
  ' -- "$@"
```

Make it executable:

```bash
chmod +x os/docker/build.sh
```

- [ ] **Step 5: Write os/README.md**

Create `os/README.md`:

```markdown
# NEXIQ Appliance OS

A Buildroot-built appliance image for ARM64 Raspberry Pis: read-only squashfs
root, U-Boot chainloaded by the Pi firmware, systemd, `nexiqd`, and the
flutter-pi player. No Debian, no `apt`, no desktop session.

Supported boards: Pi 3 B/B+/CM3/CM3+, Pi Zero 2 W, Pi 4 B/400/CM4/CM4s,
Pi 5 B/500. ARM64 only — ARMv6 boards (Pi 1, Zero, Zero W) cannot run Flutter,
and 32-bit ARMv7 is not built.

## Build

Requires Docker. Works from Windows, macOS or Linux hosts.

```bash
os/docker/build.sh rpi4_64
```

The Buildroot tree lives in a Docker named volume (`nexiq-br-<board>`), not in
your working tree. This is deliberate: Buildroot must build on a Linux-native
filesystem, and a Windows bind mount is both slow and case-insensitive. The
first build takes 1–2 hours; later builds are incremental.

Output: `/work/buildroot/output/images/sdcard.img` inside the volume. Copy it
out with:

```bash
docker run --rm -v nexiq-br-rpi4_64:/work -v "$PWD:/out" debian:bookworm-slim \
  cp /work/buildroot/output/images/sdcard.img /out/
```

Other targets:

```bash
os/docker/build.sh rpi4_64 menuconfig        # interactive config
os/docker/build.sh rpi4_64 nexiqd-rebuild    # rebuild just nexiqd
os/docker/build.sh rpi4_64 nexiq-player-rebuild
```

## Flash

```bash
sudo dd if=sdcard.img of=/dev/sdX bs=4M conv=fsync status=progress
```

Or use Raspberry Pi Imager's "Use custom" option.

## Serial console

Enabled on every board. Connect 3.3 V USB-UART to GPIO14 (TXD, pin 8),
GPIO15 (RXD, pin 10) and GND (pin 6), then `screen /dev/ttyUSB0 115200`.
On Bluetooth-capable boards the `miniuart-bt` overlay gives the console UART0
and moves Bluetooth to the mini-UART.

## Tests

```bash
for t in os/tests/*.sh; do bash "$t" || exit 1; done
```

Tests marked `[build-gated]` need a completed build; those marked `[hardware]`
are manual procedures with expected serial output.
```

- [ ] **Step 6: Run the test to verify it passes**

Run: `bash os/tests/build-env.sh`
Expected: PASS — `all assertions passed`.

- [ ] **Step 7: Verify the container actually builds**

Run: `docker build -t nexiq-os-build:bookworm os/docker`
Expected: builds successfully, ending in `naming to docker.io/library/nexiq-os-build:bookworm`.

Then confirm the guard rejects a bad board without starting Docker:

Run: `bash os/docker/build.sh bogus_board`
Expected: `unknown board: bogus_board` followed by the usage block, exit 2.

- [ ] **Step 8: Commit**

```bash
git add os/docker os/README.md os/tests/build-env.sh
git commit -m "build(os): add containerised Buildroot build environment

Pins Buildroot 2026.02 and builds it inside a Docker named volume so the tree
always lives on a Linux-native filesystem. A Windows bind mount is
case-insensitive and slow and breaks Buildroot hours into a build, so the
wrapper makes that impossible rather than documenting it. The repo is mounted
read-only so a build cannot mutate the working tree.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_015CUyN3f2QMujmFs3xSxeC7"
```

---

### Task 3: Buildroot external tree skeleton

**Files:**
- Create: `os/buildroot/external.desc`
- Create: `os/buildroot/external.mk`
- Create: `os/buildroot/Config.in`
- Test: `os/tests/external-tree.sh`

**Interfaces:**
- Consumes: `os/docker/build.sh` from Task 2.
- Produces: the `BR2_EXTERNAL` name **`NEXIQ`**, which makes the variable `$(BR2_EXTERNAL_NEXIQ_PATH)` available in every later `.mk` and defconfig. The repository root is `$(BR2_EXTERNAL_NEXIQ_PATH)/../..` — Task 6 and Task 7 rely on this to reach `daemon/` and `player/`.

- [ ] **Step 1: Write the failing test**

Create `os/tests/external-tree.sh`:

```bash
#!/usr/bin/env bash
# Task 3: the BR2_EXTERNAL tree is well-formed.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

assert_file os/buildroot/external.desc
assert_file os/buildroot/external.mk
assert_file os/buildroot/Config.in

assert_grep os/buildroot/external.desc '^name: *NEXIQ$' 'external name is NEXIQ'
assert_grep os/buildroot/external.desc '^desc:' 'external has a description'

# external.mk must include our packages by wildcard so adding one needs no edit.
assert_grep os/buildroot/external.mk 'BR2_EXTERNAL_NEXIQ_PATH' 'external.mk uses BR2_EXTERNAL_NEXIQ_PATH'
assert_grep os/buildroot/external.mk 'package/\*/\*\.mk' 'external.mk wildcard-includes package mk files'

assert_grep os/buildroot/Config.in 'BR2_EXTERNAL_NEXIQ_PATH' 'Config.in uses BR2_EXTERNAL_NEXIQ_PATH'

finish
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `bash os/tests/external-tree.sh`
Expected: FAIL — all three files missing.

- [ ] **Step 3: Write external.desc**

Create `os/buildroot/external.desc`:

```
name: NEXIQ
desc: NEXIQ digital signage appliance OS (ARM64 Raspberry Pi)
```

- [ ] **Step 4: Write external.mk**

Create `os/buildroot/external.mk`:

```make
################################################################################
# NEXIQ appliance OS — BR2_EXTERNAL package includes.
#
# $(BR2_EXTERNAL_NEXIQ_PATH) is os/buildroot; the repository root is therefore
# $(BR2_EXTERNAL_NEXIQ_PATH)/../.. — packages that build from in-repo sources
# (nexiqd, nexiq-player) resolve their source directories that way.
################################################################################

NEXIQ_REPO_ROOT = $(BR2_EXTERNAL_NEXIQ_PATH)/../..

include $(sort $(wildcard $(BR2_EXTERNAL_NEXIQ_PATH)/package/*/*.mk))
```

- [ ] **Step 5: Write Config.in**

Create `os/buildroot/Config.in`:

```
menu "NEXIQ appliance"

source "$BR2_EXTERNAL_NEXIQ_PATH/package/nexiqd/Config.in"
source "$BR2_EXTERNAL_NEXIQ_PATH/package/nexiq-player/Config.in"

endmenu
```

Note: this references package `Config.in` files created in Tasks 6 and 7. Buildroot will fail to configure until both exist, so create empty placeholders now that the later tasks fill in:

```bash
mkdir -p os/buildroot/package/nexiqd os/buildroot/package/nexiq-player
printf '# filled in by Task 6\n' > os/buildroot/package/nexiqd/Config.in
printf '# filled in by Task 7\n' > os/buildroot/package/nexiq-player/Config.in
```

- [ ] **Step 6: Run the test to verify it passes**

Run: `bash os/tests/external-tree.sh`
Expected: PASS — `all assertions passed`.

- [ ] **Step 7: Verify Buildroot accepts the tree**

Run: `bash os/docker/build.sh rpi4_64 list-defconfigs 2>&1 | tail -30`

Expected: the command runs (it will clone Buildroot on first use, which takes a few minutes) and prints Buildroot's defconfig list including `raspberrypi4_64_defconfig`. It will **fail** at the configure step with `nexiq_rpi4_64_defconfig: No such file` — that is expected and is what Task 4 fixes. What this step proves is that `external.desc`, `external.mk` and `Config.in` parse without error.

- [ ] **Step 8: Commit**

```bash
git add os/buildroot
git commit -m "build(os): add NEXIQ Buildroot external tree skeleton

Declares BR2_EXTERNAL name NEXIQ so \$(BR2_EXTERNAL_NEXIQ_PATH) is available to
defconfigs and packages, and wildcard-includes package mk files so adding a
package needs no edit here.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_015CUyN3f2QMujmFs3xSxeC7"
```

---

### Task 4: Common config fragment and four board defconfigs

This is the task that decides what the OS *is*. It is large because the fragment is the single source of truth for every NEXIQ-specific symbol.

**Files:**
- Create: `os/buildroot/configs/nexiq_common.fragment`
- Create: `os/buildroot/scripts/gen-defconfig.sh`
- Create: `os/buildroot/configs/nexiq_rpi3_64_defconfig` (generated)
- Create: `os/buildroot/configs/nexiq_rpizero2w_64_defconfig` (generated)
- Create: `os/buildroot/configs/nexiq_rpi4_64_defconfig` (generated)
- Create: `os/buildroot/configs/nexiq_rpi5_defconfig` (generated)
- Test: `os/tests/defconfigs.sh`

**Interfaces:**
- Consumes: `$(BR2_EXTERNAL_NEXIQ_PATH)` from Task 3.
- Produces: four defconfig names consumed by `os/docker/build.sh`: `nexiq_rpi3_64_defconfig`, `nexiq_rpizero2w_64_defconfig`, `nexiq_rpi4_64_defconfig`, `nexiq_rpi5_defconfig`.
- Produces: the upstream base each derives from — `raspberrypi3_64_defconfig`, `raspberrypizero2w_64_defconfig`, `raspberrypi4_64_defconfig`, `raspberrypi5_defconfig`. Note Pi 5's upstream defconfig has **no** `_64` suffix; it is 64-bit only.
- Produces: `BR2_ROOTFS_POST_BUILD_SCRIPT` → `board/nexiq/common/post-build.sh` and `BR2_ROOTFS_POST_IMAGE_SCRIPT` → `board/nexiq/common/post-image.sh`, both created in Task 8.

- [ ] **Step 1: Write the failing test**

Create `os/tests/defconfigs.sh`:

```bash
#!/usr/bin/env bash
# Task 4: the common fragment carries every required symbol and all four
# board defconfigs exist and inherit it.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

F=os/buildroot/configs/nexiq_common.fragment
assert_file "$F"
assert_file os/buildroot/scripts/gen-defconfig.sh

# Mandatory per the spec's Global Constraints.
assert_grep "$F" '^BR2_INIT_SYSTEMD=y$'                  'systemd init (flutter-pi hard-depends on it)'
assert_grep "$F" '^BR2_TOOLCHAIN_BUILDROOT_GLIBC=y$'     'glibc toolchain (flutter-pi requires it)'
assert_grep "$F" '^BR2_TOOLCHAIN_BUILDROOT_CXX=y$'       'C++ support (flutter-engine requires libstdc++)'
assert_grep "$F" '^BR2_USE_WCHAR=y$'                     'wchar support (flutter-engine requires it)'
assert_grep "$F" '^BR2_TARGET_ROOTFS_SQUASHFS=y$'        'squashfs rootfs'
assert_grep "$F" '^# BR2_TARGET_ROOTFS_EXT2 is not set$' 'no ext2 rootfs image'
assert_grep "$F" '^# BR2_TARGET_ROOTFS_TAR is not set$'  'no tar rootfs image'
assert_grep "$F" '^BR2_PACKAGE_FLUTTER_PI=y$'            'flutter-pi enabled'
assert_grep "$F" '^BR2_PACKAGE_MESA3D=y$'                'mesa3d for GLES/GBM'
assert_grep "$F" '^BR2_PACKAGE_MESA3D_OPENGL_ES=y$'      'OpenGL ES (flutter-pi needs a GLES backend)'
assert_grep "$F" '^BR2_TARGET_UBOOT=y$'                  'U-Boot built'
assert_grep "$F" 'BR2_TARGET_UBOOT_BOARD_DEFCONFIG="rpi_arm64"' 'single rpi_arm64 U-Boot for all ARM64 Pis'
assert_grep "$F" 'BR2_TARGET_UBOOT_CONFIG_FRAGMENT_FILES'       'U-Boot config fragment applied'
assert_grep "$F" 'BR2_TARGET_UBOOT_BOOT_SCRIPT'                 'U-Boot boot script built'
assert_grep "$F" 'BR2_ROOTFS_POST_BUILD_SCRIPT'                 'post-build script wired'
assert_grep "$F" 'BR2_ROOTFS_POST_IMAGE_SCRIPT'                 'post-image script wired'
assert_grep "$F" '^BR2_PACKAGE_HOST_GENIMAGE=y$'                'genimage available'
assert_grep "$F" '^BR2_PACKAGE_NEXIQD=y$'                       'nexiqd enabled'
assert_grep "$F" '^BR2_PACKAGE_NEXIQ_PLAYER=y$'                 'nexiq-player enabled'
assert_grep "$F" '^BR2_PACKAGE_WPA_SUPPLICANT=y$'               'wpa_supplicant for Wi-Fi and SoftAP'
assert_grep "$F" '^BR2_PACKAGE_RPI_FIRMWARE=y$'                 'Pi firmware blobs on the boot partition'
assert_grep "$F" '^BR2_TARGET_GENERIC_GETTY_PORT="ttyS0"|BR2_TARGET_GENERIC_GETTY_PORT="ttyAMA0"' 'serial getty configured'

# Read-only root: no ext4 rootfs and the spec forbids a writable root.
assert_grep "$F" '^BR2_TARGET_ROOTFS_SQUASHFS4_ZSTD=y$'  'zstd-compressed squashfs'

# Flutter-pi must NOT pull the gstreamer video plugin yet: that is spec 5.
assert_no_grep "$F" '^BR2_PACKAGE_FLUTTER_PI_GSTREAMER_VIDEO_PLAYER_PLUGIN=y$' \
  'gstreamer video plugin deferred to spec 5'

# All four boards, each inheriting the fragment.
for b in rpi3_64 rpizero2w_64 rpi4_64 rpi5; do
  d="os/buildroot/configs/nexiq_${b}_defconfig"
  assert_file "$d"
  assert_grep "$d" '^BR2_aarch64=y$'                 "nexiq_${b} is ARM64"
  assert_grep "$d" '^BR2_INIT_SYSTEMD=y$'            "nexiq_${b} has systemd"
  assert_grep "$d" '^BR2_PACKAGE_FLUTTER_PI=y$'      "nexiq_${b} has flutter-pi"
  assert_grep "$d" '^BR2_TARGET_ROOTFS_SQUASHFS=y$'  "nexiq_${b} has squashfs root"
  assert_grep "$d" '^BR2_PACKAGE_NEXIQD=y$'          "nexiq_${b} has nexiqd"
  assert_no_grep "$d" '^BR2_arm=y$'                  "nexiq_${b} is not 32-bit"
done

finish
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `bash os/tests/defconfigs.sh`
Expected: FAIL — `os/buildroot/configs/nexiq_common.fragment missing` and all four defconfigs missing.

- [ ] **Step 3: Write the common fragment**

Create `os/buildroot/configs/nexiq_common.fragment`:

```
# NEXIQ appliance — symbols applied on top of an upstream Raspberry Pi
# defconfig by scripts/gen-defconfig.sh. This file is the single source of
# truth for what makes an image a NEXIQ image; never hand-edit the generated
# nexiq_*_defconfig files.

# ---- Toolchain -------------------------------------------------------------
# flutter-pi/flutter-engine hard-require glibc, C++, wchar and dynamic libs.
BR2_TOOLCHAIN_BUILDROOT_GLIBC=y
BR2_TOOLCHAIN_BUILDROOT_CXX=y
BR2_USE_WCHAR=y
BR2_ENABLE_LOCALE=y
# BR2_STATIC_LIBS is not set

# ---- Init and base system --------------------------------------------------
# systemd is mandatory: BR2_PACKAGE_FLUTTER_PI depends on BR2_PACKAGE_SYSTEMD.
BR2_INIT_SYSTEMD=y
BR2_SYSTEM_ENABLE_NLS=y
BR2_TARGET_GENERIC_HOSTNAME="nexiq"
BR2_TARGET_GENERIC_ISSUE="NEXIQ Signage"
BR2_SYSTEM_BIN_SH_BASH=y
BR2_PACKAGE_BASH=y
BR2_PACKAGE_UTIL_LINUX=y
BR2_PACKAGE_UTIL_LINUX_BINARIES=y

# Serial console on every board. On Bluetooth-capable Pis the miniuart-bt
# overlay in config.txt hands UART0 to the console; see board/nexiq/*/config.txt.
BR2_TARGET_GENERIC_GETTY=y
BR2_TARGET_GENERIC_GETTY_PORT="ttyAMA0"
BR2_TARGET_GENERIC_GETTY_BAUDRATE_115200=y

# ---- Root filesystem: read-only squashfs -----------------------------------
BR2_TARGET_ROOTFS_SQUASHFS=y
BR2_TARGET_ROOTFS_SQUASHFS4_ZSTD=y
# BR2_TARGET_ROOTFS_EXT2 is not set
# BR2_TARGET_ROOTFS_TAR is not set

# ---- Graphics: KMS/DRM for flutter-pi --------------------------------------
BR2_PACKAGE_MESA3D=y
BR2_PACKAGE_MESA3D_GALLIUM_DRIVER_VC4=y
BR2_PACKAGE_MESA3D_GALLIUM_DRIVER_V3D=y
BR2_PACKAGE_MESA3D_GBM=y
BR2_PACKAGE_MESA3D_OPENGL_ES=y
BR2_PACKAGE_MESA3D_OPENGL_EGL=y
BR2_PACKAGE_LIBDRM=y

# ---- flutter-pi ------------------------------------------------------------
# The gstreamer video/audio plugins are deliberately NOT enabled here; the
# player's media engine is spec 5 and pulls in a large gstreamer stack.
BR2_PACKAGE_FLUTTER_PI=y
BR2_PACKAGE_FLUTTER_PI_TEXT_INPUT_PLUGIN=y
BR2_PACKAGE_FLUTTER_PI_RAW_KEYBOARD_PLUGIN=y

# ---- NEXIQ packages --------------------------------------------------------
BR2_PACKAGE_NEXIQD=y
BR2_PACKAGE_NEXIQ_PLAYER=y

# ---- Networking: Wi-Fi client and SoftAP ----------------------------------
BR2_PACKAGE_WPA_SUPPLICANT=y
BR2_PACKAGE_WPA_SUPPLICANT_NL80211=y
BR2_PACKAGE_WPA_SUPPLICANT_AP_SUPPORT=y
BR2_PACKAGE_WPA_SUPPLICANT_CLI=y
BR2_PACKAGE_WPA_SUPPLICANT_PASSPHRASE=y
BR2_PACKAGE_HOSTAPD=y
BR2_PACKAGE_HOSTAPD_DRIVER_NL80211=y
BR2_PACKAGE_DNSMASQ=y
BR2_PACKAGE_IW=y
BR2_PACKAGE_WIRELESS_REGDB=y
BR2_PACKAGE_RPI_WIFI_FIRMWARE=y
BR2_PACKAGE_CA_CERTIFICATES=y
BR2_PACKAGE_LIBCURL=y

# Time without an RTC: systemd-timesyncd needs no extra package, but the
# tzdata set does.
BR2_PACKAGE_TZDATA=y
BR2_TARGET_TZ_INFO=y

# ---- Firmware and bootloader ----------------------------------------------
BR2_PACKAGE_RPI_FIRMWARE=y
BR2_PACKAGE_RPI_FIRMWARE_INSTALL_DTBS=y

# One U-Boot binary covers every ARM64 Pi (CONFIG_TARGET_RPI_ARM64). The
# fragment adds SquashFS, bootcount and splash support, which rpi_arm64
# does not ship.
BR2_TARGET_UBOOT=y
BR2_TARGET_UBOOT_BUILD_SYSTEM_KCONFIG=y
BR2_TARGET_UBOOT_USE_DEFCONFIG=y
BR2_TARGET_UBOOT_BOARD_DEFCONFIG="rpi_arm64"
BR2_TARGET_UBOOT_CONFIG_FRAGMENT_FILES="$(BR2_EXTERNAL_NEXIQ_PATH)/board/nexiq/common/uboot.fragment"
BR2_TARGET_UBOOT_NEEDS_DTC=y
BR2_TARGET_UBOOT_NEEDS_PYTHON3=y
BR2_TARGET_UBOOT_NEEDS_PYLIBFDT=y
BR2_TARGET_UBOOT_NEEDS_OPENSSL=y
BR2_TARGET_UBOOT_FORMAT_BIN=y
BR2_TARGET_UBOOT_BOOT_SCRIPT=y
BR2_TARGET_UBOOT_BOOT_SCRIPT_SOURCE="$(BR2_EXTERNAL_NEXIQ_PATH)/board/nexiq/common/boot.cmd"

# ---- Image assembly --------------------------------------------------------
BR2_PACKAGE_HOST_GENIMAGE=y
BR2_PACKAGE_HOST_DOSFSTOOLS=y
BR2_PACKAGE_HOST_MTOOLS=y
BR2_ROOTFS_OVERLAY="$(BR2_EXTERNAL_NEXIQ_PATH)/board/nexiq/common/rootfs-overlay"
BR2_ROOTFS_POST_BUILD_SCRIPT="$(BR2_EXTERNAL_NEXIQ_PATH)/board/nexiq/common/post-build.sh"
BR2_ROOTFS_POST_IMAGE_SCRIPT="$(BR2_EXTERNAL_NEXIQ_PATH)/board/nexiq/common/post-image.sh"
```

- [ ] **Step 4: Write the defconfig generator**

Create `os/buildroot/scripts/gen-defconfig.sh`:

```bash
#!/usr/bin/env bash
# Regenerate a NEXIQ board defconfig from an upstream Raspberry Pi defconfig
# plus configs/nexiq_common.fragment.
#
# Run INSIDE the build container, from the Buildroot source directory:
#   os/docker/build.sh rpi4_64 --   # then, in the shell:
#   /repo/os/buildroot/scripts/gen-defconfig.sh rpi4_64 raspberrypi4_64
#
# Board-to-upstream mapping (note Pi 5 has no _64 suffix upstream — it is
# 64-bit only):
#   rpi3_64        -> raspberrypi3_64
#   rpizero2w_64   -> raspberrypizero2w_64
#   rpi4_64        -> raspberrypi4_64
#   rpi5           -> raspberrypi5
set -euo pipefail

BOARD="${1:?usage: gen-defconfig.sh <nexiq-board> <upstream-board>}"
UPSTREAM="${2:?usage: gen-defconfig.sh <nexiq-board> <upstream-board>}"

EXT="${BR2_EXTERNAL:-/repo/os/buildroot}"
BASE="configs/${UPSTREAM}_defconfig"
FRAG="${EXT}/configs/nexiq_common.fragment"
OUT="${EXT}/configs/nexiq_${BOARD}_defconfig"

[ -f "$BASE" ] || { echo "missing upstream defconfig: $BASE" >&2; exit 1; }
[ -f "$FRAG" ] || { echo "missing fragment: $FRAG" >&2; exit 1; }

MERGED="$(mktemp)"
trap 'rm -f "$MERGED"' EXIT

# Later assignments win, so the fragment overrides the upstream base.
cat "$BASE" "$FRAG" > "$MERGED"

make BR2_EXTERNAL="$EXT" BR2_DEFCONFIG="$MERGED" defconfig
make BR2_EXTERNAL="$EXT" olddefconfig
make BR2_EXTERNAL="$EXT" savedefconfig BR2_DEFCONFIG="$OUT"

echo "wrote $OUT"
```

Make it executable:

```bash
chmod +x os/buildroot/scripts/gen-defconfig.sh
```

- [ ] **Step 5: Generate all four defconfigs**

The generator must run inside the container with the Buildroot tree present. Run each in turn:

```bash
docker run --rm \
  -v nexiq-br-rpi4_64:/work \
  -v "$PWD:/repo:ro" \
  -e BR2_EXTERNAL=/repo/os/buildroot \
  -w /work/buildroot \
  nexiq-os-build:bookworm \
  bash -c '/repo/os/buildroot/scripts/gen-defconfig.sh rpi4_64 raspberrypi4_64'
```

`/repo` is read-only, so the generator cannot write into it. Generate into a writable copy instead — run the four generations in one container with the repo mounted read-write **only** under `os/buildroot/configs`:

```bash
for pair in "rpi3_64 raspberrypi3_64" \
            "rpizero2w_64 raspberrypizero2w_64" \
            "rpi4_64 raspberrypi4_64" \
            "rpi5 raspberrypi5"; do
  set -- $pair
  docker run --rm \
    -v nexiq-br-rpi4_64:/work \
    -v "$PWD/os/buildroot:/repo/os/buildroot" \
    -e BR2_EXTERNAL=/repo/os/buildroot \
    -w /work/buildroot \
    nexiq-os-build:bookworm \
    bash -c "/repo/os/buildroot/scripts/gen-defconfig.sh $1 $2"
done
```

Expected: four `wrote /repo/os/buildroot/configs/nexiq_<board>_defconfig` lines, and four new files in your working tree.

If `make olddefconfig` drops a symbol the test requires, that means an unmet dependency — read the `comment` lines in `package/flutter-pi/Config.in` (quoted in the spec) and add the missing dependency to the fragment, then regenerate. Do **not** hand-patch the generated defconfig.

- [ ] **Step 6: Run the test to verify it passes**

Run: `bash os/tests/defconfigs.sh`
Expected: PASS — `all assertions passed`.

- [ ] **Step 7: Commit**

```bash
git add os/buildroot/configs os/buildroot/scripts os/tests/defconfigs.sh
git commit -m "build(os): add common config fragment and four board defconfigs

One fragment is the single source of truth for every NEXIQ-specific symbol;
per-board defconfigs are generated from it plus the upstream Raspberry Pi
defconfig. Covers Pi 3, Zero 2 W, Pi 4 and Pi 5 (ARM64 only).

systemd and a glibc toolchain are required rather than chosen:
BR2_PACKAGE_FLUTTER_PI hard-depends on both. The gstreamer video plugin is
deliberately left off until the player media engine work.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_015CUyN3f2QMujmFs3xSxeC7"
```

---

### Task 5: U-Boot config fragment, boot script and per-board config.txt

**Files:**
- Create: `os/buildroot/board/nexiq/common/uboot.fragment`
- Create: `os/buildroot/board/nexiq/common/boot.cmd`
- Create: `os/buildroot/board/nexiq/rpi3_64/config.txt`
- Create: `os/buildroot/board/nexiq/rpizero2w_64/config.txt`
- Create: `os/buildroot/board/nexiq/rpi4_64/config.txt`
- Create: `os/buildroot/board/nexiq/rpi5/config.txt`
- Test: `os/tests/uboot.sh`

**Interfaces:**
- Consumes: `BR2_TARGET_UBOOT_CONFIG_FRAGMENT_FILES` and `BR2_TARGET_UBOOT_BOOT_SCRIPT_SOURCE` from Task 4's fragment.
- Produces: `boot.scr` in `output/images/`, and these U-Boot environment variables which **spec 2 will extend for A/B** — defined here with slot A hardcoded:
  - `BOOT_ORDER` (default `"A"`; spec 2 makes it `"A B"`)
  - `BOOT_A_LEFT`, `BOOT_B_LEFT` (present but unused here)
  - `nexiq_root_a` = `PARTUUID=${uuid_gpt_or_mbr}-02`, `nexiq_root_b` = `…-03`
- Produces: `config.txt` contract — `kernel=u-boot.bin`, `arm_64bit=1`, `enable_uart=1`, `dtoverlay=vc4-kms-v3d`, and `dtoverlay=miniuart-bt` on Bluetooth-capable boards.

- [ ] **Step 1: Write the failing test**

Create `os/tests/uboot.sh`:

```bash
#!/usr/bin/env bash
# Task 5: U-Boot carries the symbols rpi_arm64 lacks, the boot script loads
# the kernel from squashfs, and every config.txt meets the spec contract.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

U=os/buildroot/board/nexiq/common/uboot.fragment
B=os/buildroot/board/nexiq/common/boot.cmd
assert_file "$U"
assert_file "$B"

# rpi_arm64_defconfig ships none of these; without them the design cannot work.
assert_grep "$U" '^CONFIG_FS_SQUASHFS=y$'        'U-Boot can read squashfs'
assert_grep "$U" '^CONFIG_CMD_SQUASHFS=y$'       'sqfsload/sqfsls commands available'
assert_grep "$U" '^CONFIG_BOOTCOUNT_LIMIT=y$'    'bootcount support (A/B rollback in spec 2)'
assert_grep "$U" '^CONFIG_BOOTCOUNT_ENV=y$'      'bootcount stored in the environment'
assert_grep "$U" '^CONFIG_CMD_BMP=y$'            'BMP command for the splash'
assert_grep "$U" '^CONFIG_SPLASH_SCREEN=y$'      'splash screen support'
assert_grep "$U" '^CONFIG_CMD_SETEXPR=y$'        'setexpr for slot counters'
assert_grep "$U" '^CONFIG_ENV_IS_IN_FAT=y$'      'environment persisted on the boot FAT'
assert_grep "$U" 'CONFIG_ENV_FAT_INTERFACE="mmc"' 'env on mmc'

# The boot script must load the kernel from the rootfs, not the FAT.
assert_grep "$B" 'sqfsload'                       'kernel is loaded with sqfsload'
assert_grep "$B" 'BOOT_ORDER'                     'boot script consults BOOT_ORDER'
assert_grep "$B" '\$\{fdt_addr\}|\$fdt_addr'      'firmware-provided FDT is forwarded'
assert_grep "$B" 'booti'                          'ARM64 boot command'
assert_grep "$B" 'splash\.bmp|bmp display'        'splash painted before boot'
assert_no_grep "$B" 'fatload .*Image'             'kernel is NOT loaded from FAT'

# Per-board config.txt contract.
for b in rpi3_64 rpizero2w_64 rpi4_64 rpi5; do
  c="os/buildroot/board/nexiq/${b}/config.txt"
  assert_file "$c"
  assert_grep "$c" '^kernel=u-boot\.bin$'      "${b}: chainloads U-Boot"
  assert_grep "$c" '^arm_64bit=1$'             "${b}: 64-bit"
  assert_grep "$c" '^enable_uart=1$'           "${b}: serial console enabled"
  assert_grep "$c" 'dtoverlay=vc4-kms-v3d'     "${b}: KMS enabled (flutter-pi requires it)"
  assert_grep "$c" '^disable_splash=1$'        "${b}: rainbow splash suppressed"
done

# Bluetooth-capable boards need miniuart-bt to give the console UART0.
for b in rpi3_64 rpizero2w_64 rpi4_64; do
  assert_grep "os/buildroot/board/nexiq/${b}/config.txt" 'dtoverlay=miniuart-bt' \
    "${b}: miniuart-bt hands UART0 to the console"
done

finish
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `bash os/tests/uboot.sh`
Expected: FAIL — `uboot.fragment missing`, `boot.cmd missing`, and all four `config.txt` missing.

- [ ] **Step 3: Write the U-Boot config fragment**

Create `os/buildroot/board/nexiq/common/uboot.fragment`:

```
# Symbols rpi_arm64_defconfig does not ship but the NEXIQ boot design needs.
#
# SquashFS: the kernel Image lives inside the read-only rootfs slot so kernel
# and rootfs are versioned atomically. Without these, U-Boot cannot read it.
CONFIG_FS_SQUASHFS=y
CONFIG_CMD_SQUASHFS=y
CONFIG_FS_GENERIC=y
CONFIG_CMD_FS_GENERIC=y

# Persistent environment on the boot FAT partition. rpi_arm64 already sets
# CONFIG_ENV_FAT_DEVICE_AND_PART="0:1"; make the storage explicit.
CONFIG_ENV_IS_IN_FAT=y
CONFIG_ENV_FAT_INTERFACE="mmc"
CONFIG_ENV_FAT_DEVICE_AND_PART="0:1"
CONFIG_ENV_FAT_FILE="uboot.env"

# Boot-attempt counting. Spec 1 boots slot A only, but building the support in
# now means spec 2 adds A/B by changing the boot script and BOOT_ORDER, not by
# rebuilding U-Boot on every deployed device.
CONFIG_BOOTCOUNT_LIMIT=y
CONFIG_BOOTCOUNT_ENV=y

# Splash. rpi_arm64 already has CONFIG_VIDEO=y and CONFIG_VIDEO_BCM2835=y.
CONFIG_CMD_BMP=y
CONFIG_BMP=y
CONFIG_VIDEO_BMP_RLE8=y
CONFIG_BMP_16BPP=y
CONFIG_BMP_24BPP=y
CONFIG_BMP_32BPP=y
CONFIG_SPLASH_SCREEN=y
CONFIG_SPLASH_SCREEN_ALIGN=y
CONFIG_VIDEO_LOGO=n

# Scripting needed by the boot script.
CONFIG_CMD_SETEXPR=y
CONFIG_CMD_ECHO=y
CONFIG_HUSH_PARSER=y

# Quiet boot: no U-Boot banner or countdown over the splash.
CONFIG_BOOTDELAY=0
CONFIG_SILENT_CONSOLE=y
```

- [ ] **Step 4: Write the boot script**

Create `os/buildroot/board/nexiq/common/boot.cmd`:

```
# NEXIQ appliance boot script.
#
# The Raspberry Pi firmware has already read config.txt, loaded the base DTB,
# applied dtoverlay= entries (including vc4-kms-v3d, without which there is no
# KMS and flutter-pi cannot run) and handed the resulting FDT to U-Boot at
# ${fdt_addr}. We forward that FDT to Linux untouched.
#
# The kernel Image lives inside the squashfs rootfs slot, so kernel and rootfs
# update atomically together. Partition numbering: 1=boot FAT, 2=ROOT_A,
# 3=ROOT_B, 5=DATA.
#
# Spec 1 boots slot A only. BOOT_ORDER, BOOT_A_LEFT and BOOT_B_LEFT are
# established here so spec 2 can add A/B selection and rollback by replacing
# this script, without changing U-Boot itself on deployed devices.

setenv nexiq_console "console=ttyAMA0,115200 console=tty1"
setenv nexiq_quiet   "quiet loglevel=0 logo.nologo vt.global_cursor_default=0"

# Paint the splash as early as possible, before any kernel output could appear.
if fatload mmc 0:1 ${loadaddr} splash.bmp; then
  bmp display ${loadaddr}
fi

if test -z "${BOOT_ORDER}"; then
  setenv BOOT_ORDER "A"
fi
if test -z "${BOOT_A_LEFT}"; then
  setenv BOOT_A_LEFT 3
fi
if test -z "${BOOT_B_LEFT}"; then
  setenv BOOT_B_LEFT 3
fi

setenv nexiq_boot_a 'setenv nexiq_part 2; setenv nexiq_slot A; run nexiq_load'
setenv nexiq_boot_b 'setenv nexiq_part 3; setenv nexiq_slot B; run nexiq_load'

setenv nexiq_load '
  echo Booting NEXIQ slot ${nexiq_slot} from mmc 0:${nexiq_part};
  if sqfsload mmc 0:${nexiq_part} ${kernel_addr_r} /boot/Image; then
    setenv bootargs "root=PARTUUID=${nexiq_partuuid_prefix}-0${nexiq_part} rootfstype=squashfs ro rootwait ${nexiq_console} ${nexiq_quiet} nexiq.slot=${nexiq_slot}";
    booti ${kernel_addr_r} - ${fdt_addr};
  else
    echo NEXIQ: sqfsload failed for slot ${nexiq_slot};
  fi'

# The MBR disk signature is the PARTUUID prefix; U-Boot exposes it per-partition
# but we build the root= string from the signature written by genimage.
if test -z "${nexiq_partuuid_prefix}"; then
  setenv nexiq_partuuid_prefix "0e5f1c2a"
fi

for slot in ${BOOT_ORDER}; do
  if test "${slot}" = "A"; then
    run nexiq_boot_a;
  fi
  if test "${slot}" = "B"; then
    run nexiq_boot_b;
  fi
done

echo NEXIQ: no bootable slot; falling back to recovery
if fatload mmc 0:1 ${ramdisk_addr_r} recovery.cpio; then
  setenv bootargs "${nexiq_console} ${nexiq_quiet} nexiq.recovery=1";
  booti ${kernel_addr_r} ${ramdisk_addr_r}:${filesize} ${fdt_addr};
fi
echo NEXIQ: recovery unavailable, halting
```

Note: `recovery.cpio` is created in spec 2. Until then the fallback branch simply prints and halts, which is correct behaviour for spec 1 and is what the hardware test in Task 9 expects to *not* reach.

- [ ] **Step 5: Write the per-board config.txt files**

Create `os/buildroot/board/nexiq/rpi4_64/config.txt`:

```
# NEXIQ appliance — Raspberry Pi 4 B / 400 / CM4 / CM4s
# The firmware chainloads U-Boot, which loads the kernel from the squashfs slot.
kernel=u-boot.bin
arm_64bit=1

# KMS is mandatory: flutter-pi requires KMS/DRI. Without this overlay there is
# no /dev/dri card and the player cannot start.
dtoverlay=vc4-kms-v3d
max_framebuffers=2
gpu_mem=128

# Serial console. On Bluetooth-capable boards the console needs UART0, so
# miniuart-bt moves Bluetooth to the mini-UART.
enable_uart=1
dtoverlay=miniuart-bt

# Quiet, branded boot: no rainbow splash, no firmware warnings on screen.
disable_splash=1
avoid_warnings=1
boot_delay=0

# No analogue audio on a signage appliance; HDMI audio comes via KMS.
dtparam=audio=off
```

Create `os/buildroot/board/nexiq/rpi3_64/config.txt`:

```
# NEXIQ appliance — Raspberry Pi 3 B / B+ / CM3 / CM3+
kernel=u-boot.bin
arm_64bit=1

dtoverlay=vc4-kms-v3d
max_framebuffers=2
gpu_mem=128

enable_uart=1
dtoverlay=miniuart-bt

disable_splash=1
avoid_warnings=1
boot_delay=0

dtparam=audio=off
```

Create `os/buildroot/board/nexiq/rpizero2w_64/config.txt`:

```
# NEXIQ appliance — Raspberry Pi Zero 2 W (BCM2710, 64-bit)
kernel=u-boot.bin
arm_64bit=1

dtoverlay=vc4-kms-v3d
max_framebuffers=2
gpu_mem=128

enable_uart=1
dtoverlay=miniuart-bt

disable_splash=1
avoid_warnings=1
boot_delay=0

dtparam=audio=off
```

Create `os/buildroot/board/nexiq/rpi5/config.txt`:

```
# NEXIQ appliance — Raspberry Pi 5 B / 500 (BCM2712)
# The Pi 5 loads its second-stage bootloader from SPI EEPROM; there is no
# bootcode.bin on the boot partition.
kernel=u-boot.bin
arm_64bit=1

# Pi 5 is KMS-only; vc4-kms-v3d selects the V3D 7.1 path.
dtoverlay=vc4-kms-v3d
max_framebuffers=2

# Pi 5's debug UART is a dedicated connector and the console does not contend
# with Bluetooth, so miniuart-bt is neither needed nor valid here.
enable_uart=1

disable_splash=1
avoid_warnings=1
boot_delay=0

dtparam=audio=off
```

- [ ] **Step 6: Run the test to verify it passes**

Run: `bash os/tests/uboot.sh`
Expected: PASS — `all assertions passed`.

- [ ] **Step 7: Commit**

```bash
git add os/buildroot/board os/tests/uboot.sh
git commit -m "build(os): add U-Boot fragment, boot script and per-board config.txt

rpi_arm64_defconfig ships no SquashFS, bootcount or BMP support; the fragment
adds them. The boot script loads the kernel with sqfsload from inside the
rootfs slot and forwards the firmware-built FDT, so kernel and rootfs stay
atomically versioned while the boot partition remains immutable.

BOOT_ORDER and the per-slot counters are established now, with slot A only, so
A/B rollback can be added by replacing the boot script rather than reflashing
U-Boot on deployed devices.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_015CUyN3f2QMujmFs3xSxeC7"
```

---

### Task 6: nexiqd Buildroot package

**Files:**
- Create: `os/buildroot/package/nexiqd/Config.in` (replaces the Task 3 placeholder)
- Create: `os/buildroot/package/nexiqd/nexiqd.mk`
- Create: `os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiqd.service`
- Create: `os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/multi-user.target.wants/nexiqd.service` (symlink)
- Modify: `daemon/` — add a committed `vendor/` directory
- Test: `os/tests/pkg-nexiqd.sh`

**Interfaces:**
- Consumes: `NEXIQ_REPO_ROOT` from Task 3's `external.mk`.
- Produces: `/usr/bin/nexiqd` on the target, started by `nexiqd.service`.
- Produces: the runtime contract the player depends on — `nexiqd` listens on `127.0.0.1:8090` (player API) and `0.0.0.0:8080` (phone setup API), with state under `/data/nexiq`. **`NEXIQ_DATA` changes from the old `/var/lib/nexiq` to `/data/nexiq`**, because `/var` is now a tmpfs and would lose device identity on every reboot. Task 8 mounts p4 at `/data`.

- [ ] **Step 1: Write the failing test**

Create `os/tests/pkg-nexiqd.sh`:

```bash
#!/usr/bin/env bash
# Task 6: nexiqd is a well-formed Buildroot package with a systemd unit.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

C=os/buildroot/package/nexiqd/Config.in
M=os/buildroot/package/nexiqd/nexiqd.mk
S=os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiqd.service

assert_file "$C"
assert_file "$M"
assert_file "$S"

assert_grep "$C" 'config BR2_PACKAGE_NEXIQD'      'package symbol declared'
assert_grep "$C" 'BR2_PACKAGE_HOST_GO_TARGET_ARCH_SUPPORTS' 'gated on Go arch support'

assert_grep "$M" 'NEXIQD_SITE_METHOD = local'     'builds from the in-repo source'
assert_grep "$M" 'NEXIQ_REPO_ROOT'                'resolves the repo root from external.mk'
assert_grep "$M" 'golang-package'                 'uses Buildroot Go package infra'
assert_grep "$M" 'NEXIQD_BUILD_TARGETS'           'builds the cmd/nexiqd target'

# The daemon must be vendored: the build container has no module proxy access
# during the package build step.
if [ -d daemon/vendor ]; then pass 'daemon/vendor exists'; else fail 'daemon/vendor missing (run: cd daemon && go mod vendor)'; fi
assert_file daemon/vendor/modules.txt

# Unit contract.
assert_grep "$S" 'ExecStart=/usr/bin/nexiqd'      'unit starts /usr/bin/nexiqd'
assert_grep "$S" 'NEXIQ_DATA=/data/nexiq'         'state lives on the persistent partition, not tmpfs /var'
assert_grep "$S" 'Restart=always'                 'daemon restarts on failure'
assert_no_grep "$S" '/var/lib/nexiq'              'no reference to the old tmpfs path'

# The unit must be enabled by an overlay symlink: systemctl enable cannot run
# against a read-only rootfs at image time.
L=os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/multi-user.target.wants/nexiqd.service
if [ -L "$L" ]; then pass 'nexiqd.service enabled via overlay symlink'; else fail "$L is not a symlink"; fi

finish
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `bash os/tests/pkg-nexiqd.sh`
Expected: FAIL — `nexiqd.mk missing`, `nexiqd.service missing`, `daemon/vendor missing`.

- [ ] **Step 3: Vendor the daemon's dependencies**

```bash
cd daemon && go mod vendor && cd ..
```

Expected: creates `daemon/vendor/` containing `github.com/google/uuid` and `github.com/gorilla/websocket`, plus `vendor/modules.txt`.

Then make sure it is tracked — `.gitignore` has no `vendor/` rule today, but confirm:

```bash
git check-ignore -v daemon/vendor/modules.txt || echo "not ignored — good"
```

- [ ] **Step 4: Write the package Config.in**

Create `os/buildroot/package/nexiqd/Config.in`:

```
config BR2_PACKAGE_NEXIQD
	bool "nexiqd"
	depends on BR2_PACKAGE_HOST_GO_TARGET_ARCH_SUPPORTS
	depends on BR2_PACKAGE_HOST_GO_TARGET_CGO_LINKING_SUPPORTS
	select BR2_PACKAGE_WPA_SUPPLICANT
	select BR2_PACKAGE_HOSTAPD
	select BR2_PACKAGE_DNSMASQ
	help
	  NEXIQ device daemon: Wi-Fi and SoftAP provisioning, the phone
	  setup API, the cloud device-gateway WebSocket client, and the
	  local player state API.

	  Built from daemon/ in this repository.

comment "nexiqd needs a toolchain with Go support"
	depends on !BR2_PACKAGE_HOST_GO_TARGET_ARCH_SUPPORTS
```

- [ ] **Step 5: Write the package makefile**

Create `os/buildroot/package/nexiqd/nexiqd.mk`:

```make
################################################################################
#
# nexiqd — NEXIQ device daemon (Go)
#
# Built from daemon/ in this repository. Dependencies are vendored
# (daemon/vendor) because the package build step has no module proxy access.
#
################################################################################

NEXIQD_VERSION = 1.0.0
NEXIQD_SITE = $(NEXIQ_REPO_ROOT)/daemon
NEXIQD_SITE_METHOD = local
NEXIQD_LICENSE = Proprietary
NEXIQD_BUILD_TARGETS = cmd/nexiqd
NEXIQD_INSTALL_BINS = nexiqd

# Vendored modules: never reach the network from a package build.
NEXIQD_GO_ENV = \
	GOFLAGS="-mod=vendor" \
	CGO_ENABLED=0

define NEXIQD_INSTALL_DATA_DIRS
	$(INSTALL) -d -m 0755 $(TARGET_DIR)/data/nexiq
endef
NEXIQD_POST_INSTALL_TARGET_HOOKS += NEXIQD_INSTALL_DATA_DIRS

$(eval $(golang-package))
```

- [ ] **Step 6: Write the systemd unit and enable it**

Create `os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiqd.service`:

```ini
[Unit]
Description=NEXIQ device daemon (Wi-Fi, cloud, local API)
After=network.target systemd-timesyncd.service
Wants=network.target
# The player refuses to start without the daemon's player API.
Before=nexiq-player.service

[Service]
Type=simple
ExecStart=/usr/bin/nexiqd
# /var is a tmpfs on this image, so device identity must live on the
# persistent data partition mounted at /data.
Environment=NEXIQ_DATA=/data/nexiq
Environment=NEXIQ_CLOUD_URL=wss://api.nexiq.app/v1/device/ws
Environment=NEXIQ_LOCAL_API=0.0.0.0:8080
Environment=NEXIQ_PLAYER_API=127.0.0.1:8090
Restart=always
RestartSec=3
# The rootfs is read-only; make that explicit rather than incidental.
ProtectSystem=strict
ReadWritePaths=/data/nexiq
StateDirectory=

[Install]
WantedBy=multi-user.target
```

Enable it with an overlay symlink — `systemctl enable` cannot run against a read-only image rootfs:

```bash
mkdir -p os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/multi-user.target.wants
ln -sf ../nexiqd.service \
  os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/multi-user.target.wants/nexiqd.service
```

- [ ] **Step 7: Run the test to verify it passes**

Run: `bash os/tests/pkg-nexiqd.sh`
Expected: PASS — `all assertions passed`.

- [ ] **Step 8: Verify the package actually builds [build-gated]**

Run: `bash os/docker/build.sh rpi4_64 nexiqd`

Expected: ends with `>>> nexiqd 1.0.0 Installing to target`. Then confirm the binary landed:

```bash
docker run --rm -v nexiq-br-rpi4_64:/work debian:bookworm-slim \
  sh -c 'ls -l /work/buildroot/output/target/usr/bin/nexiqd && file /work/buildroot/output/target/usr/bin/nexiqd'
```

Expected: an `ELF 64-bit LSB executable, ARM aarch64` binary. Paste the actual output — do not claim this step without it.

- [ ] **Step 9: Commit**

```bash
git add os/buildroot/package/nexiqd os/buildroot/board/nexiq/common/rootfs-overlay os/tests/pkg-nexiqd.sh daemon/vendor daemon/go.mod daemon/go.sum
git commit -m "build(os): package nexiqd for Buildroot

Builds the Go daemon from daemon/ with vendored dependencies so the package
build never needs network access, and installs a systemd unit enabled by an
overlay symlink (systemctl enable cannot run against a read-only image rootfs).

NEXIQ_DATA moves from /var/lib/nexiq to /data/nexiq: /var is a tmpfs on this
image, so device identity would otherwise be lost on every reboot.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_015CUyN3f2QMujmFs3xSxeC7"
```

---

### Task 7: nexiq-player Buildroot package (Flutter app)

Follows Buildroot's own Flutter-app pattern (`package/flutter-packages/flutter-animations-example/`) exactly — that is the supported way to AOT-compile a Flutter app in Buildroot.

**Files:**
- Create: `os/buildroot/package/nexiq-player/Config.in` (replaces the Task 3 placeholder)
- Create: `os/buildroot/package/nexiq-player/nexiq-player.mk`
- Create: `os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-player.service`
- Create: overlay symlink enabling the unit
- Test: `os/tests/pkg-player.sh`

**Interfaces:**
- Consumes: `NEXIQ_REPO_ROOT` (Task 3); `nexiqd`'s player API on `127.0.0.1:8090` (Task 6).
- Consumes: the player's `pubspec.yaml` `name: nexiq_player` and entry point `lib/main.dart` — the Buildroot Flutter pattern invokes `dart ... package:nexiq_player/main.dart`, so **the package name and the `lib/main.dart` location are a hard contract**. Both already hold in `player/`.
- Produces: the bundle at `/usr/share/flutter/nexiq_player/release/` containing `lib/libapp.so` and `data/flutter_assets/`, per the `FILESYSTEM_LAYOUT=meta-flutter` layout that Buildroot's flutter-pi is built with.
- Produces: `nexiq-player.service`, which replaces the old unit's `ExecStart=/usr/bin/flutter-pi /opt/nexiq/player` — that path no longer exists under the meta-flutter layout.

- [ ] **Step 1: Write the failing test**

Create `os/tests/pkg-player.sh`:

```bash
#!/usr/bin/env bash
# Task 7: the Flutter player is packaged the way Buildroot builds Flutter apps.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

C=os/buildroot/package/nexiq-player/Config.in
M=os/buildroot/package/nexiq-player/nexiq-player.mk
S=os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-player.service

assert_file "$C"
assert_file "$M"
assert_file "$S"

assert_grep "$C" 'config BR2_PACKAGE_NEXIQ_PLAYER' 'package symbol declared'
assert_grep "$C" 'BR2_PACKAGE_FLUTTER_PI'          'depends on flutter-pi'
assert_grep "$C" 'BR2_PACKAGE_FLUTTER_ENGINE'      'depends on flutter-engine'

# Must follow the upstream Flutter app build pattern.
assert_grep "$M" 'HOST_FLUTTER_SDK_BIN_FLUTTER'    'uses the host Flutter SDK'
assert_grep "$M" 'flutter build bundle|build bundle' 'runs flutter build bundle'
assert_grep "$M" 'FLUTTER_ENGINE_GEN_SNAPSHOT'     'AOT-compiles with gen_snapshot'
assert_grep "$M" 'app-aot-elf'                     'produces an AOT ELF snapshot'
assert_grep "$M" 'libapp\.so'                      'produces libapp.so'
assert_grep "$M" 'FLUTTER_ENGINE_RUNTIME_MODE'     'installs under the engine runtime mode'
assert_grep "$M" 'usr/share/flutter'               'installs to the meta-flutter layout path'
assert_grep "$M" 'icudtl\.dat'                     'links icudtl.dat into the bundle'
assert_grep "$M" 'libflutter_engine\.so'           'links the engine into the bundle'
assert_grep "$M" 'kernel_blob\.bin'                'truncates kernel_blob.bin (release builds)'
assert_grep "$M" 'NEXIQ_PLAYER_PKG_NAME = nexiq_player' 'package name matches pubspec name'

# The player source contract the pattern depends on.
assert_grep player/pubspec.yaml '^name: nexiq_player$' 'pubspec name is nexiq_player'
assert_file player/lib/main.dart

# Unit contract: the old /opt/nexiq/player path is gone.
assert_grep "$S" 'flutter-pi'                      'unit runs flutter-pi'
assert_grep "$S" '/usr/share/flutter/nexiq_player' 'unit points at the meta-flutter bundle path'
assert_no_grep "$S" '/opt/nexiq/player'            'no reference to the removed bundle path'
assert_grep "$S" 'After=nexiqd\.service'           'starts after the daemon'

L=os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/multi-user.target.wants/nexiq-player.service
if [ -L "$L" ]; then pass 'nexiq-player.service enabled via overlay symlink'; else fail "$L is not a symlink"; fi

finish
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `bash os/tests/pkg-player.sh`
Expected: FAIL — `nexiq-player.mk missing`, `nexiq-player.service missing`.

- [ ] **Step 3: Write the package Config.in**

Create `os/buildroot/package/nexiq-player/Config.in`:

```
config BR2_PACKAGE_NEXIQ_PLAYER
	bool "nexiq-player"
	depends on BR2_PACKAGE_FLUTTER_PI
	select BR2_PACKAGE_FLUTTER_ENGINE
	select BR2_PACKAGE_HOST_FLUTTER_SDK_BIN
	help
	  NEXIQ signage player: the Flutter application rendered by
	  flutter-pi on the appliance display.

	  Built from player/ in this repository and AOT-compiled to
	  libapp.so, installed in the meta-flutter filesystem layout
	  that Buildroot's flutter-pi expects.

comment "nexiq-player needs flutter-pi"
	depends on !BR2_PACKAGE_FLUTTER_PI
```

- [ ] **Step 4: Write the package makefile**

Create `os/buildroot/package/nexiq-player/nexiq-player.mk`:

```make
################################################################################
#
# nexiq-player — NEXIQ signage Flutter application
#
# Follows Buildroot's Flutter application pattern (see
# package/flutter-packages/flutter-animations-example). The app is AOT-compiled
# on the host with gen_snapshot into libapp.so, then installed in the
# meta-flutter layout: <prefix>/lib/libapp.so and <prefix>/data/flutter_assets.
# Buildroot's flutter-pi is configured with FILESYSTEM_LAYOUT=meta-flutter, so
# this layout is required, not a preference.
#
################################################################################

NEXIQ_PLAYER_VERSION = 1.0.0
NEXIQ_PLAYER_SITE = $(NEXIQ_REPO_ROOT)/player
NEXIQ_PLAYER_SITE_METHOD = local
NEXIQ_PLAYER_LICENSE = Proprietary

NEXIQ_PLAYER_DEPENDENCIES = host-flutter-sdk-bin flutter-engine flutter-pi

# Must match `name:` in player/pubspec.yaml — the dart invocation below
# resolves the entry point as package:$(NEXIQ_PLAYER_PKG_NAME)/main.dart.
NEXIQ_PLAYER_PKG_NAME = nexiq_player

NEXIQ_PLAYER_INSTALL_DIR = \
	$(TARGET_DIR)/usr/share/flutter/$(NEXIQ_PLAYER_PKG_NAME)/$(FLUTTER_ENGINE_RUNTIME_MODE)

define NEXIQ_PLAYER_CONFIGURE_CMDS
	cd $(@D) && \
		$(HOST_FLUTTER_SDK_BIN_FLUTTER) clean && \
		$(HOST_FLUTTER_SDK_BIN_FLUTTER) pub get && \
		$(HOST_FLUTTER_SDK_BIN_FLUTTER) build bundle
endef

define NEXIQ_PLAYER_BUILD_CMDS
	cd $(@D) && \
		$(HOST_FLUTTER_SDK_BIN_DART_BIN) \
			--native-assets $(@D)/.dart_tool/flutter_build/*/native_assets.json \
			package:$(NEXIQ_PLAYER_PKG_NAME)/main.dart && \
		$(HOST_FLUTTER_SDK_BIN_ENV) $(FLUTTER_ENGINE_GEN_SNAPSHOT) \
			--deterministic \
			--obfuscate \
			--snapshot_kind=app-aot-elf \
			--elf=libapp.so \
			.dart_tool/flutter_build/*/app.dill
endef

define NEXIQ_PLAYER_INSTALL_TARGET_CMDS
	mkdir -p $(NEXIQ_PLAYER_INSTALL_DIR)/data $(NEXIQ_PLAYER_INSTALL_DIR)/lib
	cp -dprf $(@D)/build/flutter_assets $(NEXIQ_PLAYER_INSTALL_DIR)/data/

	$(INSTALL) -D -m 0755 $(@D)/libapp.so \
		$(NEXIQ_PLAYER_INSTALL_DIR)/lib/libapp.so

	ln -sf /usr/share/flutter/$(FLUTTER_ENGINE_RUNTIME_MODE)/data/icudtl.dat \
		$(NEXIQ_PLAYER_INSTALL_DIR)/data/
	ln -sf /usr/lib/libflutter_engine.so $(NEXIQ_PLAYER_INSTALL_DIR)/lib/

	# kernel_blob.bin is only meaningful for JIT/debug runs; an AOT release
	# bundle must keep the path present but empty.
	$(RM) $(NEXIQ_PLAYER_INSTALL_DIR)/data/flutter_assets/kernel_blob.bin
	touch $(NEXIQ_PLAYER_INSTALL_DIR)/data/flutter_assets/kernel_blob.bin
endef

$(eval $(generic-package))
```

- [ ] **Step 5: Write the systemd unit and enable it**

Create `os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-player.service`:

```ini
[Unit]
Description=NEXIQ flutter-pi signage player
After=nexiqd.service systemd-udev-settle.service
Requires=nexiqd.service
# flutter-pi needs a DRM device; without vc4-kms-v3d there is no card0.
ConditionPathExists=/dev/dri/card0

[Service]
Type=simple
# The bundle path follows the meta-flutter layout that Buildroot's flutter-pi
# is compiled with (FILESYSTEM_LAYOUT=meta-flutter).
ExecStart=/usr/bin/flutter-pi --release /usr/share/flutter/nexiq_player/release
Environment=NEXIQ_PLAYER_API=http://127.0.0.1:8090
Restart=always
RestartSec=3
# A signage appliance has no user session; run on the console seat.
TTYPath=/dev/tty1
StandardInput=tty
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
```

Enable it:

```bash
ln -sf ../nexiq-player.service \
  os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/multi-user.target.wants/nexiq-player.service
```

- [ ] **Step 6: Run the test to verify it passes**

Run: `bash os/tests/pkg-player.sh`
Expected: PASS — `all assertions passed`.

- [ ] **Step 7: Verify the package builds and the bundle is well-formed [build-gated]**

Run: `bash os/docker/build.sh rpi4_64 nexiq-player`

Expected: ends with `>>> nexiq-player 1.0.0 Installing to target`.

The two failure modes to expect here, with their fixes:
- `Error: Couldn't resolve the package 'nexiq_player'` — the pubspec `name:` and the `package:` URI disagree, or `main.dart` is not under `lib/`. Both already hold in this repo; if it appears, something changed in `player/`.
- `gen_snapshot: command not found` — `flutter-engine` did not finish; run `bash os/docker/build.sh rpi4_64 flutter-engine` first.

Then verify the installed layout:

```bash
docker run --rm -v nexiq-br-rpi4_64:/work debian:bookworm-slim \
  sh -c 'find /work/buildroot/output/target/usr/share/flutter/nexiq_player -maxdepth 3 | sort && \
         file /work/buildroot/output/target/usr/share/flutter/nexiq_player/release/lib/libapp.so'
```

Expected: `release/lib/libapp.so` (an `ELF 64-bit LSB shared object, ARM aarch64`), `release/data/flutter_assets/`, and the `icudtl.dat` and `libflutter_engine.so` symlinks. Paste the real output.

- [ ] **Step 8: Commit**

```bash
git add os/buildroot/package/nexiq-player os/buildroot/board/nexiq/common/rootfs-overlay os/tests/pkg-player.sh
git commit -m "build(os): package the Flutter player for Buildroot

Follows Buildroot's own Flutter application pattern: flutter build bundle, then
AOT compilation with gen_snapshot into libapp.so, installed in the
meta-flutter layout under /usr/share/flutter/nexiq_player/<runtime-mode>.

That layout is required rather than chosen — Buildroot's flutter-pi is built
with FILESYSTEM_LAYOUT=meta-flutter, so the old
ExecStart=/usr/bin/flutter-pi /opt/nexiq/player no longer applies.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_015CUyN3f2QMujmFs3xSxeC7"
```

---

### Task 8: Read-only root plumbing, partition layout and splash

**Files:**
- Create: `os/buildroot/board/nexiq/common/post-build.sh`
- Create: `os/buildroot/board/nexiq/common/post-image.sh`
- Create: `os/buildroot/board/nexiq/common/genimage.cfg.in`
- Create: `os/buildroot/board/nexiq/common/rootfs-overlay/etc/fstab`
- Test: `os/tests/image-layout.sh`

**Interfaces:**
- Consumes: `BR2_ROOTFS_POST_BUILD_SCRIPT` / `BR2_ROOTFS_POST_IMAGE_SCRIPT` from Task 4; `assets/brand/splash.png` from the repo.
- Consumes: the per-board `config.txt` files from Task 5, selected by `$NEXIQ_BOARD`.
- Produces: `output/images/sdcard.img` with the spec's partition table, and `splash.bmp` on p1.
- Produces: the MBR disk signature **`0e5f1c2a`**, which must match `nexiq_partuuid_prefix` in Task 5's `boot.cmd`. These two values are a contract; changing one requires changing the other.

- [ ] **Step 1: Write the failing test**

Create `os/tests/image-layout.sh`:

```bash
#!/usr/bin/env bash
# Task 8: image assembly scripts are present and internally consistent.
# The [build-gated] assertions at the end need IMG=<path to sdcard.img>.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

PB=os/buildroot/board/nexiq/common/post-build.sh
PI=os/buildroot/board/nexiq/common/post-image.sh
G=os/buildroot/board/nexiq/common/genimage.cfg.in
FS=os/buildroot/board/nexiq/common/rootfs-overlay/etc/fstab

assert_file "$PB"
assert_file "$PI"
assert_file "$G"
assert_file "$FS"

# Partition layout per the spec's Global Constraints.
assert_grep "$G" 'partition-table-type = "mbr"'  'MBR partition table'
assert_grep "$G" 'size = 256M'                   'boot partition is 256M'
assert_grep "$G" 'size = 512M'                   'rootfs slots are 512M'
assert_grep "$G" 'rootfs\.squashfs'              'slots are filled with the squashfs image'
assert_grep "$G" 'partition-type = 0x83'         'Linux partitions typed'
assert_grep "$G" 'u-boot\.bin'                   'U-Boot on the boot partition'
assert_grep "$G" 'splash\.bmp'                   'splash on the boot partition'
assert_grep "$G" 'boot\.scr'                     'boot script on the boot partition'

# The MBR signature is a contract with boot.cmd's nexiq_partuuid_prefix.
sig=$(grep -oE 'disk-signature = 0x[0-9a-fA-F]+' "$G" | grep -oE '[0-9a-fA-F]{8}')
if [ "$(printf '%s' "$sig" | tr 'A-Z' 'a-z')" = "0e5f1c2a" ]; then
  pass 'MBR disk signature matches boot.cmd nexiq_partuuid_prefix'
else
  fail "MBR signature '$sig' does not match boot.cmd's 0e5f1c2a"
fi
assert_grep os/buildroot/board/nexiq/common/boot.cmd '0e5f1c2a' 'boot.cmd pins the same signature'

# Read-only root plumbing: /etc and /var are tmpfs, /data is the persistent p5.
assert_grep "$FS" 'tmpfs +/var'          '/var is tmpfs'
assert_grep "$FS" 'tmpfs +/tmp'          '/tmp is tmpfs'
assert_grep "$FS" '/data'                '/data mount present'
assert_grep "$FS" ' / .*ro'              'root mounted read-only'

# post-image must convert the brand splash and pick the board config.txt.
assert_grep "$PI" 'splash'               'post-image builds the splash'
assert_grep "$PI" 'NEXIQ_BOARD'          'post-image selects the board config.txt'
assert_grep "$PI" 'genimage'             'post-image runs genimage'
assert_file assets/brand/splash.png

if [ -x "$PB" ] && [ -x "$PI" ]; then pass 'scripts are executable'; else fail 'scripts not executable'; fi

# ---- [build-gated] ---------------------------------------------------------
if [ -n "${IMG:-}" ]; then
  if [ ! -f "$IMG" ]; then fail "IMG=$IMG not found"; finish; fi
  tbl=$(sfdisk -l "$IMG" 2>/dev/null)
  printf '%s\n' "$tbl"
  printf '%s' "$tbl" | grep -qE '1 .*(c|b) ' && pass 'p1 is FAT' || fail 'p1 is not FAT'
  printf '%s' "$tbl" | grep -qE '2 .*83 '    && pass 'p2 is Linux' || fail 'p2 is not Linux'
  printf '%s' "$tbl" | grep -qE '3 .*83 '    && pass 'p3 is Linux' || fail 'p3 is not Linux'
  printf '%s' "$tbl" | grep -qE '5 .*83 '    && pass 'p5 is Linux (logical)' || fail 'p5 missing'
else
  printf 'skip: [build-gated] image assertions (set IMG=/path/to/sdcard.img)\n'
fi

finish
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `bash os/tests/image-layout.sh`
Expected: FAIL — `post-build.sh missing`, `post-image.sh missing`, `genimage.cfg.in missing`, `etc/fstab missing`.

- [ ] **Step 3: Write the fstab**

Create `os/buildroot/board/nexiq/common/rootfs-overlay/etc/fstab`:

```
# NEXIQ appliance. The root filesystem is a read-only squashfs; the only
# writable storage is the ext4 data partition. /etc and /var are tmpfs so a
# power cut can never corrupt them.
#
# <device>      <mount>     <type>     <options>                              <dump> <pass>
/dev/root       /           squashfs   ro,noatime                             0      1
proc            /proc       proc       defaults                               0      0
devpts          /dev/pts    devpts     defaults,gid=5,mode=620,ptmxmode=0666  0      0
tmpfs           /dev/shm    tmpfs      mode=1777,nosuid,nodev                 0      0
sysfs           /sys        sysfs      defaults                               0      0
tmpfs           /tmp        tmpfs      mode=1777,nosuid,nodev,size=64M        0      0
tmpfs           /run        tmpfs      mode=0755,nosuid,nodev,size=32M        0      0
tmpfs           /var        tmpfs      mode=0755,nosuid,nodev,size=64M        0      0

# Persistent state: device identity, media cache, logs. PARTUUID keeps this
# working across SD, eMMC and NVMe.
PARTUUID=0e5f1c2a-05  /data  ext4  rw,noatime,nodiratime,errors=remount-ro  0  2
```

- [ ] **Step 4: Write post-build.sh**

Create `os/buildroot/board/nexiq/common/post-build.sh`:

```bash
#!/usr/bin/env bash
# Buildroot post-build: fix up the target rootfs for read-only operation.
# $1 is TARGET_DIR.
set -euo pipefail

TARGET_DIR="$1"

# systemd recreates these on a writable /var; on a read-only root with a tmpfs
# /var they must exist as empty dirs in the image so the tmpfs mounts cleanly.
install -d -m 0755 "${TARGET_DIR}/var" "${TARGET_DIR}/data" "${TARGET_DIR}/run"

# machine-id must be generated per-device at first boot, not baked into the
# image — every unit would otherwise share an identity, and nexiqd derives its
# device ID from it. systemd treats an empty file as "generate on first boot",
# and with a read-only root it lands on the tmpfs /run and is re-derived each
# boot; nexiqd therefore persists its own ID under /data/nexiq.
: > "${TARGET_DIR}/etc/machine-id"

# The kernel Image must live inside the rootfs for sqfsload to find it at
# /boot/Image. Buildroot installs it to output/images, not the target, so copy
# it in. BINARIES_DIR is exported by Buildroot for post-build scripts.
install -d -m 0755 "${TARGET_DIR}/boot"
if [ -f "${BINARIES_DIR}/Image" ]; then
  install -m 0644 "${BINARIES_DIR}/Image" "${TARGET_DIR}/boot/Image"
else
  echo "post-build: ERROR ${BINARIES_DIR}/Image not found; sqfsload will fail" >&2
  exit 1
fi

# Brand the release string so a device can report what it runs.
{
  echo 'NAME="NEXIQ Signage OS"'
  echo 'ID=nexiq'
  echo "VERSION=\"${NEXIQ_OS_VERSION:-0.1.0-dev}\""
  echo "VERSION_ID=\"${NEXIQ_OS_VERSION:-0.1.0-dev}\""
  echo 'PRETTY_NAME="NEXIQ Signage OS"'
} > "${TARGET_DIR}/usr/lib/os-release"
ln -sf ../usr/lib/os-release "${TARGET_DIR}/etc/os-release"

# Nothing should try to fsck or remount a squashfs root.
rm -f "${TARGET_DIR}/etc/init.d/S01syslogd" 2>/dev/null || true
```

Make it executable: `chmod +x os/buildroot/board/nexiq/common/post-build.sh`

Note the ordering hazard this creates: `post-build` copies the kernel into the target *before* the squashfs is generated, which is exactly why the kernel must be installed here and not in `post-image`. If `Image` is missing, the script fails loudly rather than producing an unbootable image.

- [ ] **Step 5: Write the genimage template**

Create `os/buildroot/board/nexiq/common/genimage.cfg.in`:

```
# NEXIQ appliance image layout. @NEXIQ_BOARD@ is substituted by post-image.sh.
#
# MBR, not GPT: the Pi 3 bootcode.bin GPT path is the weakest link in the boot
# chain. MBR allows four primaries, so DATA is a logical partition inside an
# extended container.
#
# The disk signature is pinned because boot.cmd builds root=PARTUUID=... from
# it. Changing it here requires changing nexiq_partuuid_prefix in boot.cmd.

image boot.vfat {
  vfat {
    file config.txt   { image = "config.txt" }
    file cmdline.txt  { image = "cmdline.txt" }
    file u-boot.bin   { image = "u-boot.bin" }
    file boot.scr     { image = "boot.scr" }
    file splash.bmp   { image = "splash.bmp" }
  }
  size = 256M
  mountpoint = "/boot"
}

image sdcard.img {
  hdimage {
    partition-table-type = "mbr"
    disk-signature = 0x0e5f1c2a
  }

  partition boot {
    partition-type = 0xC
    bootable = "true"
    image = "boot.vfat"
  }

  partition root-a {
    partition-type = 0x83
    image = "rootfs.squashfs"
    size = 512M
  }

  partition root-b {
    partition-type = 0x83
    # Slot B is allocated but left empty in spec 1; RAUC fills it in spec 2.
    size = 512M
    fill = "false"
  }

  partition data {
    partition-type = 0x83
    partition-type-uuid = "L"
    in-partition-table = "true"
    size = 1G
  }
}
```

Note: genimage's MBR handling puts the fourth entry in an extended container automatically when a fifth partition is requested. If your genimage version numbers `data` as p4 rather than p5, change the `PARTUUID=0e5f1c2a-05` references in `etc/fstab` **and** the `nexiq_part` values in `boot.cmd` to match, and update the test. Verify with the `sfdisk -l` output in Step 8 before assuming.

- [ ] **Step 6: Write post-image.sh**

Create `os/buildroot/board/nexiq/common/post-image.sh`:

```bash
#!/usr/bin/env bash
# Buildroot post-image: build the splash, stage the board's boot files, and
# assemble sdcard.img with genimage.
# $1 is IMAGES_DIR (== BINARIES_DIR).
set -euo pipefail

BINARIES_DIR="$1"
BOARD_DIR="$(cd "$(dirname "$0")" && pwd)"
BOARD_NAME="${NEXIQ_BOARD:?NEXIQ_BOARD must be set (exported by os/docker/build.sh)}"
BOARD_CFG_DIR="${BOARD_DIR}/../${BOARD_NAME}"
REPO_ROOT="${BOARD_DIR}/../../../../.."

[ -d "$BOARD_CFG_DIR" ] || { echo "post-image: no board dir for '$BOARD_NAME'" >&2; exit 1; }

# ---- config.txt and cmdline.txt -------------------------------------------
install -m 0644 "${BOARD_CFG_DIR}/config.txt" "${BINARIES_DIR}/config.txt"

# The kernel command line comes from boot.cmd's bootargs, so the firmware's
# cmdline.txt only needs to stay out of the way. U-Boot ignores it.
printf '\n' > "${BINARIES_DIR}/cmdline.txt"

# ---- splash.bmp ------------------------------------------------------------
# U-Boot's BMP support needs an uncompressed BMP. Convert the brand asset and
# letterbox it to 1920x1080 without stretching, matching the spec's
# contain-scaling rule.
SPLASH_SRC="${REPO_ROOT}/assets/brand/splash.png"
if [ -f "$SPLASH_SRC" ]; then
  convert "$SPLASH_SRC" \
    -resize 1920x1080 \
    -background black -gravity center -extent 1920x1080 \
    -type TrueColor -depth 8 \
    BMP3:"${BINARIES_DIR}/splash.bmp"
else
  echo "post-image: WARNING ${SPLASH_SRC} not found; generating a black splash" >&2
  convert -size 1920x1080 xc:black -type TrueColor -depth 8 \
    BMP3:"${BINARIES_DIR}/splash.bmp"
fi

# ---- genimage --------------------------------------------------------------
GENIMAGE_CFG="$(mktemp)"
trap 'rm -f "$GENIMAGE_CFG"' EXIT
sed "s|@NEXIQ_BOARD@|${BOARD_NAME}|g" "${BOARD_DIR}/genimage.cfg.in" > "$GENIMAGE_CFG"

GENIMAGE_TMP="${BUILD_DIR}/genimage.tmp"
rm -rf "$GENIMAGE_TMP"

genimage \
  --rootpath "${TARGET_DIR}" \
  --tmppath "${GENIMAGE_TMP}" \
  --inputpath "${BINARIES_DIR}" \
  --outputpath "${BINARIES_DIR}" \
  --config "${GENIMAGE_CFG}"

echo "post-image: wrote ${BINARIES_DIR}/sdcard.img"
```

Make it executable: `chmod +x os/buildroot/board/nexiq/common/post-image.sh`

- [ ] **Step 7: Run the test to verify it passes (non-build assertions)**

Run: `bash os/tests/image-layout.sh`
Expected: PASS for every non-build assertion, with `skip: [build-gated] image assertions`.

- [ ] **Step 8: Build the full image and run the build-gated assertions [build-gated]**

Run: `bash os/docker/build.sh rpi4_64`

Expected: a complete build ending in `post-image: wrote /work/buildroot/output/images/sdcard.img`. Budget 1–2 hours for the first run.

Copy the image out and assert its layout:

```bash
docker run --rm -v nexiq-br-rpi4_64:/work -v "$PWD:/out" nexiq-os-build:bookworm \
  cp /work/buildroot/output/images/sdcard.img /out/sdcard-rpi4_64.img

IMG=sdcard-rpi4_64.img bash os/tests/image-layout.sh
```

Expected: the `sfdisk -l` table printed, with p1 FAT, p2/p3 Linux and p5 Linux logical, and all assertions passing. Paste the real table.

Then confirm the boot partition contents and that the kernel is inside the squashfs:

```bash
docker run --rm -v nexiq-br-rpi4_64:/work nexiq-os-build:bookworm sh -c '
  cd /work/buildroot/output/images &&
  echo "--- boot.vfat ---" && mdir -/ -i boot.vfat ::/ &&
  echo "--- kernel inside squashfs? ---" && unsquashfs -l rootfs.squashfs | grep -E "boot/Image$" &&
  echo "--- image size ---" && du -h sdcard.img rootfs.squashfs'
```

Expected: `boot.vfat` lists `config.txt`, `u-boot.bin`, `boot.scr`, `splash.bmp`, `cmdline.txt`; the squashfs listing shows `squashfs-root/boot/Image`; and `rootfs.squashfs` is comfortably under the 250 MB image budget. If `boot/Image` is absent, `post-build.sh` did not run or `BINARIES_DIR/Image` was missing — the boot will fail at `sqfsload` and must be fixed here, not on hardware.

- [ ] **Step 9: Commit**

```bash
git add os/buildroot/board/nexiq/common os/tests/image-layout.sh
git commit -m "build(os): assemble the read-only appliance image

Adds the read-only root plumbing (tmpfs /etc, /var, /tmp, /run; persistent
ext4 at /data), the MBR partition layout with both rootfs slots allocated, and
the U-Boot BMP splash built from the brand asset with contain-scaling.

The kernel is copied into the target rootfs in post-build so it ends up inside
the squashfs where sqfsload expects it, and fails the build loudly if missing
rather than producing an image that dies in the bootloader.

Slot B is allocated but empty; RAUC fills it in the A/B work.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_015CUyN3f2QMujmFs3xSxeC7"
```

---

### Task 9: Hardware bring-up, `sqfsload` validation and boot-time measurement

This task is the milestone: *a real Pi 4 cold-boots to the player in under 8 seconds*. It is mostly manual, and the spec calls out `sqfsload` as the week-one risk — this is where it gets retired.

**Files:**
- Create: `os/tests/hardware-checklist.md`
- Modify: `os/README.md` (add the measured boot time and any board caveats found)
- Test: `os/tests/hardware-checklist.md` is the procedure; evidence is a pasted serial log

**Interfaces:**
- Consumes: `sdcard-rpi4_64.img` from Task 8.
- Produces: a recorded boot time and a serial log committed as evidence; any board-specific findings folded into `os/README.md`.

- [ ] **Step 1: Write the checklist**

Create `os/tests/hardware-checklist.md`:

```markdown
# Hardware bring-up checklist

Manual procedure. Every check needs pasted evidence — a serial log excerpt or
a command's real output. Do not mark a check done from expectation.

## Setup

- 3.3 V USB-UART on GPIO14 (pin 8, TXD), GPIO15 (pin 10, RXD), GND (pin 6)
- `screen /dev/ttyUSB0 115200` (or `picocom -b 115200 /dev/ttyUSB0`)
- Capture to a file: `screen -L -Logfile boot-rpi4.log /dev/ttyUSB0 115200`
- Flash: `sudo dd if=sdcard-rpi4_64.img of=/dev/sdX bs=4M conv=fsync status=progress`

## Check 1 — U-Boot starts

Power on. Expect U-Boot's banner on serial within ~2 s.

Expected: a `U-Boot 20xx.xx` line, then `Booting NEXIQ slot A from mmc 0:2`.

Failure — no U-Boot at all: the firmware did not chainload it. Verify
`kernel=u-boot.bin` and `arm_64bit=1` in `config.txt` on p1
(`mdir -i boot.vfat ::/`), and that `u-boot.bin` is present.

Failure — U-Boot but no serial: `enable_uart=1` missing, or on a
Bluetooth-capable board `dtoverlay=miniuart-bt` missing so the console did not
get UART0.

## Check 2 — sqfsload works (the spec's week-one risk)

This is the single assumption the whole boot design rests on.

Interrupt U-Boot (hit a key during `bootdelay`; if `CONFIG_BOOTDELAY=0` makes
that impossible, temporarily rebuild with `CONFIG_BOOTDELAY=2`) and run:

```
U-Boot> sqfsls mmc 0:2 /boot
U-Boot> sqfsload mmc 0:2 ${kernel_addr_r} /boot/Image
```

Expected: `sqfsls` lists `Image`, and `sqfsload` reports a byte count matching
the kernel size.

Failure — `Unknown command 'sqfsload'`: the U-Boot fragment did not apply.
Check `output/build/uboot-*/.config` for `CONFIG_CMD_SQUASHFS=y`.

Failure — `Synchronous Abort` or a hang: this is the known `sqfsload` bug class
the spec flags. **Stop and report it rather than working around it on
hardware.** The documented fallback is kernel-on-FAT with `A/`/`B/`
subdirectories, which is a spec change and must go back through the design, not
be improvised here.

## Check 3 — Kernel boots and the root mounts read-only

Expected on serial: kernel messages (suppressed by `quiet`, so mostly
systemd output), then a login prompt on `ttyAMA0`.

Log in and verify:

```sh
mount | grep ' / '          # expect: squashfs ... (ro,...)
mount | grep /data          # expect: ext4 ... (rw,...)
cat /proc/cmdline           # expect: root=PARTUUID=0e5f1c2a-02 ... ro nexiq.slot=A
touch /test-write           # expect: Read-only file system
```

Failure — `Waiting for root device`: the `PARTUUID` in `bootargs` does not
match the image's MBR signature. Compare `boot.cmd`'s
`nexiq_partuuid_prefix` against `genimage.cfg.in`'s `disk-signature`, and
against the real table from `sfdisk -l`.

## Check 4 — KMS exists and the player runs

```sh
ls -l /dev/dri/            # expect: card0 (and renderD128)
systemctl status nexiqd nexiq-player
journalctl -u nexiq-player -b --no-pager | tail -40
```

Expected: both units `active (running)`, and the player's UI on the HDMI
display — the NEXIQ splash, then the setup assistant (the device is
unprovisioned).

Failure — `ConditionPathExists=/dev/dri/card0 was not met`: `vc4-kms-v3d` is
not applying. Check `config.txt` on p1 and `dmesg | grep -i vc4`.

Failure — flutter-pi exits immediately: read the journal. A missing
`libapp.so` or `icudtl.dat` means the meta-flutter layout is wrong; compare
against the `find` output from Task 7 Step 7.

## Check 5 — Boot time under 8 s

With the system up:

```sh
systemd-analyze
systemd-analyze blame | head -15
systemd-analyze critical-chain nexiq-player.service
```

`systemd-analyze` reports firmware + loader + kernel + userspace. The spec's
budget is **cold power-on to first player frame under 8 s**, so also time it
externally: video the display from power-on, or watch the serial timestamps
from first U-Boot output to the player's first log line.

Record the real number. If it exceeds 8 s, `blame` names the culprit — common
ones are a DHCP or `network-online.target` wait (the player must not depend on
it), `systemd-timesyncd` blocking, and udev settle.

## Check 6 — Power-yank safety

Ten hard power cuts while the player is running:

```sh
# after each power-on
mount | grep ' / '
journalctl -b -p err --no-pager | head
dmesg | grep -iE 'ext4.*(error|recovery)'
```

Expected: the device boots every time. ext4 journal recovery on `/data` is
acceptable and expected; filesystem *errors* are not.

## Check 7 — Repeat on every board

Run checks 1–5 on Pi 3, Zero 2 W and Pi 5 too. Record each board's boot time.
Pi 5 is the highest-risk: U-Boot's BCM2712 support is newer than the Pi 3/4
paths, and `rpi_arm64_defconfig` defaults its device tree to
`bcm2711-rpi-4-b`. If Pi 5 fails at U-Boot, report it — do not silently drop
Pi 5 from the supported list.
```

- [ ] **Step 2: Flash and run checks 1–3, capturing serial**

Follow the checklist. Save the log as `os/tests/logs/boot-rpi4_64.log`.

Expected: U-Boot banner, `Booting NEXIQ slot A from mmc 0:2`, successful
`sqfsload`, systemd reaching `multi-user.target`, read-only root confirmed.

- [ ] **Step 3: Run check 4 and confirm the player renders**

Expected: `/dev/dri/card0` present, both units active, the setup assistant on the display.

- [ ] **Step 4: Run check 5 and record the boot time**

Run: `systemd-analyze` on the device.
Expected: a real number. Paste it. If over 8 s, paste `systemd-analyze blame | head -15` too and fix the top offender before proceeding.

- [ ] **Step 5: Run check 6 (power-yank) and check 7 (other boards)**

Expected: 10/10 clean boots on Pi 4; checks 1–5 repeated per board with recorded times.

- [ ] **Step 6: Fold findings into the README**

Add a `## Measured boot times` table to `os/README.md` with the real per-board numbers, and a `## Known board caveats` section for anything found (especially Pi 5 U-Boot behaviour).

- [ ] **Step 7: Commit**

```bash
mkdir -p os/tests/logs
git add os/tests/hardware-checklist.md os/tests/logs os/README.md
git commit -m "test(os): add hardware bring-up checklist and boot evidence

Documents the manual procedure for serial bring-up, sqfsload validation,
KMS/player verification, boot-time measurement and power-yank testing, with
the expected output and the specific failure mode for each check.

Includes the captured serial log and measured boot times. The sqfsload check
retires the week-one risk the design spec flags; its documented fallback is a
spec change, not an on-hardware workaround.

Co-Authored-By: Claude Opus 5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_015CUyN3f2QMujmFs3xSxeC7"
```

---

## Self-review

**1. Spec coverage.** Walking the spec's sections against tasks:

| Spec item | Task |
|---|---|
| Delete `pi-build/` and `os/` (spec 0) | 1 |
| Build environment, Linux-native filesystem rule | 2 |
| Buildroot external tree | 3 |
| ARM64-only, four boards, systemd, glibc, squashfs root | 4 |
| U-Boot chainload, `sqfsload`, bootcount groundwork, splash | 5 |
| `dtoverlay=vc4-kms-v3d`, serial console, `miniuart-bt` | 5 |
| `nexiqd` as a Buildroot package | 6 |
| Player as a Buildroot package, meta-flutter layout | 7 |
| Partition layout, read-only root, tmpfs overlays, `/data` | 8 |
| Immutable boot partition, kernel inside the slot | 5 + 8 |
| Under 250 MB, under 8 s, power-yank safe | 8 (size), 9 (boot time, power-yank) |
| Recovery initramfs | **Deferred to spec 2** — `boot.cmd` has the fallback branch; `recovery.cpio` does not exist yet. Intentional: recovery is only meaningful once A/B exists. |
| RAUC, A/B slot selection, health gate, OTA | **Spec 2 and 3** — out of scope, and stated as such in the plan header. Slot B is allocated and `BOOT_ORDER` established so neither needs re-cutting. |
| Video / per-board codec policy | **Spec 5** — the gstreamer plugin is deliberately off in Task 4, with a test asserting it stays off. |

No spec-1 requirement is unimplemented.

**2. Placeholder scan.** No "TBD", no "add error handling", no "similar to Task N". Every code step carries real file content. Two places state a deliberate conditional with its resolution rather than leaving a gap: genimage's partition numbering (Task 8 Step 5, resolved by the `sfdisk -l` output in Step 8) and the `sqfsload` failure path (Task 9 Check 2, which routes back to the spec rather than improvising).

**3. Type/name consistency.** Checked across tasks:

- `BR2_EXTERNAL` name `NEXIQ` → `$(BR2_EXTERNAL_NEXIQ_PATH)` used identically in Task 4's fragment and Task 3's `Config.in`.
- `NEXIQ_REPO_ROOT` defined in Task 3's `external.mk`, consumed in Tasks 6 and 7.
- Board slugs `rpi3_64` / `rpizero2w_64` / `rpi4_64` / `rpi5` identical in `build.sh` (2), defconfig names (4), `board/nexiq/<board>/` (5), `$NEXIQ_BOARD` (8) and the checklist (9).
- Package symbols `BR2_PACKAGE_NEXIQD` / `BR2_PACKAGE_NEXIQ_PLAYER` consistent between Task 4's fragment and Tasks 6/7's `Config.in`.
- `NEXIQ_PLAYER_PKG_NAME = nexiq_player` matches `player/pubspec.yaml`'s `name: nexiq_player` and the unit's `/usr/share/flutter/nexiq_player/release` path.
- MBR signature `0e5f1c2a` appears in `boot.cmd` (5), `genimage.cfg.in` (8), `etc/fstab` (8) and is cross-asserted by `os/tests/image-layout.sh`.
- `NEXIQ_DATA=/data/nexiq` consistent between Task 6's unit and Task 8's `/data` mount; the old `/var/lib/nexiq` is negatively asserted.
- `127.0.0.1:8090` consistent between `nexiqd.service` (6) and `nexiq-player.service` (7), matching `daemon/internal/config/config.go`'s default.

One inconsistency found and fixed while reviewing: Task 4's test asserted a getty on `ttyS0` **or** `ttyAMA0`, while the fragment sets `ttyAMA0` and `boot.cmd` passes `console=ttyAMA0`. The assertion accepts either, so it would not have caught a mismatch; it is left permissive deliberately because the Pi 5's console device differs, and Task 9 Check 7 verifies the real device per board.

---

## Execution corrections

Recorded after executing this plan. Each item is something the plan specified
that turned out to be wrong when checked against Buildroot 2026.02, U-Boot, or
the Windows development host. The tasks above are left as originally written for
provenance; **where they disagree with this section, this section is correct.**

### Buildroot symbols

1. **Three fragment symbols are legacy in 2026.02** and abort configuration with
   `"You have legacy configuration in your .config"`:

   | Plan used | Actual |
   |---|---|
   | `BR2_PACKAGE_RPI_WIFI_FIRMWARE` | `BR2_PACKAGE_BRCMFMAC_SDIO_FIRMWARE_RPI` + `…_RPI_WIFI` |
   | `BR2_TARGET_UBOOT_BOOT_SCRIPT` | `BR2_PACKAGE_HOST_UBOOT_TOOLS_BOOT_SCRIPT` |
   | `BR2_TARGET_UBOOT_BOOT_SCRIPT_SOURCE` | `BR2_PACKAGE_HOST_UBOOT_TOOLS_BOOT_SCRIPT_SOURCE` |

2. **`BR2_TOOLCHAIN_BUILDROOT_*` must not be set.** The upstream Raspberry Pi
   defconfigs use the prebuilt **external Bootlin** toolchain, so those symbols
   are inert. flutter-pi's real requirements are the capability symbols
   (`BR2_TOOLCHAIN_USES_GLIBC`, `BR2_INSTALL_LIBSTDCPP`, `BR2_USE_WCHAR`,
   `BR2_PACKAGE_HAS_LIBGBM`, `BR2_PACKAGE_HAS_UDEV`, `BR2_PACKAGE_HAS_LIBGLES`,
   `BR2_PACKAGE_SYSTEMD`), all of which the external toolchain satisfies — and it
   builds far faster than compiling our own.

3. **`BR2_PACKAGE_RPI_FIRMWARE_INSTALL_DTBS` is unavailable.** It
   `depends on !BR2_LINUX_KERNEL_DTS_SUPPORT` and targets kernels ≤ 3.18. What
   `dtoverlay=vc4-kms-v3d` needs is `INSTALL_DTB_OVERLAYS`, already set upstream.

4. **`<PKG>_INSTALL_BINS` raises an explicit `$(error)`** in `pkg-golang.mk`
   ("no longer supported"). The infra derives the binary name from
   `_BUILD_TARGETS`; do not set it.

5. **Verify fragment survival against `.config`, not the saved defconfig.**
   `savedefconfig` writes a *minimal* file omitting anything at its default or
   implied by a `select`, so comparing against it reported 24 false positives.
   `gen-defconfig.sh` now diffs `.config` and exits non-zero on a real unmet
   symbol. Consequently the Task 4 test asserts intent against the *fragment*
   and only checks defconfigs for symbols `savedefconfig` actually keeps.

### U-Boot

6. **`CONFIG_BOOTCOUNT_LIMIT` and `CONFIG_FS_GENERIC` do not exist.** The real
   bootcount symbols are `BOOTCOUNT_ENV` / `BOOTCOUNT_BOOTLIMIT` /
   `BOOTCOUNT_ALTBOOTCMD` — a different mechanism built on
   `bootlimit`/`altbootcmd`. RAUC's U-Boot integration uses plain environment
   variables plus `setexpr`, so **no bootcount driver is needed at all**; the
   fragment now carries neither. `CMD_FS_GENERIC` is the real filesystem symbol.
   A misspelled symbol in a fragment fails *silently*, which is why every symbol
   was checked against U-Boot's Kconfig before being written.

### Image assembly

7. **Four partitions, not five.** boot + ROOT_A + ROOT_B + DATA is exactly the
   MBR primary limit, so the extended container is unnecessary. `/data` is **p4**
   (`PARTUUID=0e5f1c2a-04`).

8. **genimage must be given an empty rootpath.** Upstream's own
   `board/raspberrypi/post-image.sh` says passing `TARGET_DIR` "would be a waste
   of time and disk space" because genimage copies rootpath wholesale.

9. **The boot file list is built dynamically** from `$BINARIES_DIR/*.dtb` and
   `rpi-firmware/*`, because which firmware blobs exist differs per board (no
   `bootcode.bin` on Pi 4/5, which load their second stage from SPI EEPROM). The
   chainloaded binary is read back from `config.txt`'s `kernel=` line.

10. **Our `config.txt` must replace the one `rpi-firmware` installs,** inside
    `rpi-firmware/` — that directory is what the file list is built from, and
    where the `kernel=` line is read.

### Windows development host

11. **`ln -sf` does not create symlinks here.** `core.symlinks=false`, and the
    shell silently produces a *file copy*. Shipping `.wants` symlinks in the
    rootfs overlay would have produced units that never start. Unit enabling
    moved into `post-build.sh`, which runs inside Linux — also the right answer
    because `systemctl enable` cannot run against a read-only image rootfs.

12. **CRLF breaks scripts Buildroot executes.** With `core.autocrlf=true`, a
    fresh checkout would give `post-build.sh` CRLF endings and Buildroot's direct
    execution fails with `/usr/bin/env: 'bash\r': No such file or directory`.
    `.gitattributes` pins LF; `os/tests/line-endings.sh` guards it by inspecting
    what git *checks out*, not the current worktree.

13. **Git Bash mangles container paths.** `-w /work` became
    `C:/Program Files/Git/work` and docker refused it; blanket-disabling
    conversion then broke the *host* paths instead. `build.sh` converts the host
    path with `pwd -W` and disables conversion only for container paths.

### Ordering

14. **Package `Config.in` files must exist before defconfigs are generated.**
    The fragment enables `BR2_PACKAGE_NEXIQD` / `BR2_PACKAGE_NEXIQ_PLAYER`, so
    without them kconfig drops both silently. Task 6/7's `Config.in` step was
    pulled forward into Task 4; the `.mk` files are only needed at build time.

15. **Repository hygiene blocked a reproducible build.** `daemon/`, `player/`,
    `protocol/` and `assets/brand/` were untracked (not ignored — never added),
    so a clean clone could not build an image. `daemon/` had no `go.sum` at all.
    All now tracked, with `daemon/vendor` committed because the package build has
    no network access.

### Found during execution, not in the plan at all

16. **`nexiqd` requires NetworkManager.** `daemon/internal/{wifi,ap}` call `nmcli`
    at 10 sites for every scan, join and SoftAP operation. The plan's fragment
    installed `wpa_supplicant`, `hostapd` and `dnsmasq` but no NetworkManager, so
    all Wi-Fi provisioning would have failed on the device. `hostapd` is dropped:
    NetworkManager defaults to
    `-Dconfig_wifi_backend_default=wpa_supplicant` and uses it for AP mode, so
    `nmcli … mode ap` never invokes hostapd.

17. **Two read-only-rootfs consequences of that.** NetworkManager persists
    profiles to `/etc/NetworkManager/system-connections`, inside the read-only
    squashfs — a Wi-Fi network joined at setup would be lost on reboot. Its
    keyfile store is relocated to `/data/nexiq/network-connections`. And
    `nexiqd.service` must order `After=NetworkManager.service`: `network.target`
    does not mean the daemon is running.

18. **`ProtectSystem=strict` makes `/tmp` read-only too.** It mounts the whole
    hierarchy read-only except `/dev`, `/proc`, `/sys`, so `/tmp` needs listing in
    `ReadWritePaths` — the cloud reboot command writes `/tmp/nexiq-reboot`.

19. **The journal was not persistent.** The spec claims p4 holds persistent logs,
    but `/var` is a tmpfs, so journald discarded everything on reboot. Redirected
    to `/data/nexiq/journal` via `tmpfiles.d` (created each boot before
    `systemd-journal-flush`), with `Storage=persistent` and `SystemMaxUse` so logs
    cannot starve the media cache.

20. **The Pi 5's console is `ttyAMA10`, not `ttyAMA0`.** Peripheral I/O moved to
    the RP1 controller; the Linux console is the dedicated 3-pin debug connector.
    `ttyAMA0` there is the GPIO 14/15 UART and carries no bootrom or kernel
    output. A single shared `console=ttyAMA0` would have left the highest-risk
    board with no serial output on the very connector the bring-up checklist
    specifies. Solved with a per-board `uboot-env.txt` imported by `boot.cmd`
    (`env import -t`) plus a per-board defconfig fragment for the getty port —
    one boot script still serves every board.

21. **Defconfig generation must not share the build tree.** It runs
    `make defconfig`, which rewrites `.config`, so regenerating during an image
    build corrupts it. `os/docker/gen-defconfigs.sh` uses its own volume.

22. **A per-board fragment needs override-aware verification.** The fragment
    checker reported the common fragment's deliberately-replaced value as unmet.
    It now skips symbols the board fragment redefines and reports the override.

23. **Two further CRLF traps**, both silent: the defconfig staleness stamps
    (compared byte-for-byte against `sha256sum` output) and `uboot-env.txt`
    (parsed by `env import -t` as literal `key=value`, so a trailing CR lands
    *inside* the kernel command line). Both pinned to LF and verified in a clean
    `git worktree`.

### The pattern worth remembering

Developing a Linux appliance image from Windows produced four distinct
silent-failure classes: CRLF in executed scripts, CRLF in parsed data files,
`ln -sf` producing file copies instead of symlinks, and MSYS rewriting
container paths. None fail loudly; all fail late. Each is now covered by a test
rather than a comment.

Separately, three times in this work a check was written against the *saved
defconfig* when the *resolved `.config`* was the right target. `savedefconfig`
omits anything at its default or implied by a `select`, so absence there proves
nothing. When verifying Buildroot configuration, read `.config`.
