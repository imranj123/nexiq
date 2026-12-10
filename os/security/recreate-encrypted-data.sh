#!/bin/sh
# Called only by local recovery after its owner-confirmed erase phrase.
set -eu
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
[ "$#" -eq 1 ] && [ "$1" = 'ERASE NEXIQ DATA' ] || exit 2
grep -q 'nexiq.recovery=1' /proc/cmdline || exit 1
[ "$(id -u)" -eq 0 ] || exit 1
dev=/dev/disk/by-partuuid/0e5f1c2a-04
[ -b "$dev" ] || exit 1
! mountpoint -q /data || exit 1
# Never reformat an active mapping or a partition mounted under another path.
! /usr/sbin/cryptsetup status nexiq-data >/dev/null 2>&1 || exit 1
real=$(readlink -f "$dev")
! awk -v device="$real" '$1==device {found=1} END {exit !found}' /proc/mounts || exit 1
# shellcheck source=/dev/null  # installed on the unit; it sets keyfile
. /usr/lib/nexiq/data-key.sh
# shellcheck disable=SC2154  # keyfile comes from data-key.sh
/usr/sbin/cryptsetup luksFormat --type luks2 --batch-mode --key-file "$keyfile" "$dev"
/usr/sbin/cryptsetup open --type luks2 --key-file "$keyfile" "$dev" nexiq-data
mkfs.ext4 -q -m 0 -E nodiscard -L nexiq-data /dev/mapper/nexiq-data
mount -t ext4 -o rw,noatime /dev/mapper/nexiq-data /data
mkdir -p /data/nexiq/daemon /data/nexiq/network-connections /data/nexiq/ota
fw_setenv NEXIQ_DATA_INITIALIZED 1
