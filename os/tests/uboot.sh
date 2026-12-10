#!/usr/bin/env bash
# Task 5: U-Boot carries the symbols rpi_arm64 lacks, the boot script loads the
# kernel from squashfs, and every config.txt meets the spec contract.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

U=os/buildroot/board/nexiq/common/uboot.fragment
B=os/buildroot/board/nexiq/common/boot.cmd
assert_file "$U"
assert_file "$B"

# rpi_arm64_defconfig ships none of these; without them the design cannot work.
assert_grep "$U" '^CONFIG_FS_SQUASHFS=y$'        'U-Boot can read squashfs'
assert_grep "$U" '^CONFIG_CMD_SQUASHFS=y$'       'sqfsload/sqfsls commands available'
# The squashfs compressor and U-Boot's decompressor must agree, or sqfsload
# fails with "unknown compression type" — found by booting the image in QEMU.
if grep -q '^BR2_TARGET_ROOTFS_SQUASHFS4_ZSTD=y$' os/buildroot/configs/nexiq_common.fragment; then
  assert_grep "$U" '^CONFIG_ZSTD=y$'             'U-Boot can decompress the zstd rootfs'
fi
# U-Boot 2026.01 NULL-dereferences in serial_check_stdout() when the stdout-path
# UART fails to probe, hanging before any console (found in QEMU with the PL011
# as console). The patch must exist and be applied.
UP=os/buildroot/board/nexiq/common/uboot-patches
assert_grep "$UP/0001-serial-don-t-dereference-a-NULL-device-in-serial_check_stdout.patch" '^\+.*if \(\*devp && device_get_uclass_id\(\*devp\)' 'U-Boot serial NULL-device patch present'
assert_grep os/buildroot/configs/nexiq_common.fragment '^BR2_TARGET_UBOOT_PATCH=.*board/nexiq/common/uboot-patches' 'U-Boot patch directory applied'
# U-Boot 2026.01 draws a splash larger than the panel as garbage (row stride in
# pixels, not bytes) and ignores "m m" for it; patched so it centre-crops.
assert_grep "$UP/0002-video-bmp-fix-clipping-and-centre-crop-oversized-bitmaps.patch" '^\+.*bmap \+= row_bytes - width \* src_bpp;' 'U-Boot BMP clipping patch present'
# hush splits on ";" even inside unquoted echo text, running the rest as a command.
assert_no_grep "$B" '^[[:space:]]*echo [^"]*;'   'no unquoted ";" inside echo text'
assert_grep "$U" '^CONFIG_CMD_BMP=y$'            'BMP command for the splash'
assert_grep "$U" '^CONFIG_SPLASH_SCREEN=y$'      'splash screen support'
assert_grep "$U" '^CONFIG_CMD_SETEXPR=y$'        'setexpr for slot counters'
assert_grep "$U" '^CONFIG_HUSH_PARSER=y$'        'hush parser for the boot script'
# The environment is raw and redundant on the card (ADR 0008), never on FAT.
assert_grep "$U" '^# CONFIG_ENV_IS_IN_FAT is not set$' 'environment not on the boot FAT'
assert_grep "$U" '^CONFIG_ENV_IS_IN_MMC=y$'      'environment raw on the card'
assert_grep "$U" '^CONFIG_ENV_REDUNDANT=y$'      'redundant copy (a power cut during saveenv keeps the other)'
assert_grep "$U" '^CONFIG_ENV_MMC_DEVICE_INDEX=0$' 'on the card U-Boot boots from (mmc 0)'
assert_grep "$U" '^CONFIG_ENV_MMC_EMMC_HW_PARTITION=0$' 'in the user area'
# U-Boot 2026.01 renamed these; the old names silently do nothing.
assert_no_grep "$U" '^CONFIG_SYS_REDUNDAND_ENVIRONMENT=' 'no pre-2026 redundant-env symbol'
assert_no_grep "$U" '^CONFIG_SYS_MMC_ENV_(DEV|PART)='   'no pre-2026 MMC env symbols'

# The env location is a contract between U-Boot and Linux (fw_env.config,
# which RAUC uses): both copies at the same offsets with the same size.
FW=os/buildroot/board/nexiq/common/rootfs-overlay/etc/fw_env.config
assert_file "$FW"
off=$(sed -n 's/^CONFIG_ENV_OFFSET=//p' "$U")
red=$(sed -n 's/^CONFIG_ENV_OFFSET_REDUND=//p' "$U")
size=$(sed -n 's/^CONFIG_ENV_SIZE=//p' "$U")
fw=$(grep -vE '^[[:space:]]*(#|$)' "$FW" | awk '{print $1, $2, $3}' | tr '\n' ';')
if [ "$fw" = "/dev/mmcblk0 $off $size;/dev/mmcblk0 $red $size;" ]; then
  pass "fw_env.config matches U-Boot ($off and $red, $size each)"
