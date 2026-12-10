#!/usr/bin/env bash
# Task 4: the common fragment carries every required symbol and all four board
# defconfigs exist and inherit it.
#
# Note on what is asserted where: the generated nexiq_*_defconfig files are
# produced by `make savedefconfig`, which writes a MINIMAL config — it omits any
# symbol already at its default or implied by another symbol's select. So the
# fragment is the source of truth for intent, and the defconfigs are only checked
# for symbols savedefconfig actually keeps. Full verification that every fragment
# symbol survives dependency resolution lives in scripts/gen-defconfig.sh, which
# diffs against the resolved .config and exits non-zero on any unmet symbol.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

F=os/buildroot/configs/nexiq_common.fragment
assert_file "$F"
assert_file os/buildroot/scripts/gen-defconfig.sh

# --- fragment: intent ------------------------------------------------------
assert_grep "$F" '^BR2_INIT_SYSTEMD=y$'                  'systemd init (flutter-pi hard-depends on it)'
assert_grep "$F" '^BR2_INSTALL_LIBSTDCPP=y$'             'libstdc++ (flutter-engine requires it)'
assert_grep "$F" '^BR2_USE_WCHAR=y$'                     'wchar (flutter-engine requires it)'
assert_grep "$F" '^BR2_ENABLE_LOCALE=y$'                 'locale support'
assert_grep "$F" '^BR2_TARGET_ROOTFS_SQUASHFS=y$'        'squashfs rootfs'
assert_grep "$F" '^BR2_TARGET_ROOTFS_SQUASHFS4_ZSTD=y$'  'zstd-compressed squashfs'
# The root slot is mounted with no initramfs, so the kernel must have squashfs
# (and its zstd decompressor) built in; the Pi defconfigs make it a module.
K=os/buildroot/board/nexiq/common/linux.fragment
assert_grep "$F" 'BR2_LINUX_KERNEL_CONFIG_FRAGMENT_FILES=.*board/nexiq/common/linux\.fragment' 'kernel fragment applied'
assert_grep "$K" '^CONFIG_SQUASHFS=y$'                   'kernel squashfs built in, not a module'
assert_grep "$K" '^CONFIG_SQUASHFS_ZSTD=y$'              'kernel squashfs can read zstd'
for d in os/buildroot/configs/nexiq_*_defconfig; do
  case "$d" in *qemu*) continue ;; esac
  assert_grep "$d" 'BR2_LINUX_KERNEL_CONFIG_FRAGMENT_FILES=.*board/nexiq/common/linux\.fragment' "$(basename "$d") applies the kernel fragment"
done
assert_grep "$F" '^# BR2_TARGET_ROOTFS_EXT2 is not set$' 'no ext2 rootfs image'
assert_grep "$F" '^# BR2_TARGET_ROOTFS_TAR is not set$'  'no tar rootfs image'
assert_grep "$F" '^BR2_PACKAGE_FLUTTER_PI=y$'            'flutter-pi enabled'
assert_grep "$F" '^BR2_PACKAGE_MESA3D=y$'                'mesa3d for GLES/GBM'
assert_grep "$F" '^BR2_PACKAGE_MESA3D_OPENGL_ES=y$'      'OpenGL ES (flutter-pi needs a GLES backend)'
assert_grep "$F" '^BR2_TARGET_UBOOT=y$'                  'U-Boot built'
assert_grep "$F" 'BR2_TARGET_UBOOT_BOARD_DEFCONFIG="rpi_arm64"' 'single rpi_arm64 U-Boot for all ARM64 Pis'
assert_grep "$F" 'BR2_TARGET_UBOOT_CONFIG_FRAGMENT_FILES'       'U-Boot config fragment applied'
assert_grep "$F" '^BR2_PACKAGE_HOST_UBOOT_TOOLS_BOOT_SCRIPT=y$' 'boot script built via uboot-tools'
assert_grep "$F" 'BR2_PACKAGE_HOST_UBOOT_TOOLS_BOOT_SCRIPT_SOURCE' 'boot script source pointed at boot.cmd'
assert_grep "$F" 'BR2_ROOTFS_POST_BUILD_SCRIPT'          'post-build script wired'
assert_grep "$F" 'BR2_ROOTFS_POST_IMAGE_SCRIPT'          'post-image script wired'
assert_grep "$F" 'BR2_ROOTFS_OVERLAY'                    'rootfs overlay wired'
assert_grep "$F" '^BR2_PACKAGE_HOST_GENIMAGE=y$'         'genimage available'
assert_grep "$F" '^BR2_PACKAGE_NEXIQD=y$'                'nexiqd enabled'
assert_grep "$F" '^BR2_PACKAGE_NEXIQ_PLAYER=y$'          'nexiq-player enabled'
assert_grep "$F" '^BR2_PACKAGE_WPA_SUPPLICANT=y$'        'wpa_supplicant (NetworkManager Wi-Fi backend)'
assert_grep "$F" '^BR2_PACKAGE_WPA_SUPPLICANT_DBUS=y$'   'wpa_supplicant on D-Bus (the only way NetworkManager reaches it)'
# nexiqd drives Wi-Fi/SoftAP through nmcli, so NetworkManager is mandatory.
assert_grep "$F" '^BR2_PACKAGE_NETWORK_MANAGER=y$'     'NetworkManager (nexiqd shells out to nmcli)'
assert_grep "$F" '^BR2_PACKAGE_NETWORK_MANAGER_CLI=y$' 'nmcli itself (-Dnmcli=true)'
assert_grep "$F" '^BR2_PACKAGE_DNSMASQ=y$'              'dnsmasq for NM ipv4.method=shared (SoftAP)'
# NetworkManager uses wpa_supplicant for AP mode, so hostapd is never invoked.
assert_no_grep "$F" '^BR2_PACKAGE_HOSTAPD=y$'           'hostapd not installed (nmcli mode ap uses wpa_supplicant)'
assert_grep "$F" '^BR2_PACKAGE_BRCMFMAC_SDIO_FIRMWARE_RPI_WIFI=y$' 'Pi Wi-Fi firmware (post-rename symbol)'
assert_grep "$F" '^BR2_PACKAGE_RPI_FIRMWARE=y$'          'Pi firmware blobs'
assert_grep "$F" 'BR2_TARGET_GENERIC_GETTY_PORT="ttyAMA0"' 'serial getty on ttyAMA0'

