#!/usr/bin/env bash
# Exercise release refusal on a reused target; development may bench the proof.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

P=os/buildroot/package/nexiq-shell
assert_grep "$P/Config.in" '^config BR2_PACKAGE_NEXIQ_SHELL_RHEA_PROOF$' 'Rhea proof is an explicit package option'
assert_grep "$P/nexiq-shell.mk" 'NEXIQ_RHEA_SETTINGS=OFF' 'ordinary images explicitly disable the proof'
assert_grep "$P/nexiq-shell.mk" 'NEXIQ_RHEA_SETTINGS=ON' 'development can compile the hosted renderer'
assert_grep "$P/nexiq-shell.mk" 'third_party/rhea/NOTICE' 'legal-info retains Rhea notices'

T="$(mktemp -d)"
trap 'rm -rf "$T"' EXIT
mkdir -p "$T/usr/lib/nexiq"
block="$(sed -n '/^# --- hosted Rhea proof/,/^# --- enable systemd/p' os/buildroot/board/nexiq/common/post-build.sh)"
printf 'NEXIQ_RHEA_SETTINGS=1\n' > "$T/usr/lib/nexiq/rhea-ui.env"
if TARGET_DIR="$T" NEXIQ_FLAVOR=release bash -c "$block" > "$T/log" 2>&1; then
  fail 'release accepted the unqualified proof'
else
  assert_grep "$T/log" 'hosted Rhea proof is development-only' 'release rejects the installed proof binary'
fi
TARGET_DIR="$T" NEXIQ_FLAVOR=development bash -c "$block" && pass 'development accepts the proof' || fail 'development refused the proof'
printf 'NEXIQ_RHEA_SETTINGS=0\n' > "$T/usr/lib/nexiq/rhea-ui.env"
TARGET_DIR="$T" NEXIQ_FLAVOR=release bash -c "$block" && pass 'release accepts a rebuilt ordinary shell' || fail 'release rejected the ordinary shell'
rm "$T/usr/lib/nexiq/rhea-ui.env"
TARGET_DIR="$T" NEXIQ_FLAVOR=release bash -c "$block" && pass 'legacy target without the marker still builds' || fail 'legacy target was rejected'
finish
