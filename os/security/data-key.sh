#!/bin/sh
# Sourced only by the root-owned encrypted DATA helpers. No key enters argv/logs.
set -eu
umask 077
keydir=$(mktemp -d /run/nexiq-data-key.XXXXXX)
cleanup_key() { rm -rf "$keydir"; }
trap cleanup_key EXIT
trap 'exit 1' HUP INT TERM
keyfile=$keydir/key
/usr/bin/nexiq-board-secret >"$keyfile" || { echo 'board secret unavailable' >&2; exit 1; }
[ "$(wc -c <"$keyfile")" -eq 64 ] || { echo 'invalid board secret length' >&2; exit 1; }
# The mailbox adapter also rejects zero OTP; retain this guard across adapter versions.
[ "$(tr -d '\000' <"$keyfile" | wc -c)" -gt 0 ] || { echo 'board secret not provisioned' >&2; exit 1; }
