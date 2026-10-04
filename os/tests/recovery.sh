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
assert_grep os/tests/verify-image.sh 'recovery initramfs has'  'built images are checked for a working recovery'

# What recovery does (init): its data, its network, the cloud, a USB bundle.
I="$R/init"
assert_grep "$I" 'mount -t ext4 .*/dev/mmcblk0p4 /data'   'mounts DATA (identity, Wi-Fi, update state)'
assert_grep "$I" 'clock-epoch'                           'starts the clock at the build (no RTC)'
assert_grep "$I" 'nexiqd recovery'                       'stays on the cloud as this unit'
assert_grep "$I" 'rauc install'                          'installs a signed bundle from a USB stick'
assert_grep "$I" '/data/nexiq/ota/recovery/\*\.raucb'      'or one left for it on DATA'
assert_grep "$I" 'grep -qxF "\$key" "\$refused"'           'and does not retry a refused bundle every few seconds'
assert_grep "$I" "grep -q '\\^mode=ap'"                  'does not join its own setup network'
assert_grep "$I" 'VARIANT_ID=development'                'a shell only on development images'
assert_grep "$I" '/sys/class/tty/console/active'             'speaks on every console (screen and serial)'
# The slot links rauc needs, made from system.conf the way init does it.
lt="$(mktemp -d)"
printf '[slot.rootfs.0]\ndevice=/dev/disk/by-partuuid/0e5f1c2a-02\n[slot.rootfs.1]\ndevice=/dev/disk/by-partuuid/0e5f1c2a-03\n' >"$lt/system.conf"
sed -n '/^mkdir -p \/dev\/disk\/by-partuuid/,/^done/p' "$I" |
  sed -e "s|/etc/rauc/system.conf|$lt/system.conf|" -e "s|mkdir -p /dev/disk/by-partuuid|mkdir -p $lt/by|" \
      -e "s|\"/dev/disk/by-partuuid/\\\$id\"|\"$lt/by/\\\$id\"|" | sh
[ "$(readlink "$lt/by/0e5f1c2a-02")" = ../../mmcblk0p2 ] && [ "$(readlink "$lt/by/0e5f1c2a-03")" = ../../mmcblk0p3 ] &&
  pass 'makes the by-partuuid links rauc resolves the slots through (no udev)' || fail 'by-partuuid links wrong or missing'
rm -rf "$lt"
for f in usr/bin/rauc usr/bin/fw_setenv etc/fw_env.config etc/rauc/system.conf etc/rauc/keyring.pem \
         usr/lib/nexiq/rauc-post-install usr/bin/nexiqd usr/bin/wpa_supplicant etc/ssl/certs/ca-certificates.crt; do
  assert_grep "$R/files.txt" "^${f//./\\.}$" "carries ${f}"
done

# --- a fake target, assembled for real -------------------------------------------
if ! command -v python3 >/dev/null || ! command -v readelf >/dev/null; then
  printf 'skip: assembling (needs python3 and readelf)\n'; finish
fi
w="$(mktemp -d)"
trap 'rm -rf "$w"' EXIT
T="$w/target"
mkdir -p "$T/usr/bin" "$T/usr/lib" "$T/etc/rauc" "$T/etc/ssl/certs" "$T/usr/lib/nexiq" \
  "$T/usr/share/udhcpc" "$T/usr/lib/firmware/brcm" \
  "$T/usr/lib/modules/6.12.0/kernel/drivers/net/wireless/broadcom" "$T/usr/lib/modules/6.12.0/kernel/net/wireless"
ln -s usr/bin "$T/bin"; ln -s usr/bin "$T/sbin"; ln -s usr/lib "$T/lib"
# Every executable is a host ELF, so readelf finds real NEEDED entries.
host_elf=$(type -P true)
for b in busybox nexiqd rauc fw_printenv fw_setenv wpa_supplicant kmod; do cp "$host_elf" "$T/usr/bin/$b"; done
for f in etc/fw_env.config etc/rauc/system.conf etc/rauc/keyring.pem usr/lib/nexiq/rauc-post-install \
         usr/share/udhcpc/default.script usr/lib/nexiq/channel.env usr/lib/os-release usr/lib/clock-epoch \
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
if python3 "$R/mk-recovery.py" "$T" "$out" >"$w/log" 2>&1; then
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
