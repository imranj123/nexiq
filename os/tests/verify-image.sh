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

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
docker run --rm -i -v "${REPO_ROOT}/os/security:/security:ro" -v "${VOLUME}:/work:ro" "$IMAGE_TAG" bash -s -- "$BOARD" <<'INNER'
set -uo pipefail
IMG=/work/buildroot/output/images
BOARD=$1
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
# Audit the actual squashfs, not the reused Buildroot target directory.
if [ -f "$IMG/rootfs.squashfs" ] && unsquashfs -cat "$IMG/rootfs.squashfs" usr/lib/os-release 2>/dev/null | grep -q '^VARIANT_ID=release$'; then
 audit_root=$(mktemp -d)
 ubcfg=$(find /work/buildroot/output/build -path '*/uboot-*/.config' -print -quit)
 if [ -n "$ubcfg" ] && unsquashfs -no-progress -d "$audit_root/root" "$IMG/rootfs.squashfs" >/dev/null 2>&1 && python3 /security/audit-release.py "$audit_root/root" --uboot-config "$ubcfg"; then
  pass "built release passes lockdown audit"
 else fail "built release lockdown audit failed"; fi
 rm -rf "$audit_root"
fi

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
  if [[ "$BOARD" == rpi3_64* ]]; then
    grep -qxF '::/bcm2710-rpi-3-b-plus.dtb' <<<"$listing" \
      && pass "boot partition has the Pi 3 B+ device tree" || fail "Pi 3 B+ device tree missing"
  fi
  if [[ "$BOARD" == *_os1 ]]; then
    if envtxt=$(mtype -i "$IMG/boot.vfat" ::/nexiq-env.txt 2>/dev/null) &&
       ! grep -q 'video=HDMI' <<<"$envtxt"; then
      pass "OS 1 boot configuration leaves HDMI resolution automatic"
    else
      fail "OS 1 boot configuration missing or pins an HDMI resolution"
    fi
  fi
  if [ "$BOARD" = rpi3_64_os1 ]; then
    grep -Fxq 'nexiq_firmware_hdmi=1' <<<"$envtxt" \
      && pass "Pi 3 preserves firmware-detected HDMI modes" || fail "Pi 3 firmware HDMI handoff missing"
  fi
  # What boot.cmd boots when every slot is out of attempts.
  for f in recovery/Image recovery/initramfs.cpio.gz; do
    grep -qxF "::/$f" <<<"$listing" && pass "boot partition has $f" || fail "boot partition missing $f (no recovery)"
  done
  if mcopy -n -i "$IMG/boot.vfat" ::/recovery/initramfs.cpio.gz /tmp/nexiq-recovery.cpio.gz 2>/dev/null; then
    rl=$(gzip -dc /tmp/nexiq-recovery.cpio.gz | cpio -it 2>/dev/null)
    for f in init dev/console usr/bin/nexiqd usr/bin/rauc etc/rauc/keyring.pem etc/fw_env.config; do
      grep -qxF "$f" <<<"$rl" && pass "recovery initramfs has /$f" || fail "recovery initramfs missing /$f"
    done
    if [ "$(unsquashfs -cat "$IMG/rootfs.squashfs" usr/lib/nexiq/developer.enabled 2>/dev/null)" = 1 ]; then
      grep -qxF 'usr/lib/nexiq/developer.enabled' <<<"$rl" \
        && pass "recovery retains the password-gated developer policy" \
        || fail "developer policy missing from recovery initramfs"
    fi
    cmp -s <(gzip -dc /tmp/nexiq-recovery.cpio.gz | cpio -i --to-stdout etc/rauc/keyring.pem 2>/dev/null) \
      <(unsquashfs -cat "$IMG/rootfs.squashfs" etc/rauc/keyring.pem 2>/dev/null) \
      && pass "recovery trusts the same keyring as the slots" || fail "recovery keyring differs from the rootfs keyring"
    if [[ "$BOARD" == *_os1 ]]; then
      for f in usr/bin/nexiq-shell usr/share/nexiq-shell/fonts/Inter-Regular.otf usr/share/nexiq-shell/brand/mark.png; do
        grep -qxF "$f" <<<"$rl" && pass "graphical recovery has /$f" || fail "graphical recovery missing /$f"
      done
      grep -Fxq 'usr/lib/gbm/dri_gbm.so' <<<"$rl" \
        && pass "graphical recovery has the Mesa GBM backend" \
        || fail "graphical recovery missing the Mesa GBM backend"
      if [[ "$BOARD" == rpi3_64_os1 ]]; then
        grep -Eq '/i2c-bcm2835\.ko(\.(xz|gz|zst))?$' <<<"$rl" \
          && pass "Pi 3 recovery has the HDMI DDC bus driver" || fail "Pi 3 recovery missing the HDMI DDC bus driver"
        grep -Eq '/snd-soc-hdmi-codec\.ko(\.(xz|gz|zst))?$' <<<"$rl" \
          && pass "Pi 3 recovery has the VC4 HDMI codec driver" || fail "Pi 3 recovery missing the VC4 HDMI codec driver"
      fi
      reset_init=$(gzip -dc /tmp/nexiq-recovery.cpio.gz | cpio -i --to-stdout init 2>/dev/null)
      grep -Fq 'nexiq.factory_reset=1' <<<"$reset_init" &&
        grep -Fq 'ERASE NEXIQ DATA' <<<"$reset_init" &&
        grep -Fq 'nexiqd recovery-install' <<<"$reset_init" \
        && pass "recovery image has local reset confirmation and the shared installer" \
        || fail "recovery image lacks local reset confirmation or the shared installer"
      boot_script=$(mtype -i "$IMG/boot.vfat" ::/boot.scr 2>/dev/null | strings)
      grep -Fq 'nexiq.factory_reset=1' <<<"$boot_script" \
        && pass "FAT boot script forwards the factory-reset intent to recovery" \
        || fail "FAT boot script is stale — run host-uboot-tools-rebuild and rebuild the image"
      grep -Fq 'nexiq.recovery_reason=' <<<"$boot_script" \
        && pass "FAT boot script distinguishes requested recovery from failed slots" \
        || fail "FAT boot script lacks the recovery reason"
    fi
    rm -f /tmp/nexiq-recovery.cpio.gz
  fi
