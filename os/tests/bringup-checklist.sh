#!/usr/bin/env bash
# The design spec lists one risk as "Buildroot bring-up loses what Debian gave
# free: Wi-Fi firmware + regdomain, wpa_supplicant/SoftAP, BT, tz/locale,
# watchdog, log persistence, NTP without RTC", mitigated by "an explicit
# checklist ... each item a named task with a hardware acceptance test".
#
# This suite IS that checklist, so the risk row is auditable rather than
# aspirational. Items that are deliberately absent are asserted absent, with the
# reason, so "not configured" can never be mistaken for "forgotten".
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

F=os/buildroot/configs/nexiq_common.fragment
O=os/buildroot/board/nexiq/common/rootfs-overlay
S=$O/usr/lib/systemd/system/nexiqd.service

# 1. Wi-Fi firmware ---------------------------------------------------------
assert_grep "$F" '^BR2_PACKAGE_BRCMFMAC_SDIO_FIRMWARE_RPI=y$'      '1a. Pi Wi-Fi firmware installed'
assert_grep "$F" '^BR2_PACKAGE_BRCMFMAC_SDIO_FIRMWARE_RPI_WIFI=y$' '1b. Wi-Fi blobs (not just BT) installed'

# 2. Regulatory domain ------------------------------------------------------
# Without regulatory.db the driver refuses 5 GHz channels entirely.
assert_grep "$F" '^BR2_PACKAGE_WIRELESS_REGDB=y$'                  '2. wireless regulatory database installed'

# 3. Wi-Fi client and SoftAP ------------------------------------------------
# nexiqd shells out to nmcli, so NetworkManager is the load-bearing piece.
assert_grep "$F" '^BR2_PACKAGE_NETWORK_MANAGER=y$'                 '3a. NetworkManager (nmcli backend for nexiqd)'
assert_grep "$F" '^BR2_PACKAGE_NETWORK_MANAGER_CLI=y$'             '3b. nmcli binary'
assert_grep "$F" '^BR2_PACKAGE_WPA_SUPPLICANT_AP_SUPPORT=y$'       '3c. wpa_supplicant AP mode (NM uses it for mode ap)'
assert_grep "$F" '^BR2_PACKAGE_DNSMASQ=y$'                         '3d. dnsmasq for NM ipv4.method=shared'
# Wi-Fi profiles must survive reboot despite the read-only /etc.
assert_grep "$O/etc/NetworkManager/conf.d/10-nexiq.conf" 'path=/data/nexiq/network-connections' \
  '3e. NM connection profiles persist on the data partition'

# 4. Bluetooth — phone setup (ADR 0018, which replaced "no Bluetooth") ------
# Phones set screens up over BLE; miniuart-bt keeps UART0 for the console and
# puts Bluetooth on the mini-UART. os/tests/bluetooth.sh checks the rest.
assert_grep "$F" '^BR2_PACKAGE_BLUEZ5_UTILS=y$'                    '4. Bluetooth stack installed for phone setup'

# 5. Timezone and locale ----------------------------------------------------
assert_grep "$F" '^BR2_PACKAGE_TZDATA=y$'                          '5a. timezone database installed'
assert_grep "$F" '^BR2_TARGET_TZ_INFO=y$'                          '5b. zoneinfo installed'
assert_grep "$F" '^BR2_ENABLE_LOCALE=y$'                           '5c. locale support enabled'

# 6. Watchdog --------------------------------------------------------------
# Enabled now that the A/B health gate exists: a boot that hangs counts
# against its slot (boot.cmd), so a slot that keeps hanging falls back to the
# other one instead of reboot-looping forever.
W=$O/etc/systemd/system.conf.d/10-nexiq-watchdog.conf
assert_file "$W"
assert_grep "$W" '^RuntimeWatchdogSec=15s$'  '6a. systemd pets the hardware watchdog (bcm2835 max ~15 s)'
assert_grep "$W" '^RebootWatchdogSec='       '6b. a hung shutdown still resets'
assert_grep os/buildroot/board/nexiq/common/linux.fragment '^CONFIG_BCM2835_WDT=y$' '6c. watchdog driver built in'
assert_grep os/buildroot/board/nexiq/common/boot.cmd 'setexpr BOOT_A_LEFT' '6d. every boot counts against its slot (the gate the watchdog needs)'

# 7. Log persistence --------------------------------------------------------
# /var is a tmpfs, so journald would lose every line on reboot by default.
J=$O/etc/systemd/journald.conf.d/10-nexiq.conf
T=$O/usr/lib/tmpfiles.d/nexiq-journal.conf
assert_file "$J"
assert_file "$T"
assert_grep "$J" '^Storage=persistent$'                            '7a. journald storage is persistent'
assert_grep "$J" '^SystemMaxUse='                                  '7b. journal size bounded (cannot starve the media cache)'
assert_grep "$T" 'L +/var/log/journal .*/data/nexiq/journal'       '7c. journal redirected onto the data partition'
assert_grep os/buildroot/board/nexiq/common/post-build.sh 'data/nexiq/journal' '7d. journal directory created at build time'
# systemd-journal-flush is Before=systemd-tmpfiles-setup, so the stock tmpfiles
# pass creates the symlink too late and the journal stays on the tmpfs (found by
# booting the image in QEMU). A dedicated early unit must apply it.
L=$O/usr/lib/systemd/system/nexiq-journal-link.service
assert_file "$L"
assert_grep "$L" '^Before=systemd-journal-flush\.service$'        '7e. journal symlink created before the flush'
assert_grep "$L" '^RequiresMountsFor=.*/data'                      '7f. ...and only once /data is mounted'
assert_grep "$L" 'systemd-tmpfiles --create .*nexiq-journal\.conf' '7g. ...from the same tmpfiles file'
assert_grep "$L" '^WantedBy=systemd-journal-flush\.service$'      '7h. ...pulled in by the flush'

# 8. NTP without an RTC -----------------------------------------------------
# The Pi has no RTC. Without NTP the clock starts before every certificate's
# validity window and the wss:// cloud connection fails TLS. timesyncd is
# default-y in Buildroot's systemd, so this asserts we depend on it correctly
# rather than re-enabling it; hardware check 8 in hardware-checklist.md confirms
# it actually synchronises.
assert_grep "$S" 'After=.*systemd-timesyncd\.service'              '8. nexiqd ordered after time synchronisation'

finish
