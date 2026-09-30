#!/usr/bin/env bash
# Task 3: the BR2_EXTERNAL tree is well-formed.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

assert_file os/buildroot/external.desc
assert_file os/buildroot/external.mk
assert_file os/buildroot/Config.in

assert_grep os/buildroot/external.desc '^name: *NEXIQ$' 'external name is NEXIQ'
assert_grep os/buildroot/external.desc '^desc:' 'external has a description'

assert_grep os/buildroot/external.mk 'BR2_EXTERNAL_NEXIQ_PATH' 'external.mk uses BR2_EXTERNAL_NEXIQ_PATH'
assert_grep os/buildroot/external.mk 'package/\*/\*\.mk' 'external.mk wildcard-includes package mk files'

assert_grep os/buildroot/Config.in 'BR2_EXTERNAL_NEXIQ_PATH' 'Config.in uses BR2_EXTERNAL_NEXIQ_PATH'

finish
