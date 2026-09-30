#!/usr/bin/env bash
# Task 2: the build wrapper exists and refuses non-Linux-native build dirs.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

assert_file os/docker/Dockerfile
assert_file os/docker/build.sh
assert_file os/README.md

assert_grep os/docker/build.sh '^BUILDROOT_VERSION=2026\.02\.[0-9]+$' 'Buildroot is pinned to a 2026.02 LTS point release'
assert_grep os/docker/build.sh '^BUILDROOT_COMMIT=[0-9a-f]{40}$' 'Buildroot is pinned to a commit, not just a tag'
assert_grep os/docker/build.sh 'refusing to build' 'build.sh refuses a Buildroot tree that is not the pinned commit'
assert_grep os/docker/gen-defconfigs.sh 'refusing to generate' 'gen-defconfigs.sh refuses a tree that is not the pinned commit'
for v in BUILDROOT_VERSION BUILDROOT_COMMIT; do
  a="$(grep -E "^${v}=" os/docker/build.sh)"
  b="$(grep -E "^${v}=" os/docker/gen-defconfigs.sh)"
  if [ -n "$a" ] && [ "$a" = "$b" ]; then
    pass "build.sh and gen-defconfigs.sh agree on ${v}"
  else
    fail "build.sh (${a}) and gen-defconfigs.sh (${b}) disagree on ${v}"
  fi
done

# nexiqd is compiled by Buildroot's host Go, so its go directive must not
# exceed that toolchain (2026.02.3 ships Go 1.26.3).
gomod_go="$(sed -n 's/^go \([0-9.]*\)$/\1/p' daemon/go.mod)"
case "$gomod_go" in
  1.2[0-6]|1.2[0-6].*) pass "daemon/go.mod go ${gomod_go} is buildable by Buildroot's host Go 1.26.3" ;;
  *) fail "daemon/go.mod go ${gomod_go} exceeds Buildroot's host Go 1.26.3" ;;
esac
assert_grep os/docker/build.sh 'nexiq-br-' 'build.sh uses a named volume per board'
assert_grep os/docker/build.sh '/repo:ro' 'repo is mounted read-only'
assert_grep os/docker/build.sh 'rpi3_64|rpizero2w_64|rpi4_64|rpi5' 'build.sh validates the board argument'

# Disk is scarce on the build host: the multi-GB download cache must be shared
# across boards rather than duplicated per board.
assert_grep os/docker/build.sh 'nexiq-br-dl' 'download cache is a shared volume'
assert_grep os/docker/build.sh 'BR2_DL_DIR' 'BR2_DL_DIR points at the shared cache'

assert_grep os/docker/build.sh 'MSYS_NO_PATHCONV' 'build.sh disables MSYS path conversion (Git Bash on Windows)'

if grep -qE 'BR_WORKDIR|refuse|bind mount' os/docker/build.sh; then
  pass 'build.sh documents/enforces the Linux-native volume rule'
else
  fail 'build.sh has no Linux-native volume guard'
fi

for p in build-essential bc rsync cpio unzip file wget python3 bzip2 git; do
  assert_grep os/docker/Dockerfile "$p" "Dockerfile installs $p"
done

if [ -x os/docker/build.sh ]; then pass 'build.sh is executable'; else fail 'build.sh is not executable'; fi

out=$(bash os/docker/build.sh bogus_board 2>&1)
if printf '%s' "$out" | grep -qiE 'unknown board|usage'; then
  pass 'unknown board is rejected'
else
  fail "unknown board was not rejected (got: $out)"
fi

finish
