#!/usr/bin/env bash
# Bluetooth LE setup (ADR 0018): the image carries BlueZ, the Pi's BT
# firmware and kernel drivers; bluetoothd starts; nexiqd may talk to BlueZ
# and starts after it; the grant keys follow the flavour.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

F=os/buildroot/configs/nexiq_common.fragment
K=os/buildroot/board/nexiq/common/linux.fragment
O=os/buildroot/board/nexiq/common/rootfs-overlay
P=os/buildroot/board/nexiq/common/post-build.sh

assert_grep "$F" '^BR2_PACKAGE_BLUEZ5_UTILS=y$' 'BlueZ'
assert_grep "$F" '^BR2_PACKAGE_BRCMFMAC_SDIO_FIRMWARE_RPI_BT=y$' 'the Pi Bluetooth firmware'
for b in rpi3_64 rpi4_64 rpi5 rpizero2w_64; do
	assert_grep "os/buildroot/configs/nexiq_${b}_defconfig" '^BR2_PACKAGE_BLUEZ5_UTILS=y$' "BlueZ in the ${b} defconfig"
done
assert_grep "$K" '^CONFIG_BT_HCIUART_BCM=y$' 'the UART Broadcom Bluetooth driver'
assert_grep "$K" '^CONFIG_SERIAL_8250_RUNTIME_UARTS=1$' 'a runtime 8250 port for the mini-UART (U-Boot passes no 8250.nr_uarts)'
assert_grep "$K" '^CONFIG_SERIAL_DEV_BUS=y$' 'serdev, which attaches it from the device tree'
assert_grep os/buildroot/board/nexiq/rpi4_64/config.txt '^dtoverlay=miniuart-bt$' 'Bluetooth on the mini-UART'

assert_file "$O/etc/bluetooth/main.conf"
assert_grep "$O/etc/bluetooth/main.conf" '^AutoEnable = true$' 'the adapter powers on'
assert_grep "$O/etc/bluetooth/main.conf" '^Experimental = true$' 'advertising intervals'
assert_grep "$O/etc/bluetooth/main.conf" '^Channels = 1$' 'one ATT bearer, so notifications keep their order'
D="$O/etc/dbus-1/system.d/nexiq-bluetooth.conf"
assert_file "$D"
assert_grep "$D" '<policy user="nexiq">' 'a D-Bus policy for nexiqd'
assert_grep "$D" 'org.bluez.GattManager1' 'nexiqd may register a GATT application'
assert_grep "$D" 'org.bluez.LEAdvertisingManager1' 'and an advertisement'
if command -v xmllint >/dev/null 2>&1; then
	xmllint --noout "$D" || { echo "FAIL: $D is not well-formed XML"; exit 1; }
fi

assert_grep "$P" 'enable_unit bluetooth.service' 'bluetoothd is enabled'
assert_grep "$P" 'os/ble/dev-grant-keys' 'development images trust the development grant key'
assert_grep "$P" 'NEXIQ_RELEASE_BLE_GRANT_KEYS' 'release images take theirs from the release build'
assert_grep "$O/usr/lib/systemd/system/nexiqd.service" '^After=.*bluetooth.service' 'nexiqd starts after bluetoothd'
assert_grep os/ble/dev-grant-keys '^dev [A-Za-z0-9+/]{43}=$' 'the development key line'
# A secondary mini-UART needs a fixed core clock, or Bluetooth's baud rate drifts.
assert_grep os/buildroot/board/nexiq/rpi3_64/config.txt '^core_freq=250$' 'Pi 3: core clock fixed for the Bluetooth mini-UART'
assert_grep os/buildroot/board/nexiq/rpizero2w_64/config.txt '^core_freq=250$' 'Zero 2 W: core clock fixed for the Bluetooth mini-UART'
assert_grep os/buildroot/board/nexiq/rpi4_64/config.txt '^core_freq_min=500$' 'Pi 4: core clock pinned for the Bluetooth mini-UART'
finish
