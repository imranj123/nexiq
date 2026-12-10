#!/usr/bin/env bash
# The recovery initramfs (board/nexiq/common/recovery): boot.cmd boots it with
# its own kernel when every slot is out of attempts. mk-recovery.py is run
# against a fake target tree made of host binaries, and the archive it writes
# is read back.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

R=os/buildroot/board/nexiq/common/recovery
PI=os/buildroot/board/nexiq/common/post-image.sh
assert_file "$R/mk-recovery.py"
assert_file "$R/files.txt"
assert_file "$R/init"
[ -x "$R/init" ] && pass 'init is executable' || fail 'init is not executable'
assert_grep "$PI" 'recovery/mk-recovery\.py'                'post-image builds the initramfs'
assert_grep "$PI" 'recovery/Image'                          'post-image puts a recovery kernel in the boot region'
assert_grep "$PI" 'FILES\+=\( "recovery" \)'                'the recovery directory is on the boot FAT'
assert_grep os/buildroot/board/nexiq/common/boot.cmd 'recovery/initramfs\.cpio\.gz' 'boot.cmd loads what post-image writes'
assert_grep os/buildroot/board/nexiq/common/boot.cmd '\$\{nexiq_quiet\} rauc\.external' 'recovery boots with quiet kernel arguments'
assert_grep os/tests/verify-image.sh 'recovery initramfs has'  'built images are checked for a working recovery'

# What recovery does (init): its data, its network, the cloud, a USB bundle.
I="$R/init"
assert_grep "$I" '^data_device=/dev/mmcblk0p4$' 'legacy recovery retains the original DATA device'
assert_grep "$I" 'mount -t ext4 .*"\$data_device" /data'   'mounts DATA (identity, Wi-Fi, update state)'
assert_grep "$I" 'clock-epoch'                           'starts the clock at the build (no RTC)'
assert_grep "$I" 'nexiqd recovery'                       'stays on the cloud as this unit'
assert_grep "$I" 'nexiqd recovery-install'               'USB uses the same signed installer as cloud recovery'
assert_grep "$I" 'exec </dev/console >>/run/nexiq/recovery-init.log 2>&1' 'service diagnostics stay off the HDMI console'
assert_grep "$I" 'screen "Ready to restore software"'   'idle recovery shows a dedicated status screen'
assert_grep "$I" 'nexiq-shell --backend drm --recovery-status /run/nexiq' 'recovery owns the display without a normal OS slot'
assert_grep "$I" 'rm -f /run/nexiq/recovery-graphics' 'a failed renderer allows the text fallback to return'
assert_grep "$I" "recreate_data 'ERASE NEXIQ DATA'" 'a confirmed graphical action uses the same guarded erase helper'
assert_grep "$I" "printf 'recreating 0" 'recreation publishes progress to the live graphical shell'
assert_grep "$I" "printf 'recreate-failed 0" 'recreation publishes a recoverable error'
assert_grep "$I" 'exec 9>/run/nexiq/recovery-install.lock' 'normal restart uses the same exclusion lock as signed repair'
assert_grep "$R/files.txt" 'optional: usr/bin/nexiq-shell' 'OS 1 includes its display shell in the recovery image'
assert_grep "$R/files.txt" '^modules: vc4 v3d' 'recovery can bring up DRM without systemd'
assert_grep "$R/files.txt" '^modules: vc4 v3d i2c-bcm2835 i2c-brcmstb$' 'recovery includes the HDMI DDC bus drivers'
assert_grep "$R/files.txt" '^modules: snd-soc-hdmi-codec$' 'recovery includes the HDMI codec platform driver'
assert_grep "$I" '/run/nexiq/modprobe i2c-bcm2835' 'recovery loads the Pi 3 HDMI DDC adapter before DRM'
assert_grep "$I" '/run/nexiq/modprobe snd-soc-hdmi-codec' 'recovery loads the HDMI codec without udev'
assert_grep daemon/cmd/nexiqd/main.go 'WriteFileAtomic\(filepath.Join\(recoveryRunDir, "recovery-status"\)' 'both signed installers publish complete progress records'
assert_grep "$I" 'ln -sf /usr/bin/kmod /run/nexiq/modprobe' 'recovery invokes the module loader by its applet name'
assert_grep "$I" '/data/nexiq/ota/recovery/\*\.raucb'      'or one left for it on DATA'
assert_grep "$I" 'grep -qxF "\$key" "\$refused"'           'and does not retry a refused bundle every few seconds'
assert_grep "$I" 'NetworkManager --no-daemon' 'saved profiles are parsed by NetworkManager'
assert_grep "$I" 'VARIANT_ID=development'                'a shell only on development images'
assert_grep "$I" 'if \[ ! -f /usr/lib/nexiq/developer.enabled \]' 'password-gated images do not expose a root recovery shell'
assert_grep "$R/files.txt" 'optional: usr/lib/nexiq/developer.enabled' 'recovery knows which development images require a password'
assert_grep "$I" 'nexiq.recovery_reason=manual' 'requested recovery does not report a slot failure'
assert_grep "$I" '/sys/class/tty/console/active'             'speaks on every console (screen and serial)'
assert_grep "$I" 'identity.key' 'does not silently mint a recovery identity'
assert_grep "$I" '"\$result" -eq 75' 'USB retries a package when the shared installer is busy'
assert_grep daemon/internal/recovery/updater.go 'syscall\.Flock' 'USB and cloud installers share a process lock'
assert_grep daemon/internal/recovery/updater.go 'BOOT_A_LEFT 3' 'verified repair restores trial counters'
assert_grep "$I" "^[[:space:]]*'ERASE NEXIQ DATA'\\)" 'factory reset requires the typed phrase before erasing'
assert_grep "$I" 'recovery-recreate-data.sh "\$consent" factory-reset' 'factory reset discards saved network profiles'
assert_grep "$I" 'NEXIQ_FACTORY_RESET 0.*NEXIQ_RECOVERY 0' 'cancel or successful reset clears both boot flags together'
# The slot links rauc needs, made from system.conf the way init does it.
lt="$(mktemp -d)"
# Exercise the request handler without touching DATA.
for graphics in 0 1; do
  for confirmed in 0 1; do
    rm -f "$lt/recovery-graphics" "$lt/recovery-recreate-confirmed" "$lt/consent"
    [ "$graphics" -eq 0 ] || touch "$lt/recovery-graphics"
    [ "$confirmed" -eq 0 ] || touch "$lt/recovery-recreate-confirmed"
    {
      printf 'recreate_data() { printf "%%s" "$1" > "%s/consent"; }\n' "$lt"
      sed -n '/^\s*if \[ -f \/run\/nexiq\/recovery-recreate-confirmed \]; then/,/^\s*fi$/p' "$I" |
        sed "s|/run/nexiq/|$lt/|g"
    } | sh
    if [ "$graphics$confirmed" = 11 ]; then
      [ "$(cat "$lt/consent")" = 'ERASE NEXIQ DATA' ] && [ ! -e "$lt/recovery-recreate-confirmed" ] &&
        pass 'confirmed graphical recreation runs once with explicit consent' || fail 'confirmed request was not consumed'
    else
      [ ! -e "$lt/consent" ] && pass "recreation did not start with graphics=$graphics confirmed=$confirmed" ||
        fail 'unexpected graphical erase request'
    fi
  done
