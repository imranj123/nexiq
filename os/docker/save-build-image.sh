#!/usr/bin/env bash
# Save the OS build container to the Desktop so a Docker purge doesn't cost a
# rebuild of the Debian toolchain image. The Buildroot tree itself lives in a
# named volume (nexiq-br-<board>) and is not in this file — rebuild that on
# the next `os/docker/build.sh`.
#
# Usage: os/docker/save-build-image.sh
# Restore: docker load -i ~/Desktop/nexiq-images/docker/nexiq-os-build-bookworm.tar.gz
set -euo pipefail
IMAGE_TAG=nexiq-os-build:bookworm
DEST="${NEXIQ_IMAGE_BACKUP:-$HOME/Desktop/nexiq-images/docker}"
OUT="$DEST/nexiq-os-build-bookworm.tar.gz"

command -v docker >/dev/null 2>&1 || { echo "docker not found" >&2; exit 1; }
docker image inspect "$IMAGE_TAG" >/dev/null 2>&1 || {
  echo "$IMAGE_TAG is not on this machine. Build it once with:" >&2
  echo "  NEXIQ_PLATFORM=linux/amd64 os/docker/build.sh rpi3_64_prebuilt shell" >&2
  echo "then run this script again." >&2
  exit 1
}

mkdir -p "$DEST"
echo "==> saving $IMAGE_TAG to $OUT"
docker save "$IMAGE_TAG" | gzip -c > "$OUT"
ls -lh "$OUT"
echo "restore: docker load -i \"$OUT\""
