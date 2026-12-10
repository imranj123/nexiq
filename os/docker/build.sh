#!/usr/bin/env bash
# Build a NEXIQ appliance OS image inside the build container.
#
# Usage: os/docker/build.sh <board> [extra make args...]
#        <board> = rpi4_64_prebuilt | rpi5_prebuilt | rpizero2w_64_prebuilt |
#                  rpi3_64_prebuilt (production images, prebuilt Flutter engine)
#                  cm5_prebuilt (official IO Board, development only)
#                  rpi3_64 | rpizero2w_64 | rpi4_64 | rpi5 (engine from source)
#                  rpi3_64_bootonly | qemu_aarch64
#
# What goes into the image (environment, all optional):
#   NEXIQ_CHANNEL     dev | beta | stable | local — which cloud it talks to (dev)
#   NEXIQ_LOCAL_CLOUD_URL  for local: the device endpoint of a cloud on the LAN,
#                     e.g. ws://192.168.1.12:8787/v1/connect (development only)
#   NEXIQ_FLAVOR      development | release — root login or none (development)
#   NEXIQ_OS_VERSION  stamped into /etc/os-release (0.0.0-dev)
#   NEXIQ_GIT_SHA     stamped as BUILD_ID (the checkout's HEAD)
#
# Two volumes, both Linux-native, never bind mounts from the host:
#   nexiq-br-<board>  the per-board Buildroot tree (toolchain + output)
#   nexiq-br-dl       the shared source download cache (BR2_DL_DIR)
#
# The download cache is shared deliberately: it runs to several GB and the
# build host has little free disk, so duplicating it per board is not viable.
# Build one board at a time for the same reason.
#
# A Windows bind mount is case-insensitive and very slow and breaks Buildroot in
# confusing ways hours into a build, so the tree lives in a named volume and the
# repo is mounted read-only at /repo — a build can never mutate your worktree.
set -euo pipefail

# Buildroot LTS point release, pinned by tag AND commit: a moved or re-pushed
# tag fails the build instead of silently changing the OS. 2026.02.3 ships
# host Go 1.26.3 (nexiqd's go directive must not exceed it) and Flutter 3.29.2.
BUILDROOT_VERSION=2026.02.3
BUILDROOT_COMMIT=679b9ead7620bbf193620d1ebf56f53c1764d37a
BUILDROOT_GIT=https://gitlab.com/buildroot.org/buildroot.git
IMAGE_TAG=nexiq-os-build:bookworm
DL_VOLUME=nexiq-br-dl

usage() {
  cat >&2 <<'EOF'
usage: os/docker/build.sh <board> [extra make args...]
  board: rpi4_64_prebuilt | rpi5_prebuilt | rpizero2w_64_prebuilt | rpi3_64_prebuilt
         rpi3_64 | rpizero2w_64 | rpi4_64 | rpi5 | rpi3_64_bootonly | qemu_aarch64
         cm5_prebuilt (development only)
         rpi3_64_os1 | rpizero2w_64_os1 | rpi4_64_os1 | rpi5_os1 (NEXIQ OS 1: the shell, no Flutter)
  env:   NEXIQ_CHANNEL=dev|beta|stable|local NEXIQ_FLAVOR=development|release
         NEXIQ_LOCAL_CLOUD_URL=ws://<lan-ip>:8787/v1/connect (local only)
         NEXIQ_OS_VERSION=1.2.3

examples:
  os/docker/build.sh rpi4_64                 # full build
  os/docker/build.sh rpi4_64 menuconfig      # interactive config
  os/docker/build.sh rpi4_64 nexiqd-rebuild  # rebuild one package
  os/docker/build.sh rpi4_64 shell           # interactive shell in the tree
  os/docker/build.sh rpi4_64 sbom            # output/sbom.cdx.json (CycloneDX)
EOF
  exit 2
}

BOARD="${1:-}"
case "$BOARD" in
  rpi3_64|rpizero2w_64|rpi4_64|rpi5|rpi3_64_bootonly|qemu_aarch64) ;;
  rpi3_64_prebuilt|rpi4_64_prebuilt|rpi5_prebuilt|rpizero2w_64_prebuilt|cm5_prebuilt) ;;
  rpi3_64_os1|rpizero2w_64_os1|rpi4_64_os1|rpi5_os1) ;;
  ""|-h|--help) usage ;;
  *) echo "unknown board: $BOARD" >&2; usage ;;
esac
shift

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"

NEXIQ_CHANNEL="${NEXIQ_CHANNEL:-dev}"
NEXIQ_FLAVOR="${NEXIQ_FLAVOR:-development}"
NEXIQ_OS_VERSION="${NEXIQ_OS_VERSION:-0.0.0-dev}"
NEXIQ_GIT_SHA="${NEXIQ_GIT_SHA:-$(git -C "$REPO_ROOT" rev-parse HEAD 2>/dev/null || echo unknown)}"
case "$NEXIQ_CHANNEL" in dev|beta|stable|local) ;; *) echo "NEXIQ_CHANNEL must be dev, beta, stable or local" >&2; exit 2 ;; esac
case "$NEXIQ_FLAVOR" in development|release) ;; *) echo "NEXIQ_FLAVOR must be development or release" >&2; exit 2 ;; esac
if [ "$BOARD" = cm5_prebuilt ] && [ "$NEXIQ_FLAVOR" = release ]; then
  echo "CM5 production is disabled until verified boot, encrypted DATA and secure-element bench gates pass" >&2
  exit 2
