#!/usr/bin/env bash
# Regenerate the NEXIQ board defconfigs from the fragments.
#
# Run this after ANY change to configs/nexiq_common.fragment or a per-board
# configs/nexiq_<board>.fragment. os/tests/defconfigs.sh compares a stamped
# fragment hash and fails if you forget.
#
# Uses its OWN Buildroot checkout in a dedicated volume (nexiq-br-gen) so
# regeneration never disturbs an in-progress image build: generating a defconfig
# runs `make defconfig`, which rewrites .config in the tree it runs in.
#
# Usage: os/docker/gen-defconfigs.sh [board ...]     (default: every Pi board)
set -euo pipefail

# Buildroot LTS point release, pinned by tag AND commit: a moved or re-pushed
# tag fails the build instead of silently changing the OS. 2026.02.3 ships
# host Go 1.26.3 (nexiqd's go directive must not exceed it) and Flutter 3.29.2.
BUILDROOT_VERSION=2026.02.3
BUILDROOT_COMMIT=679b9ead7620bbf193620d1ebf56f53c1764d37a
BUILDROOT_GIT=https://gitlab.com/buildroot.org/buildroot.git
IMAGE_TAG=nexiq-os-build:bookworm
GEN_VOLUME=nexiq-br-gen

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"

# Git Bash / MSYS rewrites container-absolute paths into Windows paths; convert
# the host path ourselves and disable conversion for the container ones.
HOST_REPO="$REPO_ROOT"
case "$(uname -s 2>/dev/null)" in
  MINGW*|MSYS*|CYGWIN*)
    HOST_REPO="$(cd "$REPO_ROOT" && pwd -W 2>/dev/null || printf %s "$REPO_ROOT")"
    export MSYS_NO_PATHCONV=1
    export MSYS2_ARG_CONV_EXCL="*"
    ;;
esac

# board -> upstream defconfig. Pi 5 has no _64 suffix upstream; it is 64-bit only.
board_upstream() {
  case "$1" in
    rpi3_64|rpi3_64_bootonly|rpi3_64_prebuilt|rpi3_64_os1) echo raspberrypi3_64 ;;
    rpizero2w_64|rpizero2w_64_prebuilt|rpizero2w_64_os1) echo raspberrypizero2w_64 ;;
    rpi4_64|rpi4_64_prebuilt|rpi4_64_os1) echo raspberrypi4_64 ;;
    rpi5|rpi5_prebuilt|cm5_prebuilt|rpi5_os1) echo raspberrypi5 ;;
    qemu_aarch64) echo qemu_aarch64_virt ;;
    *) echo "unknown board: $1" >&2; return 1 ;;
  esac
}

BOARDS=("$@")
[ "${#BOARDS[@]}" -eq 0 ] && BOARDS=(rpi3_64 rpizero2w_64 rpi4_64 rpi5
  rpi3_64_prebuilt rpizero2w_64_prebuilt rpi4_64_prebuilt rpi5_prebuilt cm5_prebuilt
  rpi3_64_os1 rpizero2w_64_os1 rpi4_64_os1 rpi5_os1)

PAIRS=""
for b in "${BOARDS[@]}"; do
  PAIRS="${PAIRS}${b}:$(board_upstream "$b") "
done

# The upstream Pi defconfigs pick the Bootlin external toolchain, which kconfig
# only offers on an x86_64 host. Generating on Apple Silicon silently resolves a
# different toolchain and drops systemd and the player, so pass the same
#   NEXIQ_PLATFORM=linux/amd64
# that os/docker/build.sh uses there.
PLATFORM_ARGS=()
if [ -n "${NEXIQ_PLATFORM:-}" ]; then
  PLATFORM_ARGS=(--platform "$NEXIQ_PLATFORM")
  echo "==> forcing container platform: $NEXIQ_PLATFORM"
fi

command -v docker >/dev/null 2>&1 || { echo "docker not found on PATH" >&2; exit 1; }
docker build "${PLATFORM_ARGS[@]}" -q -t "$IMAGE_TAG" "$HOST_REPO/os/docker" >/dev/null
docker volume create "$GEN_VOLUME" >/dev/null

docker run --rm "${PLATFORM_ARGS[@]}" \
  -v "${GEN_VOLUME}:/work" \
  -v "${HOST_REPO}/os/buildroot:/repo/os/buildroot" \
  -e "BUILDROOT_VERSION=${BUILDROOT_VERSION}" \
  -e "BUILDROOT_COMMIT=${BUILDROOT_COMMIT}" \
  -e "BUILDROOT_GIT=${BUILDROOT_GIT}" \
  -e "BR2_EXTERNAL=/repo/os/buildroot" \
  -e "PAIRS=${PAIRS}" \
  -w /work \
  "$IMAGE_TAG" \
  bash -euo pipefail -c '
    if [ ! -d buildroot/.git ]; then
      echo "==> cloning Buildroot ${BUILDROOT_VERSION} (defconfig generation tree)"
      git clone --quiet --depth 1 --branch "${BUILDROOT_VERSION}" "${BUILDROOT_GIT}" buildroot
    elif [ "$(git -C buildroot rev-parse HEAD)" != "${BUILDROOT_COMMIT}" ]; then
      echo "==> updating the generation tree to Buildroot ${BUILDROOT_VERSION}"
      git -C buildroot fetch --quiet --depth 1 origin "refs/tags/${BUILDROOT_VERSION}:refs/tags/${BUILDROOT_VERSION}"
      git -C buildroot checkout --quiet --force "${BUILDROOT_COMMIT}"
      rm -f buildroot/.config
    fi
    if [ "$(git -C buildroot rev-parse HEAD)" != "${BUILDROOT_COMMIT}" ]; then
      echo "Buildroot ${BUILDROOT_VERSION} is not ${BUILDROOT_COMMIT}: refusing to generate" >&2
      exit 1
    fi
    cd buildroot
    rc=0
    for pair in ${PAIRS}; do
      board="${pair%%:*}"
      upstream="${pair##*:}"
      echo "######## ${board} (from ${upstream}) ########"
      bash /repo/os/buildroot/scripts/gen-defconfig.sh "${board}" "${upstream}" \
        2>&1 | grep -vE "warning: override" || rc=1
    done
    exit $rc
  '
