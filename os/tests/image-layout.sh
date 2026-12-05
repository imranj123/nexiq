#!/usr/bin/env bash
# Task 8: image assembly scripts are present and internally consistent.
# The [build-gated] assertions at the end need IMG=<path to sdcard.img>.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

PB=os/buildroot/board/nexiq/common/post-build.sh
PI=os/buildroot/board/nexiq/common/post-image.sh
G=os/buildroot/board/nexiq/common/genimage.cfg.in
FS=os/buildroot/board/nexiq/common/rootfs-overlay/etc/fstab

assert_file "$PB"
assert_file "$PI"
assert_file "$G"
assert_file "$FS"

# Partition layout (docs/adr/0007-appliance-partition-layout.md): four MBR
# primaries at fixed offsets. The offsets are a contract with U-Boot's env
# location, RAUC's boot-mbr-switch region and fw_env.config.
assert_grep "$G" 'partition-table-type = "mbr"'  'MBR partition table'
assert_grep "$G" '^		fill = true$'           'image covers every partition (a reflash starts clean)'
assert_grep "$G" 'rootfs\.squashfs'              'slot A is filled with the squashfs image'
assert_grep "$G" 'partition-type = 0x83'         'Linux partitions typed'
assert_grep "$G" 'partition-type = 0xC'          'boot partition is FAT32 LBA'
assert_grep "$G" '#BOOT_FILES#'                  'boot file list is substituted at build time'
if [ "$(grep -c '^	partition ' "$G")" -eq 4 ]; then
  pass 'exactly 4 partitions (MBR primary limit, no extended needed)'
else
  fail "expected 4 partitions in $G, found $(grep -c '^	partition ' "$G")"
fi
# name -> "offset size" as genimage.cfg.in declares them.
layout() {
  awk -v want="$1" '
    $1 == "partition" { name = $2; off = ""; size = "" }
    name == want && $1 == "offset" { off = $3 }
    name == want && $1 == "size"   { size = $3 }
    name == want && $1 == "}"      { print off, size; exit }' "$G"
}
check_layout() {
  local got; got="$(layout "$1")"
  if [ "$got" = "$2" ]; then pass "$1 at $2 (offset size)"; else fail "$1 is '$got', want '$2'"; fi
}
# The 4 MiB before p1 hold the MBR and the raw U-Boot env (1 MiB, 1.25 MiB).
check_layout boot   '4M 256M'
check_layout root-a '516M 1G'
check_layout root-b '1540M 1G'
check_layout data   '2564M 64M'
# The boot region is 2 x 256 MiB: p1 plus a free half up to ROOT_A at 516M.
assert_grep "$G" 'image boot\.vfat' 'boot image built'
if [ "$(awk '/^image boot.vfat/{f=1} f && /size =/{print $3; exit}' "$G")" = 256M ]; then
  pass 'boot.vfat fills one 256M half of the boot region'
else
  fail 'boot.vfat is not 256M (one half of the boot-mbr-switch region)'
fi

# The MBR signature is a contract with boot.cmd and fstab.
sig=$(grep -oE 'disk-signature = 0x[0-9a-fA-F]+' "$G" | grep -oE '[0-9a-fA-F]{8}$')
if [ "$(printf '%s' "$sig" | tr 'A-Z' 'a-z')" = "0e5f1c2a" ]; then
  pass 'MBR disk signature matches boot.cmd nexiq_partuuid_prefix'
else
  fail "MBR signature '$sig' does not match boot.cmd's 0e5f1c2a"
fi
assert_grep os/buildroot/board/nexiq/common/boot.cmd '0e5f1c2a' 'boot.cmd pins the same signature'
assert_grep "$FS" 'PARTUUID=0e5f1c2a-04 +/data' 'fstab mounts /data from p4 with the same signature'
# genimage leaves p4 small and without a filesystem; unformatted, the first
# boot stops in emergency mode (found booting the image in QEMU). Grown to the
# end of the card and formatted by our own unit, not x-systemd.makefs, whose
# forced discard stalled all card I/O for ~40 s.
OV=os/buildroot/board/nexiq/common/rootfs-overlay
PD=$OV/usr/lib/nexiq/prepare-data.sh
assert_file "$PD"
assert_absent "$OV/usr/lib/nexiq/format-data.sh"
assert_grep "$FS" '^PARTUUID=0e5f1c2a-04 .*x-systemd\.requires=nexiq-data-format\.service' 'DATA is grown and formatted on first boot'
assert_no_grep "$FS" '^[^#].*x-systemd\.makefs'          'not systemd-makefs (always discards)'
assert_grep "$OV/usr/lib/systemd/system/nexiq-data-format.service" '^Before=systemd-fsck@dev-disk-by\\x2dpartuuid-0e5f1c2a\\x2d04\.service data\.mount$' 'grows and formats before fsck and mount'
assert_grep "$OV/usr/lib/systemd/system/nexiq-data-format.service" 'ExecStart=/bin/sh /usr/lib/nexiq/prepare-data\.sh$' 'unit runs prepare-data.sh'
assert_grep "$PD" 'mkfs\.ext4 .*-E nodiscard' 'no discard on first-boot format'
assert_grep "$PD" 'blkid -p -o value -s TYPE' 'formats only a partition with no filesystem TYPE'
assert_grep "$PD" 'NEXIQ_DATA_INITIALIZED' 'previously initialized DATA requires local erase consent'
assert_no_grep "$PD" 'rc" -eq 2'                'not blkid exit status (0 on any partition)'
# Growing rewrites p4's entry only, without re-reading the busy disk.
assert_grep "$PD" "sfdisk --no-reread --no-tell-kernel -q -N 4"  'grows p4 alone, keeping its start'
assert_grep "$PD" 'partx -u -n 4'               'tells the kernel about p4 alone'
assert_grep "$PD" 'resize2fs'                   'an existing filesystem grows with its partition'
F=os/buildroot/configs/nexiq_common.fragment
assert_grep "$F" '^BR2_PACKAGE_E2FSPROGS=y$'            'mkfs.ext4 on the target'
assert_grep "$F" '^BR2_PACKAGE_E2FSPROGS_RESIZE2FS=y$'  'resize2fs on the target'
assert_grep "$F" '^BR2_PACKAGE_UTIL_LINUX_PARTX=y$'     'partx on the target'
assert_grep "$F" '^BR2_PACKAGE_UTIL_LINUX_BINARIES=y$'  'sfdisk, lsblk and blockdev on the target'
assert_grep os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/tmpfiles.d/nexiq-data.conf '^d +/data/nexiq/network-connections +0700' 'NM keyfile dir recreated on a fresh /data'

