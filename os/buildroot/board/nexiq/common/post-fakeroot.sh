#!/usr/bin/env bash
# Buildroot post-fakeroot: runs inside fakeroot after the package permission
# tables are applied, just before the root filesystem image is made.
# $1 is TARGET_DIR.
set -euo pipefail
TARGET_DIR="$1"

# polkit installs pkexec setuid root. Nothing on the appliance uses it (nexiqd
# talks to NetworkManager through polkit's D-Bus authority, not pkexec), and a
# setuid binary is attack surface for no benefit. It can't simply be deleted:
# polkit's permission table names it and makedevs fails on a missing file, so
# the bit is stripped here, after the table was applied.
if [ -e "${TARGET_DIR}/usr/bin/pkexec" ]; then
	chmod u-s,g-s "${TARGET_DIR}/usr/bin/pkexec"
fi
