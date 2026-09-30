#!/usr/bin/env bash
# Boot the built qemu_aarch64 image headless and require that it reaches
# multi-user.target with nexiqd started, within a time limit. CI runs this
# after every nightly and release build; it needs no display.
#
# Usage: os/qemu/boot-smoke.sh [timeout-seconds]      (default 600: TCG is slow)
set -euo pipefail

TIMEOUT="${1:-600}"
VOLUME="nexiq-br-qemu_aarch64"
OUT="$(mktemp -d)"
trap 'rm -rf "$OUT"' EXIT

command -v qemu-system-aarch64 >/dev/null || { echo "missing: qemu-system-aarch64" >&2; exit 2; }
docker run --rm -v "${VOLUME}:/work:ro" -v "${OUT}:/out" debian:bookworm-slim sh -euc '
  I=/work/buildroot/output/images
  cp "$I/Image" "$I/rootfs.ext2" /out/
  chmod a+rw /out/*
'

log="${OUT}/console.log"
qemu-system-aarch64 \
  -M virt -cpu cortex-a57 -smp 2 -m 1024 \
  -kernel "${OUT}/Image" \
  -drive "file=${OUT}/rootfs.ext2,if=none,format=raw,id=hd0,snapshot=on" \
  -device virtio-blk-pci,drive=hd0 \
  -netdev user,id=net0 -device virtio-net-pci,netdev=net0 \
  -device virtio-gpu-pci \
  -display none -monitor none -serial "file:${log}" \
  -append "root=/dev/vda console=ttyAMA0 rw" &
qemu=$!
trap 'kill "$qemu" 2>/dev/null || true; rm -rf "$OUT"' EXIT

# systemd prints unit status lines on the console; the device daemon is
# nexiqd.service ("NEXIQ device daemon").
ok=0
for _ in $(seq 1 "$TIMEOUT"); do
  if grep -q 'Reached target.*Multi-User System' "$log" 2>/dev/null &&
    grep -q 'Started.*NEXIQ device daemon' "$log" 2>/dev/null; then
    ok=1
    break
  fi
  kill -0 "$qemu" 2>/dev/null || break
  sleep 1
done

if [[ "$ok" == 1 ]]; then
  grep -E 'Reached target.*Multi-User|NEXIQ device daemon|Failed to start' "$log" || true
  # The player needs a real GPU and display (run-virt.sh, hardware); every
  # other unit must start.
  if grep 'Failed to start' "$log" | grep -vq 'signage player'; then
    echo "boot smoke: a unit failed to start" >&2
    exit 1
  fi
  echo "boot smoke passed"
  exit 0
fi
echo "boot smoke FAILED: no multi-user.target with nexiqd within ${TIMEOUT}s; console log:" >&2
tail -n 80 "$log" >&2 || true
exit 1