fi
if [ "$NEXIQ_CHANNEL" = stable ] && [ "$NEXIQ_FLAVOR" != release ]; then
  echo "stable images are release flavour: a production device never allows root login" >&2
  exit 2
fi
if [ "$NEXIQ_CHANNEL" = local ]; then
  [[ "${NEXIQ_LOCAL_CLOUD_URL:-}" =~ ^wss?://[A-Za-z0-9.:-]+/v1/connect$ ]] || {
    echo "local images need NEXIQ_LOCAL_CLOUD_URL, e.g. ws://192.168.1.12:8787/v1/connect" >&2
    exit 2
  }
  [ "$NEXIQ_FLAVOR" = development ] || { echo "local images are development flavour: a release never talks to a LAN cloud" >&2; exit 2; }
fi
[[ "$NEXIQ_OS_VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || { echo "NEXIQ_OS_VERSION must look like 1.2.3" >&2; exit 2; }
echo "==> ${BOARD}: channel ${NEXIQ_CHANNEL}, flavour ${NEXIQ_FLAVOR}, version ${NEXIQ_OS_VERSION} (${NEXIQ_GIT_SHA:0:12})"
VOLUME="nexiq-br-${BOARD}"
BR_WORKDIR=/work

# Git Bash / MSYS on Windows rewrites POSIX-looking arguments into Windows
# paths, which mangles container-side paths such as -w /work into
# "C:/Program Files/Git/work" and makes docker reject them. Blanket-disabling
# the conversion is wrong too, because the HOST paths we pass (build context,
# bind mount source) genuinely need it. So: convert the host path ourselves
# with pwd -W, then disable conversion so container paths pass through intact.
HOST_REPO="$REPO_ROOT"
case "$(uname -s 2>/dev/null)" in
  MINGW*|MSYS*|CYGWIN*)
    HOST_REPO="$(cd "$REPO_ROOT" && pwd -W 2>/dev/null || printf %s "$REPO_ROOT")"
    export MSYS_NO_PATHCONV=1
    export MSYS2_ARG_CONV_EXCL="*"
    ;;
esac

# "shell" and "sbom" are convenience targets, not make targets. "sbom" writes
# output/sbom.cdx.json: Buildroot's CycloneDX description of the configured
# image (packages, versions, licences, CPEs, patches), for os/security/cve-scan.py.
WANT_SHELL=0
WANT_SBOM=0
if [ "${1:-}" = "shell" ]; then WANT_SHELL=1; shift; fi
if [ "${1:-}" = "sbom" ]; then WANT_SBOM=1; shift; fi

# Mount the developer password hash as a file, so it never enters Docker's
# environment or the build log. No hash selects the ordinary pilot image.
DEV_HASH_ARGS=()
DEV_HASH_IN_CONTAINER=""
if [ -n "${NEXIQ_DEVELOPER_PASSWORD_HASH_FILE:-}" ]; then
  case "$BOARD:$NEXIQ_FLAVOR:$NEXIQ_CHANNEL" in
    *_os1:development:dev) ;;
    *) echo 'developer access requires an OS 1 development image on the dev channel' >&2; exit 2 ;;
  esac
  hash_file="$(cd "$(dirname "$NEXIQ_DEVELOPER_PASSWORD_HASH_FILE")" && pwd)/$(basename "$NEXIQ_DEVELOPER_PASSWORD_HASH_FILE")"
  [ -f "$hash_file" ] || { echo 'developer password hash file missing' >&2; exit 2; }
  DEV_HASH_IN_CONTAINER=/run/nexiq-build-developer-hash
  DEV_HASH_ARGS=(-v "$hash_file:$DEV_HASH_IN_CONTAINER:ro")
fi

# On an Apple Silicon Mac, Docker runs arm64 containers natively, but the
# upstream Raspberry Pi defconfigs use the Bootlin EXTERNAL toolchain, whose
# binaries are x86_64-hosted and will not execute there. Set
#   NEXIQ_PLATFORM=linux/amd64
# to run the build emulated (slower but works), or switch the defconfig to
# Buildroot's internal toolchain (BR2_TOOLCHAIN_BUILDROOT) to build natively.
PLATFORM_ARGS=()
if [ -n "${NEXIQ_PLATFORM:-}" ]; then
  PLATFORM_ARGS=(--platform "$NEXIQ_PLATFORM")
  echo "==> forcing container platform: $NEXIQ_PLATFORM"
fi

