#!/usr/bin/env bash
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh
script="$PWD/os/docker/select-rhea-proof.sh"
T="$(mktemp -d)"
trap 'rm -rf "$T"' EXIT
mkdir "$T/bin"
printf '#!/bin/sh\nprintf "%%s\\n" "$*" >>"$CALLS"\n' >"$T/bin/make"
chmod +x "$T/bin/make"
printf 'BR2_PACKAGE_NEXIQ_SHELL=y\n' >"$T/.config"
run() { (cd "$T" && CALLS="$T/calls" PATH="$T/bin:$PATH" BR2_EXTERNAL=/repo/os/buildroot NEXIQ_BOARD=rpi3_64_os1 NEXIQ_FLAVOR="${2:-development}" NEXIQ_RHEA_PROOF="$1" bash "$script"); }
run 1
assert_grep "$T/.config" '^BR2_PACKAGE_NEXIQ_SHELL_RHEA_PROOF=y$' 'proof selection updates the configured build'
assert_grep "$T/calls" 'nexiq-shell-dirclean' 'a reused shell is rebuilt when its renderer changes'
lines="$(wc -l <"$T/calls")"
run 1
[ "$(wc -l <"$T/calls")" = "$lines" ] && pass 'unchanged proof selection does not rebuild' || fail 'unchanged selection rebuilt'
run 0
assert_grep "$T/.config" '^# BR2_PACKAGE_NEXIQ_SHELL_RHEA_PROOF is not set$' 'ordinary build removes a prior proof selection'
if run 1 release >"$T/log" 2>&1; then fail 'release accepted proof'; else pass 'release proof refused'; fi
if run invalid >"$T/log" 2>&1; then fail 'invalid selection accepted'; else pass 'invalid selection refused'; fi
finish
