#!/usr/bin/env bash
# [build-gated] Verify a built NEXIQ image — the assertions that need real output.
#
# Usage: os/tests/verify-image.sh [board]        (default rpi4_64)
#
# Runs inside the build container against the board's Buildroot volume, so it
# checks the ACTUAL artefacts: the FAT boot partition's contents, what is really
# inside the squashfs, the compiled boot script, and the partition table.
#
# Everything here is something the file-level suites cannot prove. In particular
# it catches a stale boot.scr: that file is produced by the host-uboot-tools
# install step, so editing boot.cmd and rebuilding does NOT regenerate it.
set -uo pipefail

BOARD="${1:-rpi4_64}"
VOLUME="nexiq-br-${BOARD}"
IMAGE_TAG=nexiq-os-build:bookworm

case "$(uname -s 2>/dev/null)" in
  MINGW*|MSYS*|CYGWIN*) export MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL="*" ;;
esac

docker volume inspect "$VOLUME" >/dev/null 2>&1 || {
  echo "no such volume: $VOLUME (build the board first)" >&2; exit 2; }

docker run --rm -i -v "${VOLUME}:/work:ro" "$IMAGE_TAG" bash -s <<'INNER'
set -uo pipefail
IMG=/work/buildroot/output/images
fails=0
pass() { printf 'ok: %s\n' "$1"; }
fail() { printf 'FAIL: %s\n' "$1" >&2; fails=$((fails+1)); }
have() { [ -f "$1" ] && pass "${1#"$IMG"/} exists" || fail "${1#"$IMG"/} missing"; }

echo "=== artefacts ==="
for f in sdcard.img boot.vfat rootfs.squashfs boot.scr splash.bmp Image recovery/Image recovery/initramfs.cpio.gz; do have "$IMG/$f"; done

echo
echo "=== sizes (image budget is 250 MB for the rootfs) ==="
if [ -f "$IMG/rootfs.squashfs" ]; then
  sz=$(stat -c%s "$IMG/rootfs.squashfs")
  mb=$((sz / 1024 / 1024))
  echo "rootfs.squashfs = ${mb} MB"
  [ "$mb" -le 250 ] && pass "rootfs within the 250 MB budget" || fail "rootfs ${mb} MB exceeds the 250 MB budget"
fi
[ -f "$IMG/sdcard.img" ] && echo "sdcard.img = $(( $(stat -c%s "$IMG/sdcard.img") / 1024 / 1024 )) MB"

echo
echo "=== boot partition contents ==="
if [ -f "$IMG/boot.vfat" ]; then
  # -b prints real (long) names; the default listing shows 8.3 names such as
  # "boot     scr", which never match "boot.scr".
  listing=$(mdir -b -/ -i "$IMG/boot.vfat" ::/ 2>/dev/null)
  printf '%s\n' "$listing" | head -30
  # Here-strings, not printf | grep -q: under pipefail, grep -q exiting on its
  # first match SIGPIPEs printf and the pipeline reports a false failure.
  for f in config.txt u-boot.bin boot.scr splash.bmp nexiq-env.txt; do
    grep -qiF "::/$f" <<<"$listing" && pass "boot partition has $f" || fail "boot partition missing $f"
  done
  # What boot.cmd boots when every slot is out of attempts.
  for f in recovery/Image recovery/initramfs.cpio.gz; do
    grep -qxF "::/$f" <<<"$listing" && pass "boot partition has $f" || fail "boot partition missing $f (no recovery)"
  done
  if mcopy -n -i "$IMG/boot.vfat" ::/recovery/initramfs.cpio.gz /tmp/nexiq-recovery.cpio.gz 2>/dev/null; then
    rl=$(gzip -dc /tmp/nexiq-recovery.cpio.gz | cpio -it 2>/dev/null)
    for f in init dev/console usr/bin/nexiqd usr/bin/rauc etc/rauc/keyring.pem etc/fw_env.config; do
      grep -qxF "$f" <<<"$rl" && pass "recovery initramfs has /$f" || fail "recovery initramfs missing /$f"
    done
    cmp -s <(gzip -dc /tmp/nexiq-recovery.cpio.gz | cpio -i --to-stdout etc/rauc/keyring.pem 2>/dev/null) \
      <(unsquashfs -cat "$IMG/rootfs.squashfs" etc/rauc/keyring.pem 2>/dev/null) \
      && pass "recovery trusts the same keyring as the slots" || fail "recovery keyring differs from the rootfs keyring"
    rm -f /tmp/nexiq-recovery.cpio.gz
  fi
fi

echo
echo "=== boot script is CURRENT (not a stale host-uboot-tools artefact) ==="
if [ -f "$IMG/boot.scr" ]; then
  for tok in sqfsload BOOT_ORDER BOOT_A_LEFT setexpr saveenv "env default -k -a" rauc.slot "env import" nexiq-env recovery/Image recovery/initramfs.cpio.gz; do
    strings "$IMG/boot.scr" | grep -q -- "$tok" \
      && pass "boot.scr contains '$tok'" \
      || fail "boot.scr missing '$tok' — run host-uboot-tools-rebuild"
  done
fi