command -v docker >/dev/null 2>&1 || { echo "docker not found on PATH" >&2; exit 1; }

echo "==> building container image"
docker build "${PLATFORM_ARGS[@]}" -q -t "$IMAGE_TAG" "$HOST_REPO/os/docker" >/dev/null

docker volume create "$VOLUME"    >/dev/null
docker volume create "$DL_VOLUME" >/dev/null

RUN_CMD='
  set -euo pipefail
  if [ ! -d buildroot/.git ]; then
    echo "==> cloning Buildroot ${BUILDROOT_VERSION}"
    git clone --quiet --depth 1 --branch "${BUILDROOT_VERSION}" "${BUILDROOT_GIT}" buildroot
  elif [ "$(git -C buildroot rev-parse HEAD)" != "${BUILDROOT_COMMIT}" ]; then
    # The volume holds an older Buildroot: move it to the pinned release and
    # start the output over (downloads live in the shared cache volume).
    echo "==> updating Buildroot to ${BUILDROOT_VERSION}; this build starts from clean"
    git -C buildroot fetch --quiet --depth 1 origin "refs/tags/${BUILDROOT_VERSION}:refs/tags/${BUILDROOT_VERSION}"
    git -C buildroot checkout --quiet --force "${BUILDROOT_COMMIT}"
    rm -rf buildroot/output buildroot/.config
  fi
  if [ "$(git -C buildroot rev-parse HEAD)" != "${BUILDROOT_COMMIT}" ]; then
    echo "Buildroot ${BUILDROOT_VERSION} is $(git -C buildroot rev-parse HEAD), expected ${BUILDROOT_COMMIT}: refusing to build" >&2
    exit 1
  fi
  cd buildroot

  if [ ! -f .config ]; then
    echo "==> configuring nexiq_${NEXIQ_BOARD}_defconfig"
    make BR2_EXTERNAL="${BR2_EXTERNAL}" "nexiq_${NEXIQ_BOARD}_defconfig"
  fi

  bash /repo/os/docker/select-rhea-proof.sh

  if [ "${WANT_SHELL}" = "1" ]; then exec bash; fi
  if [ "${WANT_SBOM}" = "1" ]; then
    make -s --no-print-directory BR2_EXTERNAL="${BR2_EXTERNAL}" show-info >output/show-info.json
    python3 utils/generate-cyclonedx -i output/show-info.json -o output/sbom.cdx.json \
      --project-name "nexiq-os-${NEXIQ_BOARD}" --project-version "${NEXIQ_OS_VERSION}"
    exec python3 /repo/os/security/sbom-kernel.py output/sbom.cdx.json output/build/linux-custom/Makefile
  fi
  exec make BR2_EXTERNAL="${BR2_EXTERNAL}" "$@"
'

# -t only when attached to a terminal, so CI and non-interactive runs work.
TTY_FLAGS=(-i)
[ -t 0 ] && TTY_FLAGS=(-i -t)

docker run --rm "${TTY_FLAGS[@]}" "${PLATFORM_ARGS[@]}" \
  -v "${VOLUME}:${BR_WORKDIR}" \
  -v "${DL_VOLUME}:/dl" \
  ${DEV_HASH_ARGS[@]+"${DEV_HASH_ARGS[@]}"} \
  -e "NEXIQ_DEVELOPER_PASSWORD_HASH_FILE=${DEV_HASH_IN_CONTAINER}" \
  -v "${HOST_REPO}:/repo:ro" \
  -e "BUILDROOT_VERSION=${BUILDROOT_VERSION}" \
  -e "BUILDROOT_COMMIT=${BUILDROOT_COMMIT}" \
  -e "BUILDROOT_GIT=${BUILDROOT_GIT}" \
  -e "BR2_EXTERNAL=/repo/os/buildroot" \
  -e "BR2_DL_DIR=/dl" \
  -e "NEXIQ_RHEA_PROOF=${NEXIQ_RHEA_PROOF:-0}" \
  -e "NEXIQ_BOARD=${BOARD}" \
  -e "NEXIQ_CHANNEL=${NEXIQ_CHANNEL}" \
  -e "NEXIQ_LOCAL_CLOUD_URL=${NEXIQ_LOCAL_CLOUD_URL:-}" \
  -e "NEXIQ_FLAVOR=${NEXIQ_FLAVOR}" \
  -e "NEXIQ_IDENTITY=${NEXIQ_IDENTITY:-software}" \
  -e "NEXIQ_DATA_SECURITY=${NEXIQ_DATA_SECURITY:-plaintext}" \
  -e "NEXIQ_OS_VERSION=${NEXIQ_OS_VERSION}" \
  -e "NEXIQ_GIT_SHA=${NEXIQ_GIT_SHA}" \
  -e "WANT_SHELL=${WANT_SHELL}" \
  -e "WANT_SBOM=${WANT_SBOM}" \
  -w "${BR_WORKDIR}" \
  "$IMAGE_TAG" \
  bash -c "$RUN_CMD" -- "$@"
