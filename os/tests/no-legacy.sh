#!/usr/bin/env bash
# Task 1: the legacy image trees are gone and nothing references them.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

assert_absent pi-build
assert_absent os/pimod
assert_absent os/plymouth
assert_absent os/scripts/install-kiosk.sh
assert_absent os/systemd

assert_no_grep .gitignore 'pi-build' '.gitignore has no pi-build entry'
assert_no_grep README.md  'pi-build' 'README has no pi-build reference'
assert_no_grep README.md  'Plymouth|plymouth' 'README no longer mentions Plymouth'
assert_no_grep README.md  'pimod' 'README no longer mentions pimod'

finish
