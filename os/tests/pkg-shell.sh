#!/usr/bin/env bash
# NEXIQ OS 1: the shell is packaged from shell/, owns the display from early
# boot, and U-Boot's splash is its own first frame (ADR 0025, plan Task 8).
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

P=os/buildroot/package/nexiq-shell
assert_file "$P/Config.in"
assert_file "$P/nexiq-shell.mk"
assert_grep os/buildroot/Config.in 'package/nexiq-shell/Config\.in' 'the shell package is offered'
assert_grep "$P/Config.in" 'config BR2_PACKAGE_NEXIQ_SHELL' 'package symbol declared'
assert_grep "$P/nexiq-shell.mk" 'NEXIQ_REPO_ROOT\)/shell' 'built from shell/ in this repository'
assert_grep "$P/nexiq-shell.mk" 'cmake-package' 'a CMake package'
for opt in 'NEXIQ_DRM=ON' 'NEXIQ_WINDOW=OFF' 'NEXIQ_HEADLESS=ON' 'NEXIQ_TESTS=OFF' 'NEXIQ_PREVIEW=ON'; do
  assert_grep "$P/nexiq-shell.mk" "$opt" "device build: $opt"
done
assert_grep "$P/nexiq-shell.mk" 'NEXIQ_ASSET_DIR=/usr/share/nexiq-shell' 'fonts and pictures from /usr/share'
assert_grep shell/CMakeLists.txt 'install\(DIRECTORY assets/ DESTINATION share/nexiq-shell PATTERN review EXCLUDE\)' 'the build installs the assets there'

S="$P/nexiq-shell.service"
assert_file "$S"
assert_grep "$S" '^DefaultDependencies=no$' 'starts in early boot'
assert_grep "$S" '^ExecStart=/usr/bin/nexiq-shell --hold-on-exit$' 'the app from the boot screen on, held on the way down'
assert_grep "$S" '^Restart=always$' 'comes back if it stops'
assert_grep "$S" '^StartLimitIntervalSec=0$' 'late HDMI detection does not permanently stop the shell'
assert_grep "$S" '^RestartSec=3$' 'waits between retries while HDMI is unavailable'
assert_grep "$S" '^WantedBy=sysinit\.target$' 'wanted from sysinit'
assert_grep "$S" 'GST_PLUGIN_FEATURE_RANK=v4l2h264dec:MAX,avdec_h264:NONE' 'hardware H.264 decoding first'
assert_grep "$P/70-nexiq-shell.rules" 'SUBSYSTEM=="drm".*nexiq-shell\.service' 'started when the DRM device appears'

PB=os/buildroot/board/nexiq/common/post-build.sh
assert_grep "$PB" 'enable_unit nexiq-shell\.service sysinit\.target' 'post-build enables the shell'
PI=os/buildroot/board/nexiq/common/post-image.sh
assert_grep "$PI" 'shell/assets/boot/splash-1920x1080\.png' "U-Boot's splash is the shell's first frame"
assert_file shell/assets/boot/splash-1920x1080.png
assert_grep "$PI" '\[ -n "\$OS1" \] && UBOOT_STEPS=""' 'no progress bar steps in OS 1'

# The preview: on development images only (shell/PREVIEW.md).
assert_grep "$PB" 'nexiq-shell\.service\.d' 'a drop-in starts the shell with its preview'
assert_grep "$PB" 'ExecStart=/usr/bin/nexiq-shell --hold-on-exit --preview-port 8091' 'the preview on port 8091'
assert_grep "$PB" '\[ "\$variant" = development \]' 'only on an interactive development image'
assert_grep "$PB" 'rm -f "\$\{TARGET_DIR\}/usr/bin/nexiq-preview"' 'a release image has no preview tool'
assert_grep "$PB" 'rm -f "\$\{PREVIEW_DROPIN_DIR\}/preview\.conf"' 'the drop-in is removed before each flavour decides (a reused tree)'

# The flavours, run: post-build's preview block on a scratch target tree.
T="$(mktemp -d)"
mkdir -p "$T/usr/bin" "$T/usr/share/nexiq-shell/review"
touch "$T/usr/bin/nexiq-shell" "$T/usr/bin/nexiq-preview" "$T/usr/share/nexiq-shell/review/screens.json"
chmod +x "$T/usr/bin/"*
block="$(sed -n '/^PREVIEW_DROPIN_DIR=/,/^fi$/p' "$PB")"
TARGET_DIR="$T" variant=development bash -c "$block"
assert_grep "$T/etc/systemd/system/nexiq-shell.service.d/preview.conf" '^ExecStart=$' 'development: the unit command is replaced'
[ -x "$T/usr/bin/nexiq-preview" ] && pass 'development: nexiq-preview stays' || fail 'development: nexiq-preview was removed'
assert_file "$T/usr/share/nexiq-shell/review/screens.json"
TARGET_DIR="$T" variant=local bash -c "$block"
[ ! -e "$T/usr/share/nexiq-shell/review" ] && pass 'local removes the review pack' || fail 'local kept the review pack'
[ ! -e "$T/etc/systemd/system/nexiq-shell.service.d" ] && pass 'local, on the same tree: no drop-in' || fail 'local: the preview drop-in survived'
[ ! -e "$T/usr/bin/nexiq-preview" ] && pass 'local: no nexiq-preview' || fail 'local: nexiq-preview survived'
mkdir -p "$T/usr/share/nexiq-shell/review"
touch "$T/usr/bin/nexiq-preview" "$T/usr/share/nexiq-shell/review/screens.json"
chmod +x "$T/usr/bin/nexiq-preview"
TARGET_DIR="$T" variant=development bash -c "$block"
TARGET_DIR="$T" variant=release bash -c "$block"
[ ! -e "$T/usr/share/nexiq-shell/review" ] && pass 'release removes the review pack' || fail 'release kept the review pack'
[ ! -e "$T/etc/systemd/system/nexiq-shell.service.d" ] && pass 'release, on the same tree: no drop-in' || fail 'release: the preview drop-in survived'
[ ! -e "$T/usr/bin/nexiq-preview" ] && pass 'release: no nexiq-preview' || fail 'release: nexiq-preview survived'
rm -rf "$T"

assert_grep os/buildroot/package/nexiq-shell/nexiq-shell.service '^RuntimeDirectory=nexiq-shell$' 'the shell has a runtime directory for its boot marks'
assert_grep os/buildroot/package/nexiq-shell/nexiq-shell.service '^RuntimeDirectoryPreserve=yes$' 'which a restart keeps, so a boot keeps its first marks'
finish