# Legacy symbols must never come back: they abort the build with
# "You have legacy configuration in your .config".
assert_no_grep "$F" '^BR2_PACKAGE_RPI_WIFI_FIRMWARE=' 'no legacy rpi-wifi-firmware symbol'
assert_no_grep "$F" '^BR2_TARGET_UBOOT_BOOT_SCRIPT='  'no legacy uboot boot-script symbol'
assert_no_grep "$F" '^BR2_TOOLCHAIN_BUILDROOT_'       'no internal-toolchain symbols (boards use external Bootlin)'
assert_no_grep "$F" '^BR2_PACKAGE_RPI_FIRMWARE_INSTALL_DTBS=' 'no INSTALL_DTBS (kernel builds its own DTBs)'

# Video (P8): flutter-pi's GStreamer player, and what plays the cloud's
# renditions: H.264 through the stateful V4L2 decoder (Pi 3, Zero 2 W, Pi 4),
# HEVC through the stateless one (Pi 4, 5), libav when neither is there.
assert_grep "$F" '^BR2_PACKAGE_FLUTTER_PI_GSTREAMER_VIDEO_PLAYER_PLUGIN=y$' 'flutter-pi plays video (GStreamer)'
for sym in GST1_PLUGINS_BASE_PLUGIN_PLAYBACK GST1_PLUGINS_GOOD_PLUGIN_ISOMP4 GST1_PLUGINS_GOOD_PLUGIN_V4L2 \
           GST1_PLUGINS_BAD_PLUGIN_VIDEOPARSERS GST1_PLUGINS_BAD_PLUGIN_V4L2CODECS GST1_LIBAV; do
  assert_grep "$F" "^BR2_PACKAGE_${sym}=y$" "video: ${sym}"
done
P=os/buildroot/package/nexiq-flutter-pi
assert_grep "$P/nexiq-flutter-pi.mk" 'BUILD_GSTREAMER_VIDEO_PLAYER_PLUGIN=ON' 'the prebuilt-engine flutter-pi builds the video plugin'
assert_grep "$P/Config.in" 'select BR2_PACKAGE_GST1_PLUGINS_BASE_LIB_OPENGL_GLES2' 'with the GLES texture path it needs'

