#!/usr/bin/env bash
# Prebuilt Flutter engine package.
#
# The whole point of this package is to avoid Buildroot's flutter-engine, which
# builds the engine from source at Chromium scale. The risk it introduces in
# exchange is version drift: the AOT snapshot format and embedder ABI are locked
# to an exact engine revision, so if the engine and the Flutter SDK disagree the
# image builds cleanly and the player dies at runtime. These assertions exist to
# make that drift visible in CI rather than on a device.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

P=os/buildroot/package/nexiq-flutter-engine-bin
M=$P/nexiq-flutter-engine-bin.mk
H=$P/nexiq-flutter-engine-bin.hash
C=$P/Config.in

assert_file "$M"
assert_file "$H"
assert_file "$C"

# The pinned engine revision, and the SDK version it belongs to. These two are a
# pair: changing one without the other is the failure mode this guards.
ENGINE_SHA=18b71d647a292a980abb405ac7d16fe1f0b20434
SDK_VERSION=3.29.2
assert_grep "$M" "NEXIQ_FLUTTER_ENGINE_BIN_VERSION = ${ENGINE_SHA}" 'engine revision pinned'
assert_grep "$M" "${SDK_VERSION}" 'the Flutter SDK version it belongs to is recorded'
assert_grep "$M" 'bin/internal/engine.version' 'records HOW the pairing was derived'
assert_grep "$H" "${ENGINE_SHA}" 'hash file names the same engine revision'

# Buildroot fails hard on a missing hash, so every selectable combination must be
# listed or choosing it is a build error rather than a fallback.
for a in engine-aarch64-generic-release engine-pi3-64-release engine-pi4-64-release \
         universal gen-snapshot-Linux-X64-aarch64-generic-release \
         gen-snapshot-Linux-ARM64-aarch64-generic-release; do
  assert_grep "$H" "  ${a}\.tar\.xz\$" "hash present: ${a}"
done
# The staging step installs gen_snapshot for nexiq-player's AOT compile. It only
# runs when INSTALL_STAGING is set; without it the hook is silently skipped.
assert_grep "$M" '^NEXIQ_FLUTTER_ENGINE_BIN_INSTALL_STAGING = YES$' 'staging install enabled (gen_snapshot hook runs)'

n=$(grep -c '^sha256' "$H")
[ "$n" -eq 6 ] && pass "6 hashes, one per selectable variant" || fail "expected 6 hashes, found $n"

# CPU variants must match the asset names the release actually publishes.
assert_grep "$M" 'NEXIQ_FLUTTER_ENGINE_BIN_CPU = pi3-64'          'pi3-64 variant'
assert_grep "$M" 'NEXIQ_FLUTTER_ENGINE_BIN_CPU = pi4-64'          'pi4-64 variant'
assert_grep "$M" 'NEXIQ_FLUTTER_ENGINE_BIN_CPU = aarch64-generic' 'generic variant'

# gen_snapshot runs on the build host, so it is chosen by HOST arch, not target.
assert_grep "$M" 'HOSTARCH'          'host gen_snapshot selected by host architecture'
assert_grep "$M" 'Linux-ARM64'       'ARM64 host supported (native AOT on Apple Silicon)'
assert_grep "$M" 'Linux-X64'         'x86_64 host supported'

# Install paths must mirror Buildroot's flutter-engine so nexiq-player's bundle
# layout and its icudtl.dat symlink keep working unchanged.
assert_grep "$M" 'usr/lib/libflutter_engine\.so'                  'engine installed to /usr/lib'
assert_grep "$M" 'usr/share/flutter/.*/data/icudtl\.dat'          'icudtl.dat in the expected layout'
assert_grep "$M" 'HOST_DIR)/bin/flutter_gen_snapshot'             'gen_snapshot installed under the name flutter-engine uses'

assert_grep "$C" 'config BR2_PACKAGE_NEXIQ_FLUTTER_ENGINE_BIN'    'package symbol declared'
assert_grep "$C" 'depends on BR2_aarch64'                         'ARM64 only'
assert_grep os/buildroot/Config.in 'nexiq-flutter-engine-bin'     'wired into the external tree menu'


# --- the embedder that consumes it ------------------------------------------
# Upstream flutter-pi selects the from-source engine and kconfig cannot decline a
# select, so the package has to be replaced rather than configured.
FP=os/buildroot/package/nexiq-flutter-pi
assert_file "$FP/Config.in"
assert_file "$FP/nexiq-flutter-pi.mk"
assert_grep "$FP/nexiq-flutter-pi.mk" 'nexiq-flutter-engine-bin' 'flutter-pi depends on the prebuilt engine'
assert_no_grep "$FP/nexiq-flutter-pi.mk" 'DEPENDENCIES.*[^-]flutter-engine$' 'does not pull the from-source engine'
assert_grep "$FP/nexiq-flutter-pi.mk" 'FILESYSTEM_LAYOUT=meta-flutter' 'same bundle layout as upstream'
assert_grep "$FP/Config.in" 'depends on BR2_PACKAGE_NEXIQ_FLUTTER_ENGINE_BIN' 'gated on the prebuilt engine'

# --- the player must work with EITHER embedder ------------------------------
PM=os/buildroot/package/nexiq-player/nexiq-player.mk
assert_grep "$PM" 'BR2_PACKAGE_NEXIQ_FLUTTER_PI'  'player picks its deps from the chosen embedder'
assert_grep "$PM" 'NEXIQ_PLAYER_GEN_SNAPSHOT'     'host AOT compiler resolved via a fallback'
assert_no_grep "$PM" 'or \(NEXIQ_PLAYER_RUNTIME_MODE)' 'no self-referential variable definition'
assert_grep os/buildroot/package/nexiq-player/Config.in 'BR2_PACKAGE_FLUTTER_PI \|\| BR2_PACKAGE_NEXIQ_FLUTTER_PI' 'player accepts either embedder'

# --- a ready-to-build configuration -----------------------------------------
PF=os/buildroot/configs/nexiq_rpi3_64_prebuilt.fragment
assert_file "$PF"
assert_grep "$PF" '^# BR2_PACKAGE_FLUTTER_PI is not set$' 'prebuilt variant disables the from-source embedder'
assert_grep "$PF" '^BR2_PACKAGE_NEXIQ_FLUTTER_PI=y$'      'prebuilt variant enables the replacement'
assert_grep "$PF" 'CPU_PI3=y'                            'prebuilt variant picks the Pi 3 engine build'

finish
