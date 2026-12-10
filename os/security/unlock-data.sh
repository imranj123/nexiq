#!/bin/sh
# An unlock failure never authorizes formatting or plaintext fallback.
set -eu
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
[ "$#" -eq 0 ] || exit 2
[ "$(id -u)" -eq 0 ] || exit 1
dev=/dev/disk/by-partuuid/0e5f1c2a-04
[ -b "$dev" ] || { echo 'encrypted DATA device missing' >&2; exit 1; }
/usr/sbin/cryptsetup isLuks --type luks2 "$dev" || { echo 'DATA requires an initialized LUKS2 header' >&2; exit 1; }
# shellcheck source=/dev/null  # installed on the unit; it sets keyfile
. /usr/lib/nexiq/data-key.sh
# shellcheck disable=SC2154  # keyfile comes from data-key.sh
/usr/sbin/cryptsetup open --type luks2 --key-file "$keyfile" "$dev" nexiq-data
