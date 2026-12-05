#!/usr/bin/env bash
# Runs in the configured Buildroot directory; ordinary/reused builds return to
# the default renderer. The installed marker adds an independent release guard.
set -euo pipefail
proof="${NEXIQ_RHEA_PROOF:-0}"
case "$proof" in 0|1) ;; *) echo 'NEXIQ_RHEA_PROOF must be 0 or 1' >&2; exit 2 ;; esac
if [ "$proof" = 1 ]; then
  case "${NEXIQ_BOARD:-}" in *_os1) ;; *) echo 'Rhea proof requires an OS 1 board' >&2; exit 2 ;; esac
  [ "${NEXIQ_FLAVOR:-}" = development ] || { echo 'Rhea proof requires development flavour' >&2; exit 2; }
fi
if [ "$proof" = 0 ] && ! grep -qx 'BR2_PACKAGE_NEXIQ_SHELL=y' .config; then exit 0; fi
if [ "$proof" = 1 ]; then
  wanted='BR2_PACKAGE_NEXIQ_SHELL_RHEA_PROOF=y'
else
  wanted='# BR2_PACKAGE_NEXIQ_SHELL_RHEA_PROOF is not set'
fi
if grep -qxF "$wanted" .config; then exit 0; fi
sed '/^BR2_PACKAGE_NEXIQ_SHELL_RHEA_PROOF=/d; /^# BR2_PACKAGE_NEXIQ_SHELL_RHEA_PROOF is not set$/d' .config >.config.nexiq-proof
mv .config.nexiq-proof .config
printf '%s\n' "$wanted" >>.config
make BR2_EXTERNAL="${BR2_EXTERNAL:?}" olddefconfig
if grep -qx 'BR2_PACKAGE_NEXIQ_SHELL=y' .config; then
  make BR2_EXTERNAL="$BR2_EXTERNAL" nexiq-shell-dirclean
fi
