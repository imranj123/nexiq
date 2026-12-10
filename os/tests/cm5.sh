#!/usr/bin/env bash
# Development target only: static wiring is not evidence of a CM5 boot.
cd "$(dirname "$0")/../.." || exit 1
source os/tests/assert.sh
F=os/buildroot/configs/nexiq_cm5_prebuilt.fragment
D=os/buildroot/configs/nexiq_cm5_prebuilt_defconfig
assert_file "$F"
assert_file "$D"
assert_grep "$D" '^BR2_LINUX_KERNEL_INTREE_DTS_NAME="broadcom/bcm2712-rpi-cm5-cm5io"$' 'official eMMC CM5 IO board device tree'
assert_grep "$F" '^BR2_PACKAGE_NEXIQ_FLUTTER_ENGINE_BIN_CPU_GENERIC=y$' 'CM5 generic ARM64 Flutter engine selected'
assert_no_grep "$D" '^BR2_PACKAGE_NEXIQ_FLUTTER_ENGINE_BIN_CPU_(PI3|PI4)=y$' 'CM5 has no legacy CPU tuning'
assert_grep "$D" '^BR2_TARGET_ROOTFS_SQUASHFS=y$' 'CM5 retains development A/B root format'
assert_grep os/buildroot/board/nexiq/cm5/config.txt '^device_tree=bcm2712-rpi-cm5-cm5io.dtb$' 'firmware selects CM5 DTB'
assert_grep os/buildroot/board/nexiq/cm5/uboot-env.txt 'ttyAMA10' 'CM5 debug UART'
want=$(cat os/buildroot/configs/nexiq_common.fragment "$F" | sha256sum | cut -d' ' -f1)
got=$(cat os/buildroot/configs/.nexiq_cm5_prebuilt.fragment-sha256)
if [ "$want" = "$got" ]; then pass 'CM5 defconfig matches fragments'; else fail 'CM5 defconfig stale'; fi
out=$(NEXIQ_FLAVOR=release bash os/docker/build.sh cm5_prebuilt 2>&1)
rc=$?
if [ "$rc" = 2 ] && [[ "$out" == *'CM5 production is disabled'* ]]; then
  pass 'unverified CM5 cannot produce a production image'
else
  fail 'CM5 production guard missing'
fi
finish