# --- generated defconfigs --------------------------------------------------
for b in rpi3_64 rpizero2w_64 rpi4_64 rpi5; do
  d="os/buildroot/configs/nexiq_${b}_defconfig"
  assert_file "$d"
  assert_grep "$d" '^BR2_aarch64=y$'                 "nexiq_${b} is ARM64"
  assert_grep "$d" '^BR2_INIT_SYSTEMD=y$'            "nexiq_${b} has systemd"
  assert_grep "$d" '^BR2_PACKAGE_FLUTTER_PI=y$'      "nexiq_${b} has flutter-pi"
  assert_grep "$d" '^BR2_TARGET_ROOTFS_SQUASHFS=y$'  "nexiq_${b} has squashfs root"
  assert_grep "$d" '^BR2_PACKAGE_NEXIQD=y$'          "nexiq_${b} has nexiqd"
  # Staleness: compare the stamped fragment hash against the current fragment.
  # A symbol-presence check cannot do this — savedefconfig omits anything implied
  # by a select, so a correctly-resolved symbol can legitimately be absent here.
  stamp="os/buildroot/configs/.nexiq_${b}.fragment-sha256"
  if [ -f "$stamp" ]; then
    bf="os/buildroot/configs/nexiq_${b}.fragment"
    if [ -f "$bf" ]; then
      want=$(cat "$F" "$bf" | sha256sum | cut -d' ' -f1)
    else
      want=$(sha256sum "$F" | cut -d' ' -f1)
    fi
    got=$(cat "$stamp")
    if [ "$want" = "$got" ]; then
      pass "nexiq_${b} defconfig is current with the fragment"
    else
      fail "nexiq_${b} defconfig is STALE - rerun scripts/gen-defconfig.sh ${b}"
    fi
  else
    fail "nexiq_${b} has no fragment stamp - rerun scripts/gen-defconfig.sh ${b}"
  fi
  assert_grep "$d" '^BR2_PACKAGE_NEXIQ_PLAYER=y$'    "nexiq_${b} has nexiq-player"
  assert_grep "$d" '^BR2_TARGET_UBOOT=y$'            "nexiq_${b} builds U-Boot"
  assert_grep "$d" 'BR2_TARGET_UBOOT_BOARD_DEFCONFIG="rpi_arm64"' "nexiq_${b} uses rpi_arm64 U-Boot"
  assert_no_grep "$d" '^BR2_arm=y$'                  "nexiq_${b} is not 32-bit"
  assert_no_grep "$d" '^BR2_TARGET_ROOTFS_EXT2=y$'   "nexiq_${b} builds no ext2 rootfs"
done

# --- NEXIQ OS 1 boards: the shell instead of Flutter (ADR 0025) -------------
O=os/buildroot/configs/nexiq_os1.fragment
assert_file "$O"
assert_grep "$O" '^BR2_PACKAGE_NEXIQ_SHELL=y$'                 'OS 1 builds the shell'
assert_grep "$O" '^# BR2_PACKAGE_FLUTTER_PI is not set$'       'OS 1 builds no Flutter embedder'
assert_grep "$O" '^# BR2_PACKAGE_NEXIQ_PLAYER is not set$'     'OS 1 has no Flutter player'
assert_grep "$O" '^# BR2_PACKAGE_NEXIQ_SPLASH is not set$'     'OS 1 has no framebuffer splash'
assert_grep os/buildroot/scripts/gen-defconfig.sh 'nexiq_os1\.fragment' 'generator applies the OS 1 fragment to *_os1 boards'
for b in rpi3_64_os1 rpizero2w_64_os1 rpi4_64_os1 rpi5_os1; do
  d="os/buildroot/configs/nexiq_${b}_defconfig"
  assert_file "$d"
  assert_grep "$d" '^BR2_PACKAGE_NEXIQ_SHELL=y$'        "nexiq_${b} has the shell"
  assert_no_grep "$d" '^BR2_PACKAGE_FLUTTER_PI=y$'      "nexiq_${b} has no flutter-pi"
  assert_no_grep "$d" '^BR2_PACKAGE_NEXIQ_PLAYER=y$'    "nexiq_${b} has no Flutter player"
  assert_grep "$d" '^BR2_PACKAGE_NEXIQD=y$'             "nexiq_${b} has nexiqd"
  base="${b%_os1}"
  parts=(os/buildroot/configs/nexiq_common.fragment)
  [ -f "os/buildroot/configs/nexiq_${base}.fragment" ] && parts+=("os/buildroot/configs/nexiq_${base}.fragment")
  parts+=("$O")
  want=$(cat "${parts[@]}" | sha256sum | cut -d' ' -f1)
  stamp="os/buildroot/configs/.nexiq_${b}.fragment-sha256"
  if [ -f "$stamp" ] && [ "$(cat "$stamp")" = "$want" ]; then
    pass "nexiq_${b} defconfig is current with its fragments"
  else
    fail "nexiq_${b} defconfig is STALE or unstamped - rerun os/docker/gen-defconfigs.sh ${b}"
  fi
done

assert_grep os/buildroot/configs/nexiq_rpi3_64_os1_defconfig 'BR2_LINUX_KERNEL_PATCH=.*rpi3_64/linux-patches' 'Pi 3 OS 1 includes the EDID detection fallback'

# Per-board fragment: the Pi 5 console is the RP1 debug UART ttyAMA10, not
# ttyAMA0, so it cannot share the common getty port.
R5=os/buildroot/configs/nexiq_rpi5.fragment
assert_file "$R5"
assert_grep "$R5" 'BR2_TARGET_GENERIC_GETTY_PORT="ttyAMA10"' 'rpi5 getty on the RP1 debug UART'
assert_grep os/buildroot/scripts/gen-defconfig.sh 'BOARD_FRAG' 'generator merges a per-board fragment'

finish