done
# Simulate the partition appearing after two polls and staying absent.
for ready_after in 2 11; do
  polls=$(
    {
      printf 'data_device=/dev/mmcblk0p4\npolls=0\nsleep() { polls=$((polls + 1)); }\n'
      sed -n '/^# The SD controller/,/^done$/p' "$I" |
        sed 's/\[ -b "\$data_device" \]/[ "$polls" -ge '"$ready_after"' ]/'
      printf 'echo "$polls"\n'
    } | sh
  )
  expected=$((ready_after < 10 ? ready_after : 10))
  [ "$polls" = "$expected" ] && pass "bounds the SD wait when the partition appears after $ready_after polls" ||
    fail "SD wait polled $polls times, expected $expected"
done
# Exercise the real launch sequence with and without a usable identity.
for identity_status in 0 1; do
  rm -f "$lt/recovery-usb-only" "$lt/ui-started"
  if {
    printf 'has_identity() { return %s; }\n' "$identity_status"
    printf 'start_recovery_ui() { : > "%s/ui-started"; }\n' "$lt"
    sed -n '/^# USB repair and its interface/,/^start_recovery_ui$/p' "$I" |
      sed "s|/run/nexiq/|$lt/|g"
  } | sh && [ -f "$lt/ui-started" ]; then
    pass "launches the GUI with identity check status $identity_status"
  else
    fail "GUI launch was skipped with identity check status $identity_status"
  fi
  if [ "$identity_status" -eq 0 ]; then
    [ ! -e "$lt/recovery-usb-only" ] && pass 'identity keeps cloud repair available' || fail 'cloud repair was disabled with identity'
  else
    [ -f "$lt/recovery-usb-only" ] && pass 'missing identity uses signed USB repair' || fail 'missing identity did not select USB-only mode'
  fi