else
  fail "fw_env.config '$fw' does not match U-Boot offsets $off/$red size $size"
fi
# ADR 0008 fixes them: 16 KiB at 1 MiB and 1.25 MiB, inside the 4 MiB before
# the boot region.
[ "$off $red $size" = "0x100000 0x140000 0x4000" ] && pass 'env at 1 MiB and 1.25 MiB, 16 KiB each (ADR 0008)' \
  || fail "env offsets are $off/$red size $size, ADR 0008 says 0x100000/0x140000 0x4000"
assert_grep os/buildroot/configs/nexiq_common.fragment '^BR2_PACKAGE_LIBUBOOTENV=y$' 'fw_printenv/fw_setenv on the target'

# CONFIG_BOOTCOUNT_LIMIT does not exist in U-Boot; slot counting is done with
# plain env vars and setexpr, the way RAUC's U-Boot integration does it. A
# misspelled fragment symbol silently does nothing, so guard against it.
assert_no_grep "$U" '^CONFIG_BOOTCOUNT_LIMIT='   'no nonexistent CONFIG_BOOTCOUNT_LIMIT'
assert_no_grep "$U" '^CONFIG_FS_GENERIC='        'no nonexistent CONFIG_FS_GENERIC'

# The boot script must load the kernel from the rootfs, not the FAT.
assert_grep "$B" 'sqfsload'                      'kernel is loaded with sqfsload'
assert_grep "$B" 'BOOT_ORDER'                    'boot script consults BOOT_ORDER'
assert_grep "$B" 'BOOT_A_LEFT'                   'per-slot attempt counter established'
assert_grep "$B" '\$\{fdt_addr\}'                'firmware-provided FDT is forwarded'
assert_grep "$B" 'booti'                         'ARM64 boot command'
assert_grep "$B" 'splash\.bmp'                   'splash painted before boot'
# The splash is painted by U-Boot itself at video init, and U-Boot's text never
# reaches the display (it used to show for seconds before the splash).
E=$UP/0003-rpi-splash-at-video-init-and-keep-u-boot-text-off-the-display.patch
assert_grep "$U" '^CONFIG_SPLASH_SOURCE=y$'      'splash loaded at video init'
assert_grep "$E" '^\+stdout=serial$'             'U-Boot text kept off the display'
assert_grep "$E" '^\+splashsource=mmc_fs$'       'splash read from the boot FAT'
assert_grep "$E" '^\+splashpos=m,m$'             'splash centred on any panel size'
assert_no_grep "$B" 'vidconsole'                 'boot script never re-enables the video console'
# The bar is stepped with strips painted centred over the splash.
assert_grep "$B" 'bmp display \$\{splashimage\} m m' 'bar steps painted centred'
assert_grep "$B" 'rootfstype=squashfs'           'root mounted as squashfs'
assert_grep "$B" ' ro '                          'root mounted read-only'
# Boot counting (RAUC's U-Boot integration): take an attempt from the chosen
# slot and save BEFORE booting it, so a slot that never comes up runs out.
assert_grep "$B" 'setenv BOOT_ORDER "A B"'       'a fresh card tries A, then B'
assert_grep "$B" 'setexpr BOOT_A_LEFT \$\{BOOT_A_LEFT\} - 1' 'slot A attempt counted'
assert_grep "$B" 'setexpr BOOT_B_LEFT \$\{BOOT_B_LEFT\} - 1' 'slot B attempt counted'
assert_grep "$B" '^saveenv$'                     'the count is saved'
save=$(grep -n '^saveenv$' "$B" | head -1 | cut -d: -f1)
boot=$(grep -n 'booti \${kernel_addr_r} - ' "$B" | head -1 | cut -d: -f1)
if [ -n "$save" ] && [ -n "$boot" ] && [ "$save" -lt "$boot" ]; then
  pass 'saved before the slot is booted'
else
  fail 'saveenv must come before booting the slot'
