#!/usr/bin/env bash
# Release channels, flavours and build identity. Runs the real post-build.sh
# against a scratch target directory, so what is asserted is what an image gets.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

B=os/buildroot/board/nexiq/common
POST="$B/post-build.sh"

# --- channels: one cloud per channel, never the legacy hardcoded URL ---------
for c in dev beta stable; do
  assert_file "$B/channels/$c.env"
  assert_grep "$B/channels/$c.env" "^NEXIQ_CHANNEL=$c$" "$c channel names itself"
  assert_grep "$B/channels/$c.env" '^NEXIQ_CLOUD_URL=wss://devices\.[a-z0-9.-]+/v1/connect$' "$c channel has a wss device URL"
done
assert_grep "$B/channels/stable.env" 'wss://devices\.nexiqcloud\.com/' 'stable talks to production'
U="$B/rootfs-overlay/usr/lib/systemd/system/nexiqd.service"
assert_grep "$U" '^EnvironmentFile=/usr/lib/nexiq/channel.env$' 'nexiqd reads the channel file'
assert_no_grep "$U" 'NEXIQ_CLOUD_URL=' 'no cloud URL hardcoded in the unit'

# --- build.sh refuses unsafe combinations before starting a container --------
out="$(NEXIQ_CHANNEL=stable NEXIQ_FLAVOR=development bash os/docker/build.sh rpi4_64_prebuilt 2>&1)"
case "$out" in *"stable images are release flavour"*) pass 'stable + development refused' ;; *) fail "stable + development accepted: $out" ;; esac
out="$(NEXIQ_CHANNEL=local bash os/docker/build.sh rpi4_64_prebuilt 2>&1)"
case "$out" in *"NEXIQ_LOCAL_CLOUD_URL"*) pass 'local without a cloud URL refused' ;; *) fail "local without a URL accepted: $out" ;; esac
out="$(NEXIQ_CHANNEL=local NEXIQ_FLAVOR=release NEXIQ_LOCAL_CLOUD_URL=ws://192.168.1.12:8787/v1/connect bash os/docker/build.sh rpi4_64_prebuilt 2>&1)"
case "$out" in *"local images are development flavour"*) pass 'local + release refused' ;; *) fail "local + release accepted: $out" ;; esac
out="$(NEXIQ_CHANNEL=prod bash os/docker/build.sh rpi4_64_prebuilt 2>&1)"
case "$out" in *"NEXIQ_CHANNEL must be"*) pass 'unknown channel refused' ;; *) fail "unknown channel accepted: $out" ;; esac

# --- post-build against a scratch target ------------------------------------
scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
mk_target() {
  local t="$scratch/target" bin="$scratch/images"
  rm -rf "$t" "$bin"
  mkdir -p "$t/etc" "$bin"
  cp -r "$B/rootfs-overlay/." "$t/"
  : > "$t/usr/lib/systemd/system/NetworkManager.service"
  printf 'root:x:0:0:99999:7:::\nnexiq:!:0:0:99999:7:::\n' > "$t/etc/shadow"
  : > "$bin/Image"
}
run_post() { # env assignments...
  mk_target
  env "$@" BINARIES_DIR="$scratch/images" NEXIQ_BOARD=rpi4_64_prebuilt bash "$POST" "$scratch/target" >/dev/null 2>"$scratch/err"
}

T="$scratch/target"
# A release image needs the production keyring (os/rauc/release/keyring.pem,
# from the root ceremony). It is not in the repository: stand one in.
printf 'test production keyring\n' > "$scratch/release-keyring.pem"
if run_post NEXIQ_CHANNEL=stable NEXIQ_FLAVOR=release NEXIQ_OS_VERSION=1.4.0 NEXIQ_GIT_SHA=abc123 \
  NEXIQ_RELEASE_KEYRING="$scratch/release-keyring.pem"; then
  pass 'post-build runs for a stable release image'
  assert_grep "$T/usr/lib/nexiq/channel.env" '^NEXIQ_CHANNEL=stable$' 'channel file installed'
  assert_grep "$T/usr/lib/os-release" '^VERSION_ID="1\.4\.0"$' 'version stamped'
  assert_grep "$T/usr/lib/os-release" '^BUILD_ID="abc123"$' 'git revision stamped'
  assert_grep "$T/usr/lib/os-release" '^VARIANT_ID=release$' 'flavour stamped'
  assert_grep "$T/usr/lib/os-release" '^NEXIQ_BOARD=rpi4_64_prebuilt$' 'board stamped'
  assert_grep "$T/etc/shadow" '^root:\*:' 'release: root is locked'
  assert_grep "$T/etc/shadow" '^nexiq:!:' 'other accounts untouched'
  for g in serial-getty@ getty@; do
    if [ "$(readlink "$T/etc/systemd/system/${g}.service")" = /dev/null ]; then
      pass "release: ${g} masked"
    else
      fail "release: ${g} is not masked"
    fi
  done
else
  fail "post-build failed for a release image: $(cat "$scratch/err")"
fi

# A release image never falls back to the development keyring.
if run_post NEXIQ_FLAVOR=release NEXIQ_RELEASE_KEYRING="$scratch/missing.pem"; then
  fail 'a release image was built without the production keyring'
else
  grep -q 'root ceremony' "$scratch/err" && pass 'release without the production keyring refused' \
    || fail "release without a keyring failed for another reason: $(cat "$scratch/err")"
fi