done
printf '[slot.rootfs.0]\ndevice=/dev/disk/by-partuuid/0e5f1c2a-02\n[slot.rootfs.1]\ndevice=/dev/disk/by-partuuid/0e5f1c2a-03\n' >"$lt/system.conf"
mkdir -p "$lt/by"
sed -n '/^for id in /,/^done/p' "$I" |
  sed -e "s|/etc/rauc/system.conf|$lt/system.conf|" -e "s|mkdir -p /dev/disk/by-partuuid|mkdir -p $lt/by|" \
      -e "s|\"/dev/disk/by-partuuid/\\\$id\"|\"$lt/by/\\\$id\"|" | sh
[ "$(readlink "$lt/by/0e5f1c2a-02")" = ../../mmcblk0p2 ] && [ "$(readlink "$lt/by/0e5f1c2a-03")" = ../../mmcblk0p3 ] &&
  pass 'makes the by-partuuid links rauc resolves the slots through (no udev)' || fail 'by-partuuid links wrong or missing'
rm -rf "$lt"
for f in usr/bin/rauc usr/bin/fw_setenv etc/fw_env.config etc/rauc/system.conf etc/rauc/keyring.pem \
         usr/lib/nexiq/rauc-post-install usr/lib/nexiq/recovery-recreate-data.sh usr/sbin/mkfs.ext4 usr/bin/nexiqd usr/bin/wpa_supplicant etc/ssl/certs/ca-certificates.crt; do
  assert_grep "$R/files.txt" "^${f//./\\.}$" "carries ${f}"
done

# --- a fake target, assembled for real -------------------------------------------
if ! command -v python3 >/dev/null || ! command -v readelf >/dev/null; then
  printf 'skip: assembling (needs python3 and readelf)\n'; finish
fi
w="$(mktemp -d)"
trap 'rm -rf "$w"' EXIT
T="$w/target"
mkdir -p "$T/usr/sbin" "$T/usr/bin" "$T/usr/lib" "$T/etc/rauc" "$T/etc/ssl/certs" "$T/usr/lib/nexiq" \
  "$T/usr/share/udhcpc" "$T/usr/lib/firmware/brcm" \
  "$T/usr/lib/modules/6.12.0/kernel/drivers/net/wireless/broadcom" "$T/usr/lib/modules/6.12.0/kernel/net/wireless"
ln -s usr/bin "$T/bin"; ln -s usr/bin "$T/sbin"; ln -s usr/lib "$T/lib"
# Every executable is a host ELF, so readelf finds real NEEDED entries.
host_elf=$(type -P true)
cp "$host_elf" "$T/usr/sbin/mkfs.ext4"
for b in busybox nexiqd rauc fw_printenv fw_setenv wpa_supplicant kmod; do cp "$host_elf" "$T/usr/bin/$b"; done
for f in etc/fw_env.config etc/rauc/system.conf etc/rauc/keyring.pem usr/lib/nexiq/rauc-post-install \
         usr/lib/nexiq/recovery-recreate-data.sh usr/share/udhcpc/default.script usr/lib/nexiq/channel.env usr/lib/os-release usr/lib/clock-epoch \
         etc/ssl/certs/ca-certificates.crt usr/lib/firmware/brcm/brcmfmac43455-sdio.bin; do
  echo x > "$T/$f"
done
# The libraries and interpreter the host binary needs, stood in by empty files.
while read -r lib; do
  : > "$T/usr/lib/$lib"