echo
echo "=== inside the squashfs ==="
if [ -f "$IMG/rootfs.squashfs" ]; then
  L=$(unsquashfs -l "$IMG/rootfs.squashfs" 2>/dev/null)
  check() { grep -qE "squashfs-root/$1\$" <<<"$L" && pass "rootfs has /$1" || fail "rootfs missing /$1"; }
  # Kernel must be INSIDE the slot: this is what sqfsload loads.
  check "boot/Image"
  check "usr/bin/nexiqd"
  check "usr/bin/flutter-pi"
  check "usr/bin/nmcli"
  check "usr/share/flutter/nexiq_player/release/lib/libapp.so"
  check "usr/lib/systemd/system/nexiqd.service"
  check "usr/lib/systemd/system/nexiq-player.service"
  check "usr/lib/systemd/system/multi-user.target.wants/nexiqd.service"
  check "usr/lib/systemd/system/multi-user.target.wants/nexiq-player.service"
  check "usr/lib/systemd/system/multi-user.target.wants/NetworkManager.service"
  check "etc/fstab"
  check "etc/NetworkManager/conf.d/10-nexiq.conf"
  check "etc/systemd/journald.conf.d/10-nexiq.conf"
  check "usr/lib/tmpfiles.d/nexiq-journal.conf"
  check "usr/lib/tmpfiles.d/nexiq-data.conf"
  check "usr/share/polkit-1/rules.d/50-nexiq-networkmanager.rules"
  check "usr/bin/pkcheck"
  check "usr/lib/systemd/system/nexiq-journal-link.service"
  check "etc/systemd/system/systemd-journal-flush.service.wants/nexiq-journal-link.service"
  # x-systemd.makefs in fstab formats the empty DATA partition with this.
  check "usr/bin/mkfs.ext4"
  check "usr/bin/resize2fs"
  check "usr/bin/partx"
  check "usr/bin/fw_printenv"
  check "usr/bin/fw_setenv"
  check "etc/fw_env.config"
  check "usr/lib/nexiq/prepare-data.sh"
  # A/B updates (os/rauc/README.md).
  check "usr/bin/rauc"
  check "etc/rauc/system.conf"
  check "etc/rauc/keyring.pem"
  check "usr/lib/nexiq/rauc-post-install"
  check "usr/lib/clock-epoch"
  # The health gate and the hardware watchdog.
  check "usr/lib/systemd/system/sysinit.target.wants/nexiq-ota-boot.service"
  check "usr/lib/systemd/system/multi-user.target.wants/nexiq-confirm.path"
  check "usr/lib/systemd/system/timers.target.wants/nexiq-trial-deadline.timer"
  check "etc/systemd/system.conf.d/10-nexiq-watchdog.conf"
  # post-fakeroot.sh strips pkexec's setuid bit.
  LL=$(unsquashfs -ll "$IMG/rootfs.squashfs" 2>/dev/null)
  if grep -E ' squashfs-root/usr/bin/pkexec$' <<<"$LL" | grep -q '^-..s'; then
    fail "pkexec is still setuid"
  else
    pass "no setuid pkexec"
  fi
  grep -qE "squashfs-root/usr/share/flutter/nexiq_player/release/data/flutter_assets" <<<"$L" \
    && pass "player flutter_assets present" || fail "player flutter_assets missing"
fi

echo
echo "=== partition table ==="
if [ -f "$IMG/sdcard.img" ]; then
  tbl=$(sfdisk -l "$IMG/sdcard.img" 2>/dev/null)
  printf '%s\n' "$tbl"
  grep -qiE 'Disk identifier: 0x0e5f1c2a' <<<"$tbl" \
    && pass "MBR disk signature matches boot.cmd nexiq_partuuid_prefix" \
    || fail "MBR disk signature is not 0x0e5f1c2a (breaks root=PARTUUID)"
  n=$(printf '%s' "$tbl" | grep -cE '^\S+img[0-9]')
  [ "$n" -eq 4 ] && pass "4 partitions" || fail "expected 4 partitions, found $n"
  # ADR 0007: 4 MiB for the MBR and raw env, a 2 x 256 MiB boot region,
  # 1 GiB slots, then DATA (grown on first boot).
  starts=$(sfdisk -d "$IMG/sdcard.img" 2>/dev/null | sed -n 's/.*start= *\([0-9]*\).*/\1/p' | tr '\n' ' ')
  [ "$starts" = "8192 1056768 3153920 5251072 " ] \
    && pass "partitions start at 4M/516M/1540M/2564M" \
    || fail "partition starts are '$starts' (ADR 0007 layout)"
  # Nothing is written into the env area: U-Boot's first saveenv creates it.
  env=$(dd if="$IMG/sdcard.img" bs=1M skip=1 count=1 status=none | tr -d '\0' | wc -c)
  [ "$env" -eq 0 ] && pass "raw env area at 1 MiB starts empty" || fail "raw env area at 1 MiB holds $env non-zero bytes"
fi

echo
if [ "$fails" -gt 0 ]; then printf '%d assertion(s) failed\n' "$fails" >&2; exit 1; fi
printf 'image verification passed\n'
INNER
