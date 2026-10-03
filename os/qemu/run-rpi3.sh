#!/usr/bin/env bash
# Boot a built Raspberry Pi 3 image in QEMU (-M raspi3b).
#
# Usage: os/qemu/run-rpi3.sh [board-volume-suffix]    (default: rpi3_64_prebuilt)
#
# QEMU cannot run the Pi's VideoCore firmware (bootcode.bin/start.elf), so it
# plays the firmware's part itself: it loads u-boot.bin as the "kernel" and hands
# it a DTB, exactly as start.elf would. From there the real boot chain runs
# unchanged: U-Boot finds boot.scr on the FAT partition, sqfsloads /boot/Image
# out of the ROOT_A squashfs, and boots Linux with the root=PARTUUID it built.
#
# What QEMU does NOT emulate: config.txt, and the VC4/V3D GPU. There is no
# /dev/dri/card0 in QEMU, so nexiq-player (flutter-pi, which needs KMS + GLES)
# cannot render here — that part only proves itself on hardware. Everything up
# to it does run.
#
# config.txt's miniuart-bt overlay is applied here with fdtoverlay, as the
# firmware would. It swaps the serial aliases so the PL011 is serial0 and Linux's
# ttyAMA0, which makes the image's own console=ttyAMA0 and serial-getty@ttyAMA0
# work unchanged. vc4-kms-v3d is not applied: QEMU has no HVS/V3D to bind it to.
#
# U-Boot stays silent on serial: its PL011 driver only probes when GPIO14/15 are
# already muxed to ALT0, which on a Pi the firmware does and QEMU does not.
# (Unpatched U-Boot 2026.01 hangs here; see board/nexiq/common/uboot-patches.)
#
#   this terminal  PL011 / ttyAMA0: kernel console and login (root, no password)
#   window         the boot screen: U-Boot's splash, then nexiq-splash on fb0
#
# The display defaults to 1920x1080 (NEXIQ_QEMU_RES=WxH to change), scaled to
# fit the window. The kernel's framebuffer driver in QEMU (bcm2708_fb) is told
# the same size on the QEMU copy of the card, so the whole boot screen shows.
#
# NEXIQ_QEMU_VERBOSE=1 drops "quiet loglevel=0" so the kernel log shows — on
# this terminal, and on screen until nexiq-splash takes the display over.
# Quit with Ctrl-A X.
set -euo pipefail

VARIANT="${1:-rpi3_64_prebuilt}"
VOLUME="nexiq-br-${VARIANT}"
HERE="$(cd "$(dirname "$0")" && pwd)"
OUT="${NEXIQ_QEMU_DIR:-${HERE}/out/${VARIANT}}"
mkdir -p "$OUT"

for t in docker qemu-system-aarch64 qemu-img fdtoverlay; do
  command -v "$t" >/dev/null 2>&1 || { echo "missing: $t (brew install qemu dtc)" >&2; exit 1; }
done

echo "==> copying artefacts out of volume ${VOLUME}"
docker run --rm -v "${VOLUME}:/work:ro" -v "${OUT}:/out" debian:bookworm-slim sh -euc '
  I=/work/buildroot/output/images
  cp "$I/sdcard.img" "$I/u-boot.bin" "$I/bcm2710-rpi-3-b.dtb" /out/
  cp "$I/rpi-firmware/overlays/miniuart-bt.dtbo" /out/
'

fdtoverlay -i "${OUT}/bcm2710-rpi-3-b.dtb" -o "${OUT}/qemu.dtb" "${OUT}/miniuart-bt.dtbo"

# QEMU's SD model requires a power-of-two card size. Work on a copy so the built
# image stays pristine (the DATA partition and the raw U-Boot env at 1 MiB get written on boot).
cp "${OUT}/sdcard.img" "${OUT}/sd-qemu.img"
qemu-img resize -q -f raw "${OUT}/sd-qemu.img" 4G

RES="${NEXIQ_QEMU_RES:-1920x1080}"
RES_W="${RES%x*}"; RES_H="${RES#*x}"

# Overrides on the copy only. boot.cmd imports nexiq-env.txt after its
# defaults, so they win. The boot FAT (p1) starts at 4 MiB (genimage.cfg.in).
# The fb size rides on nexiq_console only because that is already on the kernel
# command line; it is meaningless on hardware, which uses vc4 KMS instead.
docker run --rm -v "${OUT}:/out" -e VERBOSE="${NEXIQ_QEMU_VERBOSE:-0}" \
  -e RES_W="$RES_W" -e RES_H="$RES_H" nexiq-os-build:bookworm sh -euc '
  mtype -i /out/sd-qemu.img@@4194304 ::/nexiq-env.txt > /tmp/env
  echo "nexiq_console=console=ttyAMA0,115200 console=tty1 bcm2708_fb.fbwidth=$RES_W bcm2708_fb.fbheight=$RES_H" >> /tmp/env
  if [ "$VERBOSE" = 1 ]; then echo "nexiq_quiet=loglevel=6" >> /tmp/env; fi
  mcopy -o -i /out/sd-qemu.img@@4194304 /tmp/env ::/nexiq-env.txt
' 2>&1 | grep -v "requested image's platform" || true

echo "==> booting (Ctrl-A X to quit)"
exec qemu-system-aarch64 \
  -M raspi3b \
  -kernel "${OUT}/u-boot.bin" \
  -dtb "${OUT}/qemu.dtb" \
  -drive "file=${OUT}/sd-qemu.img,if=sd,format=raw" \
  -serial mon:stdio \
  -serial null \
  -global bcm2835-fb.xres="$RES_W" -global bcm2835-fb.yres="$RES_H" \
  -usb -device usb-kbd \
  -device usb-net,netdev=net0 -netdev user,id=net0 \
  ${NEXIQ_QEMU_EXTRA:-}
