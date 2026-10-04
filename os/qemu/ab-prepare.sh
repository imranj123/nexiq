#!/usr/bin/env bash
# Prepare the emulated A/B update test (os/qemu/ab-test.py) from a finished
# build of a Raspberry Pi 3 image, as os-image.yml does every night.
#
# Usage: os/qemu/ab-prepare.sh OUT [board]      (board: rpi3_64_prebuilt)
#
# Other boards get the bundles and USB sticks only: the hardware checklist
# (os/tests/hardware-checklist.md, checks 14-18) uses them on a real unit.
#
# Writes into OUT:
#   sd.img             the built SD image, grown to 4 GiB (QEMU's SD model
#                      wants a power of two), with both bundles on a 1 GiB
#                      DATA partition that the first boot grows to the end
#   u-boot.bin         what the Pi firmware would load, and
#   qemu.dtb           the DTB it would hand over (miniuart-bt applied, so the
#                      PL011 is ttyAMA0, as run-rpi3.sh does)
#   good.raucb         the image's own rootfs as a newer release
#   broken.raucb       a newer one still, whose nexiqd cannot start
#   updates.img        a USB stick image (FAT) with both bundles, and
#   rescue.img         one with only the good one, for real units
#   ab.json            the versions, for the harness
#
# The bundles are real: built by mkbundle.sh from the image's rootfs and boot
# region, signed with the development key (which development images trust),
# and checked by the unit exactly as a release would be.
set -euo pipefail

OUT="${1:?usage: ab-prepare.sh OUT [board]}"
BOARD="${2:-rpi3_64_prebuilt}"
VOLUME="nexiq-br-${BOARD}"
REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
IMAGE_TAG=nexiq-os-build:bookworm
# Newer than any image this test runs on: anti-rollback (min-bundle-version)
# refuses anything older than the running release.
GOOD=99.0.1
BROKEN=99.0.2

command -v docker >/dev/null 2>&1 || { echo "missing: docker" >&2; exit 2; }
[ "$BOARD" != rpi3_64_prebuilt ] || command -v fdtoverlay >/dev/null 2>&1 || { echo "missing: fdtoverlay (dtc)" >&2; exit 2; }
docker volume inspect "$VOLUME" >/dev/null 2>&1 || {
	echo "no such volume: $VOLUME (build the board first)" >&2; exit 2; }
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"

# Root in the container: the rootfs is unpacked and packed again with its
# owners, modes and capabilities intact.
docker run --rm --user 0 \
	-v "${VOLUME}:/work:ro" \
	-v "${REPO_ROOT}:/repo:ro" \
	-v "${OUT}:/out" \
	-e GOOD="$GOOD" -e BROKEN="$BROKEN" -e BOARD="$BOARD" \
	-e OWNER="$(id -u):$(id -g)" \
	"$IMAGE_TAG" bash /repo/os/qemu/ab-bundles.sh

if [ -f "$OUT/bcm2710-rpi-3-b.dtb" ]; then
	fdtoverlay -i "$OUT/bcm2710-rpi-3-b.dtb" -o "$OUT/qemu.dtb" "$OUT/miniuart-bt.dtbo"
fi
echo "ab-prepare: ready in $OUT"
cat "$OUT/ab.json"
