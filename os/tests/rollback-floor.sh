#!/usr/bin/env bash
# The rollback floor (ADR 0027): a security epoch per release, raised into the
# secure element's monotonic counter after a confirmed boot, and checked by
# the verified initramfs. The behaviour itself is tested in secure-element.sh
# (nexiq-se), os/verified-boot (the initramfs and the signed metadata) and
# nexiqd's Go tests (the raise after confirm).
cd "$(dirname "$0")/../.." || exit 1
source os/tests/assert.sh

assert_grep os/security/epoch '^[0-9]{1,7}$' 'the security epoch is one whole number'
P=os/buildroot/board/nexiq/common/post-build.sh
assert_grep "$P" 'os/security/epoch' 'post-build reads the epoch from the one file'
assert_grep "$P" 'echo "NEXIQ_SECURITY_EPOCH=\$\{NEXIQ_SECURITY_EPOCH\}"' 'and stamps it into os-release'
assert_grep "$P" 'must be a whole number' 'a malformed epoch stops the build'
assert_grep "$P" 'MIN_VERSION="min-bundle-version=' 'installs keep their floor (min-bundle-version)'
C=os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-confirm.service
assert_grep "$C" '^EnvironmentFile=-/usr/lib/nexiq/identity\.env$' 'the confirm step knows whether the board has a secure element'
assert_grep daemon/cmd/nexiqd/main.go '"nexiq-se", "raise-counter", epoch' 'confirm raises the counter to the epoch'
assert_grep os/security/nexiq-se.c '#define FLOOR_COUNTER 1' 'the floor is counter 1'
assert_grep os/verified-boot/init '^check_floor \|\| fatal$' 'the verified initramfs checks the floor before mapping the root'
assert_grep os/verified-boot/mk-slot.py "SECURITY_EPOCH ' \+ str\(epoch\)" 'the epoch is in the signed initramfs metadata'
assert_file docs/adr/0027-rollback-floor.md
finish
