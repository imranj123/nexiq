#!/bin/sh
# Called only after explicit local confirmation in recovery.
# Never called from BLE, HTTP or a cloud command. Failed storage is replaced.
set -eu
if [ "${NEXIQ_DATA_SECURITY:-plaintext}" = cm5-luks2 ]; then
 exec /usr/lib/nexiq/recreate-encrypted-data.sh "$@"
fi
[ "${1:-}" = 'ERASE NEXIQ DATA' ] || exit 2
grep -q 'nexiq.recovery=1' /proc/cmdline || exit 2
dev=/dev/disk/by-partuuid/0e5f1c2a-04
[ -b "$dev" ] || { echo 'DATA storage is absent; replace it.' >&2; exit 1; }
umount /data 2>/dev/null || true
# Refuse if the filesystem remains mounted (including another mount point).
part=$(readlink -f "$dev")
grep -q "^$part " /proc/mounts && exit 1
mkfs.ext4 -q -F -m 0 -E nodiscard -L nexiq-data "$dev"
mount -t ext4 -o rw,noatime "$dev" /data
mkdir -p /data/nexiq/daemon /data/nexiq/network-connections
chmod 700 /data/nexiq/daemon /data/nexiq/network-connections
fw_setenv NEXIQ_DATA_INITIALIZED 1
# Network profiles supplied during recovery survive repair. Identity is made
# by normal setup after repair, and the owner must claim the new legacy unit.
if [ "${2:-}" != factory-reset ]; then
	cp /run/nexiq/network-connections/*.nmconnection /data/nexiq/network-connections/ 2>/dev/null || true
fi
sync