fi

echo
echo "=== boot script is CURRENT (not a stale host-uboot-tools artefact) ==="
if [ -f "$IMG/boot.scr" ]; then
  boot_tokens=$(strings "$IMG/boot.scr")
  for tok in "fdt get value nexiq_fw_args /chosen bootargs" nexiq_fw_video sqfsload BOOT_ORDER BOOT_A_LEFT setexpr saveenv "env default -k -a" rauc.slot "env import" nexiq-env recovery/Image recovery/initramfs.cpio.gz; do
    grep -Fq -- "$tok" <<<"$boot_tokens" \
      && pass "boot.scr contains '$tok'" \
      || fail "boot.scr missing '$tok' — run host-uboot-tools-rebuild"
  done
fi

echo
echo "=== inside the squashfs ==="
if [ -f "$IMG/rootfs.squashfs" ]; then
  L=$(unsquashfs -l "$IMG/rootfs.squashfs" 2>/dev/null)
  check() { grep -qE "squashfs-root/$1\$" <<<"$L" && pass "rootfs has /$1" || fail "rootfs missing /$1"; }
  if [[ "$BOARD" == *_os1 ]]; then
    check 'usr/lib/systemd/system/nexiq-factory-reset.service'
    check 'usr/lib/systemd/system/multi-user.target.wants/nexiq-factory-reset.path.*'
  fi
  if grep -qF 'squashfs-root/usr/lib/nexiq/developer.enabled' <<<"$L"; then
    check "usr/bin/nexiq-dev"
    check "etc/profile.d/nexiq-developer.sh"
    developer=$(unsquashfs -cat "$IMG/rootfs.squashfs" usr/bin/nexiq-dev)
    grep -Fq 'exec /usr/bin/nexiqd system recovery' <<<"$developer" \
      && pass "developer recovery uses the signed installer" || fail "developer recovery command missing"
    shadow=$(unsquashfs -cat "$IMG/rootfs.squashfs" etc/shadow 2>/dev/null)
    grep -qE '^root:\$6\$[^:]+:' <<<"$shadow" \
      && pass "developer root login has a salted password hash" || fail "developer root login is unprotected"
    for unit in nexiq-shell nexiqd; do
      gate=$(unsquashfs -cat "$IMG/rootfs.squashfs" "etc/systemd/system/$unit.service.d/developer.conf" 2>/dev/null)
      grep -Fxq 'ConditionPathExists=/run/nexiq-developer/active' <<<"$gate" \
        && pass "$unit waits for developer sign-in" || fail "$unit developer gate missing"
    done
    if grep -qF 'squashfs-root/etc/systemd/system/nexiq-shell.service.d/preview.conf' <<<"$L"; then
      fail "LAN preview enabled on a restricted developer image"
    else
      pass "restricted developer image disables LAN preview"
    fi
  fi
  # Kernel must be INSIDE the slot: this is what sqfsload loads.
  check "boot/Image"
  check "usr/bin/nexiqd"
  check "usr/bin/nmcli"
  check "usr/lib/systemd/system/nexiqd.service"
  check "usr/lib/systemd/system/multi-user.target.wants/nexiqd.service"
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
  case "$BOARD" in
    *_os1)
      check "usr/bin/nexiq-shell"
      check "usr/bin/nexiq-content"
      check "usr/lib/systemd/system/nexiq-shell.service"
      check "usr/lib/systemd/system/sysinit.target.wants/nexiq-shell.service"
      check "usr/lib/nexiq/shell-policy.env"
      shell_unit=$(unsquashfs -cat "$IMG/rootfs.squashfs" usr/lib/systemd/system/nexiq-shell.service 2>/dev/null)
      grep -Fxq 'StartLimitIntervalSec=0' <<<"$shell_unit" \
        && grep -Fxq 'RestartSec=3' <<<"$shell_unit" \
        && pass "shell keeps retrying late HDMI with a delay" || fail "late HDMI retry policy missing"

      if grep -qE 'squashfs-root/usr/bin/flutter-pi$' <<<"$L"; then
        fail "legacy Flutter player in OS 1"
      fi
      users=$(unsquashfs -cat "$IMG/rootfs.squashfs" etc/passwd 2>/dev/null)
      grep -qE '^nexiq-content:[^:]*:[1-9][0-9]*:' <<<"$users" \
        && pass "content renderer has its own non-root uid" || fail "missing non-root content renderer uid"
      policy=$(unsquashfs -cat "$IMG/rootfs.squashfs" usr/lib/nexiq/shell-policy.env 2>/dev/null)
      grep -Fxq 'NEXIQ_MANAGEMENT_DIR=/run/nexiq' <<<"$policy" \
        && pass "OS 1 enforces private daemon management" || fail "private daemon management not enabled"
      if [[ "$BOARD" == rpi3_64_os1 || "$BOARD" == rpizero2w_64_os1 ]]; then
        grep -Fxq 'NEXIQ_FLAT_BACKDROP=1' <<<"$policy" \
          && pass "small-board shell avoids live framebuffer copies" || fail "small-board graphics policy missing"
      fi
      if [ "$BOARD" = rpi3_64_os1 ]; then
        vc4=$(sed -n 's|^squashfs-root/\(.*\/vc4\.ko\.xz\)$|\1|p' <<<"$L")
        if [ -n "$vc4" ] && module_strings=$(unsquashfs -cat "$IMG/rootfs.squashfs" "$vc4" | xz -dc | strings) &&
           grep -Fxq 'raspberrypi,3-model-b-plus' <<<"$module_strings"; then
          pass "Pi 3 B+ VC4 module includes the EDID detection fallback"
        else
          fail "Pi 3 B+ VC4 module lacks the EDID detection fallback"
        fi
      fi
      config=$(unsquashfs -cat "$IMG/rootfs.squashfs" etc/rauc/system.conf 2>/dev/null)
      grep -Fxq "compatible=nexiq-signage-${BOARD}" <<<"$config" \
        && pass "OS 1 has its own board update compatibility id" || fail "unexpected OS 1 update compatibility id"
      ;;
    *_bootonly) ;;
    *)
      check "usr/bin/flutter-pi"
      check "usr/share/flutter/nexiq_player/release/lib/libapp.so"
      check "usr/lib/systemd/system/nexiq-player.service"
      check "usr/lib/systemd/system/multi-user.target.wants/nexiq-player.service"
      grep -qE "squashfs-root/usr/share/flutter/nexiq_player/release/data/flutter_assets" <<<"$L" \
        && pass "player flutter_assets present" || fail "player flutter_assets missing"
      ;;
  esac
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