# The same tree rebuilt as development undoes the release lockdown.
run_post NEXIQ_FLAVOR=release NEXIQ_RELEASE_KEYRING="$scratch/release-keyring.pem"
env BINARIES_DIR="$scratch/images" NEXIQ_FLAVOR=development bash "$POST" "$T" >/dev/null 2>&1
assert_grep "$T/etc/shadow" '^root::' 'development: root may log in on the console'
if [ -e "$T/etc/systemd/system/serial-getty@.service" ]; then fail 'development: serial getty still masked'; else pass 'development: serial getty unmasked'; fi
assert_grep "$T/usr/lib/os-release" '^VERSION_ID="0\.0\.0-dev"$' 'unversioned builds say so'
assert_grep "$T/usr/lib/nexiq/channel.env" '^NEXIQ_CHANNEL=dev$' 'channel defaults to dev'

# The local channel: a development image pointed at a cloud on the LAN, for
# testing setup end to end against `task dev:cloud`. Never a release.
if run_post NEXIQ_CHANNEL=local NEXIQ_LOCAL_CLOUD_URL=ws://192.168.1.12:8787/v1/connect; then
  pass 'post-build runs for a local image'
  assert_grep "$T/usr/lib/nexiq/channel.env" '^NEXIQ_CHANNEL=local$' 'local: channel named'
  assert_grep "$T/usr/lib/nexiq/channel.env" '^NEXIQ_CLOUD_URL=ws://192\.168\.1\.12:8787/v1/connect$' 'local: the given cloud'
  assert_grep "$T/usr/lib/nexiq/channel.env" '^NEXIQ_ALLOW_INSECURE=1$' 'local: plain ws allowed'
else
  fail "post-build failed for a local image: $(cat "$scratch/err")"
fi
if run_post NEXIQ_CHANNEL=local NEXIQ_LOCAL_CLOUD_URL=wss://devices.example.test/v1/connect; then
  assert_no_grep "$T/usr/lib/nexiq/channel.env" 'ALLOW_INSECURE' 'local over wss: no insecure'
else
  fail "post-build failed for a local wss image: $(cat "$scratch/err")"
fi
if run_post NEXIQ_CHANNEL=local; then fail 'a local image without a URL was built'; else pass 'post-build refuses local without a URL'; fi
if run_post NEXIQ_CHANNEL=local NEXIQ_LOCAL_CLOUD_URL='ws://x/v1/connect
NEXIQ_CHANNEL=stable'; then fail 'a malformed local URL was accepted'; else pass 'post-build refuses a malformed local URL'; fi
if run_post NEXIQ_CHANNEL=local NEXIQ_FLAVOR=release NEXIQ_LOCAL_CLOUD_URL=ws://192.168.1.12:8787/v1/connect \
  NEXIQ_RELEASE_KEYRING="$scratch/release-keyring.pem"; then
  fail 'a release image was pointed at a local cloud'
else
  pass 'post-build refuses a local release image'
fi

if run_post NEXIQ_CHANNEL=nightly; then fail 'an unknown channel was accepted'; else pass 'post-build refuses an unknown channel'; fi
if run_post NEXIQ_FLAVOR=debug; then fail 'an unknown flavour was accepted'; else pass 'post-build refuses an unknown flavour'; fi

# --- production variants: the prebuilt engine on every board ----------------
C=os/buildroot/configs
for b in rpi3_64 rpizero2w_64 rpi4_64 rpi5; do
  d="$C/nexiq_${b}_prebuilt_defconfig"
  f="$C/nexiq_${b}_prebuilt.fragment"
  assert_file "$d"
  assert_grep "$d" '^BR2_PACKAGE_NEXIQ_FLUTTER_PI=y$' "${b}_prebuilt uses the prebuilt-engine embedder"
  assert_no_grep "$d" '^BR2_PACKAGE_FLUTTER_PI=y$' "${b}_prebuilt does not build the engine from source"
  assert_grep "$d" '^BR2_PACKAGE_NEXIQD=y$' "${b}_prebuilt has nexiqd"
  want="$(cat "$C/nexiq_common.fragment" "$f" | sha256sum | cut -d' ' -f1)"
  if [ "$want" = "$(cat "$C/.nexiq_${b}_prebuilt.fragment-sha256" 2>/dev/null)" ]; then
    pass "${b}_prebuilt defconfig is current with its fragments"
  else
    fail "${b}_prebuilt defconfig is STALE - rerun os/docker/gen-defconfigs.sh ${b}_prebuilt"
  fi
done
assert_grep "$C/nexiq_rpi4_64_prebuilt.fragment" 'CPU_PI4=y' 'Pi 4 gets the pi4-64 engine'
assert_grep "$C/nexiq_rpizero2w_64_prebuilt.fragment" 'CPU_PI3=y' 'Zero 2 W gets the pi3-64 engine'
# The Pi 5 prebuilt fragment repeats nexiq_rpi5.fragment's overrides.
while IFS= read -r line; do
  case "$line" in BR2_*) assert_grep "$C/nexiq_rpi5_prebuilt.fragment" "^$(printf '%s' "$line" | sed 's/[][\.*^$()|+?{}]/\\&/g')$" "rpi5_prebuilt keeps ${line%%=*}" ;; esac
done < "$C/nexiq_rpi5.fragment"
assert_grep "$C/nexiq_rpi5_prebuilt_defconfig" 'BR2_TARGET_GENERIC_GETTY_PORT="ttyAMA10"' 'rpi5_prebuilt console on the debug UART'

finish