fi
# Only the slot state survives over the running U-Boot's defaults.
assert_grep "$B" '^env default -k -a$'           'saved over the running U-Boot defaults'
assert_grep "$B" 'rauc\.slot=\$\{nexiq_slot\}'   'RAUC learns the booted slot from the cmdline'
assert_no_grep "$B" 'nexiq\.slot='               'no pre-RAUC slot argument'
assert_grep "$B" '^	reset$'                      'a slot that fails to load is retried (already counted)'
# Recovery: its own kernel and initramfs from the boot region, never a
# kernel from a slot.
assert_grep "$B" 'fatload mmc 0:1 \$\{kernel_addr_r\} recovery/Image' 'recovery kernel from the boot region'
assert_grep "$B" 'recovery/initramfs\.cpio\.gz'   'recovery initramfs from the boot region'
assert_grep "$B" 'rauc\.external'                'recovery may install into either slot'
if grep -E 'fatload mmc 0:1 \$\{kernel_addr_r\}' "$B" | grep -qv 'recovery/Image'; then
  fail 'a slot kernel is loaded from FAT'
else
  pass 'slot kernels are NOT loaded from FAT'
fi

# The console device is NOT uniform across boards, so it comes from a per-board
# env file imported from the boot partition rather than being hardcoded here.
assert_grep "$B" 'env import -t'              'boot script imports per-board env'
assert_grep "$B" 'nexiq-env.txt'             'per-board env file is nexiq-env.txt'
for b in rpi3_64 rpizero2w_64 rpi4_64 rpi5; do
  assert_file "os/buildroot/board/nexiq/${b}/uboot-env.txt"
done
for b in rpi3_64 rpizero2w_64 rpi4_64; do
  assert_grep "os/buildroot/board/nexiq/${b}/uboot-env.txt" 'console=ttyAMA0,115200' \
    "${b}: console on ttyAMA0 (GPIO 14/15 UART0)"
done
# Pi 5: peripheral I/O moved to RP1 and the Linux console is the debug UART
# ttyAMA10. ttyAMA0 there is the GPIO header UART and carries no bootrom output.
assert_grep os/buildroot/board/nexiq/rpi5/uboot-env.txt 'console=ttyAMA10,115200' \
  'rpi5: console on ttyAMA10 (RP1 debug UART)'
assert_no_grep os/buildroot/board/nexiq/rpi5/uboot-env.txt 'console=ttyAMA0,' \
  'rpi5: does not use ttyAMA0'

# The PARTUUID prefix is a contract with genimage's disk-signature.
assert_grep "$B" '0e5f1c2a'                      'boot.cmd pins the MBR disk signature'

# Per-board config.txt contract.
for b in rpi3_64 rpizero2w_64 rpi4_64 rpi5; do
  c="os/buildroot/board/nexiq/${b}/config.txt"
  assert_file "$c"
  assert_grep "$c" '^kernel=u-boot\.bin$'      "${b}: chainloads U-Boot"
  assert_grep "$c" '^arm_64bit=1$'             "${b}: 64-bit"
  assert_grep "$c" '^enable_uart=1$'           "${b}: serial console enabled"
  assert_grep "$c" '^dtoverlay=vc4-kms-v3d$'   "${b}: KMS enabled (flutter-pi requires it)"
  assert_grep "$c" '^disable_splash=1$'        "${b}: rainbow splash suppressed"
  assert_grep "$c" '^disable_overscan=1$'      "${b}: full-screen framebuffer (no overscan borders)"
done

# Bluetooth-capable boards need miniuart-bt to give the console UART0.
for b in rpi3_64 rpizero2w_64 rpi4_64; do
  assert_grep "os/buildroot/board/nexiq/${b}/config.txt" '^dtoverlay=miniuart-bt$' \
    "${b}: miniuart-bt hands UART0 to the console"
done
# The Pi 5 has a dedicated debug UART; miniuart-bt is not valid there.
assert_no_grep os/buildroot/board/nexiq/rpi5/config.txt '^dtoverlay=miniuart-bt$' \
  'rpi5: no miniuart-bt (dedicated debug UART, no BT contention)'

assert_grep os/buildroot/board/nexiq/common/uboot.fragment '^CONFIG_CMD_GPIO_READ=y$' 'recovery button value can be read'
assert_grep os/buildroot/board/nexiq/common/boot.cmd 'NEXIQ_RECOVERY' 'manual flag bypasses slot selection'
assert_grep os/buildroot/board/nexiq/common/boot.cmd 'gpio read nexiq_button' 'optional physical button bypasses slot selection'
finish
