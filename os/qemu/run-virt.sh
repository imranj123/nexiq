#!/usr/bin/env bash
# Boot the QEMU virt image (nexiq_qemu_aarch64) and show the player.
#
# This is not the Raspberry Pi sdcard. The Pi image stays on raspi3b and has
# no GPU there. This image is the same appliance on -M virt, with virtio-gpu
# scanout and Mesa softpipe, because this QEMU has no virtio-gpu-gl.
#
#   os/qemu/run-virt.sh
# Quit with Ctrl-A X. The window is the player; this terminal is the console.
set -euo pipefail

VOLUME="nexiq-br-qemu_aarch64"
HERE="$(cd "$(dirname "$0")" && pwd)"
OUT="${NEXIQ_QEMU_DIR:-${HERE}/out/qemu_aarch64}"
mkdir -p "$OUT"

for t in docker qemu-system-aarch64; do
  command -v "$t" >/dev/null 2>&1 || { echo "missing: $t (brew install qemu)" >&2; exit 1; }
done

echo "==> copying artefacts out of volume ${VOLUME}"
docker run --rm -v "${VOLUME}:/work:ro" -v "${OUT}:/out" debian:bookworm-slim sh -euc '
  I=/work/buildroot/output/images
  cp "$I/Image" "$I/rootfs.ext2" /out/
'

echo "==> booting (Ctrl-A X to quit)"
exec qemu-system-aarch64 \
  -M virt \
  -cpu cortex-a57 \
  -smp 4 \
  -m 2048 \
  -kernel "${OUT}/Image" \
  -drive "file=${OUT}/rootfs.ext2,if=none,format=raw,id=hd0" \
  -device virtio-blk-pci,drive=hd0 \
  -device virtio-gpu-pci \
  -display cocoa \
  -device virtio-keyboard-pci \
  -device virtio-mouse-pci \
  -netdev user,id=net0 \
  -device virtio-net-pci,netdev=net0 \
  -serial mon:stdio \
  -append "root=/dev/vda console=ttyAMA0 rw"