# Read-only root plumbing.
assert_grep "$FS" 'tmpfs +/var'          '/var is tmpfs'
assert_grep "$FS" 'tmpfs +/tmp'          '/tmp is tmpfs'
assert_grep "$FS" 'tmpfs +/run'          '/run is tmpfs'
assert_grep "$FS" '^/dev/root +/ +squashfs +ro' 'root mounted read-only squashfs'

# post-build: kernel must land inside the rootfs for sqfsload.
assert_grep "$PB" 'boot/Image'            'post-build copies the kernel into the rootfs'
assert_grep "$PB" 'exit 1'                'post-build fails loudly if the kernel is missing'
assert_grep "$PB" 'machine-id'            'machine-id generated per device, not baked in'

# post-image: splash, board config.txt, dynamic boot files, empty rootpath.
assert_grep "$PI" 'splash\.bmp'           'post-image builds the splash'
assert_grep "$PI" 'NEXIQ_BOARD'           'post-image selects the board config.txt'
assert_grep "$PI" 'rpi-firmware/config\.txt' 'board config.txt replaces the upstream one'
assert_grep "$PI" 'BOARD_BASE%_os1'          'OS 1 variants select their physical board firmware files'
assert_grep "$PI" 'genimage'              'post-image runs genimage'
assert_grep "$PI" 'boot\.scr'             'boot script included in the boot partition'
assert_grep "$PI" 'BMP3:'                 'splash written as an uncompressed BMP for U-Boot'
# genimage copies rootpath wholesale; passing TARGET_DIR wastes time and disk.
assert_grep "$PI" 'ROOTPATH_TMP'          'genimage gets an empty rootpath, not TARGET_DIR'
assert_no_grep "$PI" 'rootpath "\$\{TARGET_DIR\}"' 'does not hand TARGET_DIR to genimage'

assert_grep "$PI" 'assets/brand/boot-splash\.png' 'post-image uses the generated boot screen'
assert_file assets/brand/boot-splash.png
if git ls-files --error-unmatch assets/brand/boot-splash.png >/dev/null 2>&1; then
  pass 'assets/brand/boot-splash.png is tracked'
else
  fail 'assets/brand/boot-splash.png is NOT tracked (post-image depends on it)'
fi

if [ -x "$PB" ] && [ -x "$PI" ]; then pass 'scripts are executable'; else fail 'scripts not executable'; fi

# ---- [build-gated] ---------------------------------------------------------
if [ -n "${IMG:-}" ]; then
  if [ ! -f "$IMG" ]; then fail "IMG=$IMG not found"; finish; fi
  tbl=$(sfdisk -l "$IMG" 2>/dev/null || true)
  printf '%s\n' "$tbl"
  printf '%s' "$tbl" | grep -qiE '^\S+1 .* (c|b) ' && pass 'p1 is FAT' || fail 'p1 is not FAT'
  printf '%s' "$tbl" | grep -qE  '^\S+2 .* 83 '    && pass 'p2 is Linux' || fail 'p2 is not Linux'
  printf '%s' "$tbl" | grep -qE  '^\S+3 .* 83 '    && pass 'p3 is Linux' || fail 'p3 is not Linux'
  printf '%s' "$tbl" | grep -qE  '^\S+4 .* 83 '    && pass 'p4 is Linux' || fail 'p4 is not Linux'
  # Start sectors (512 B): 4 MiB, 516 MiB, 1540 MiB, 2564 MiB.
  want=$(( (2564 + 64) * 1024 * 1024 ))
  [ "$(stat -c%s "$IMG")" -eq "$want" ] && pass 'image runs to the end of DATA' \
    || fail "image is $(stat -c%s "$IMG") bytes, want $want (fill = true)"
  starts=$(sfdisk -d "$IMG" 2>/dev/null | sed -n 's/.*start= *\([0-9]*\).*/\1/p' | tr '\n' ' ')
  [ "$starts" = "8192 1056768 3153920 5251072 " ] && pass 'partitions start at 4M/516M/1540M/2564M' \
    || fail "partition starts are '$starts'"
else
  printf 'skip: [build-gated] image assertions (set IMG=/path/to/sdcard.img)\n'
fi

finish