done < <(readelf -d "$host_elf" | sed -n 's/.*(NEEDED).*\[\(.*\)\]/\1/p')
interp=$(readelf -l "$host_elf" | sed -n 's/.*Requesting program interpreter: \(.*\)\]/\1/p')
case "$interp" in /lib64/*) ln -s usr/lib "$T/lib64" ;; esac
[ -n "$interp" ] && : > "$T/usr/lib/$(basename "$interp")"
M="$T/usr/lib/modules/6.12.0"
: > "$M/kernel/drivers/net/wireless/broadcom/brcmfmac.ko"
: > "$M/kernel/net/wireless/cfg80211.ko"
printf 'kernel/drivers/net/wireless/broadcom/brcmfmac.ko: kernel/net/wireless/cfg80211.ko\nkernel/net/wireless/cfg80211.ko:\n' > "$M/modules.dep"

out="$w/initramfs.cpio.gz"
mkdir "$w/accounts"
printf 'dbus:x:101:101:D-Bus:/var/run/dbus:/bin/false\n' >"$w/accounts/passwd"
printf 'dbus:x:101:\n' >"$w/accounts/group"
if python3 "$R/mk-recovery.py" "$T" "$out" --accounts "$w/accounts" >"$w/log" 2>&1; then
  pass 'mk-recovery assembles an initramfs from the target'
else
  fail "mk-recovery failed: $(cat "$w/log")"; finish
fi
# List the newc archive: path type mode uid:gid [rdev|link target].
list=$(python3 - "$out" <<'PY'
import gzip, stat, sys
d = gzip.open(sys.argv[1]).read()
i = 0
while True:
    h = d[i:i + 110]
    f = [int(h[6 + 8 * k:14 + 8 * k], 16) for k in range(13)]
    mode, uid, gid, size, rmaj, rmin, nsz = f[1], f[2], f[3], f[6], f[9], f[10], f[11]
    name = d[i + 110:i + 110 + nsz - 1].decode()
    i += 110 + nsz; i += (4 - i % 4) % 4
    data = d[i:i + size]; i += size; i += (4 - i % 4) % 4
    if name == "TRAILER!!!":
        break
    kind = "d" if stat.S_ISDIR(mode) else "l" if stat.S_ISLNK(mode) else "c" if stat.S_ISCHR(mode) else "f"
    extra = data.decode() if kind == "l" else f"{rmaj},{rmin}" if kind == "c" else ""
    if name in ("etc/passwd", "etc/group"):
        extra = data.decode().strip()
    print(name, kind, oct(stat.S_IMODE(mode)), f"{uid}:{gid}", extra)
PY
)
has() { grep -qE "$1" <<<"$list" && pass "$2" || fail "$2 (no line matching $1)"; }
has '^init f 0o755 0:0'                         '/init, executable'
has '^dev/console c 0o600 0:0 5,1$'             '/dev/console exists before /init runs'
has '^usr/bin/sh l .* busybox$'                 'sh is busybox'
has '^usr/bin/udhcpc l .* busybox$'             'udhcpc is busybox'
has '^bin l .* usr/bin$'                        'merged /usr links kept'
has '^usr/bin/rauc f '                          'rauc'
has '^usr/bin/nexiqd f '                        'nexiqd'
has '^etc/rauc/keyring\.pem f '                 'the unit keyring'
has "^usr/lib/$(readelf -d "$host_elf" | sed -n 's/.*(NEEDED).*\[\(.*\)\]/\1/p' | head -1 | sed 's/\./\\./g') f " 'shared libraries the binaries need'
has '^usr/lib/modules/6\.12\.0/kernel/drivers/net/wireless/broadcom/brcmfmac\.ko f' 'the Wi-Fi module'
has '^usr/lib/modules/6\.12\.0/kernel/net/wireless/cfg80211\.ko f' 'and what it depends on (modules.dep)'
has '^usr/lib/modules/6\.12\.0/modules\.dep f'   'modules.dep for modprobe'
has '^etc/passwd f 0o644 0:0 dbus:x:101:101:'       'recovery includes the final system bus user'
has '^etc/group f 0o644 0:0 dbus:x:101:'            'recovery includes the final system bus group'
has '^usr/lib/firmware/brcm/brcmfmac43455-sdio\.bin f' 'the Wi-Fi firmware'
has '^(data|proc|sys|run|tmp|mnt/usb) d '       'mount points'
if grep -vqE ' 0:0( |$)' <<<"$list"; then fail 'an entry is not owned by root'; else pass 'every entry is owned by root'; fi

# A missing required file stops the build rather than shipping a recovery without it.
rm "$T/usr/bin/rauc"
if python3 "$R/mk-recovery.py" "$T" "$w/x.cpio.gz" >"$w/log" 2>&1; then
  fail 'built a recovery without rauc'
else
  grep -q 'usr/bin/rauc' "$w/log" && pass 'a missing file fails the build, by name' || fail "failed for another reason: $(cat "$w/log")"
fi

finish
