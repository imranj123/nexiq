#!/usr/bin/env bash
# Task 7: the Flutter player is packaged the way Buildroot builds Flutter apps.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

C=os/buildroot/package/nexiq-player/Config.in
M=os/buildroot/package/nexiq-player/nexiq-player.mk
S=os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-player.service
PB=os/buildroot/board/nexiq/common/post-build.sh

assert_file "$C"
assert_file "$M"
assert_file "$S"

assert_grep "$C" 'config BR2_PACKAGE_NEXIQ_PLAYER' 'package symbol declared'
assert_grep "$C" 'BR2_PACKAGE_FLUTTER_PI'          'depends on flutter-pi'
# Both embedders are acceptable; assert the prebuilt one is actually offered.
assert_grep "$C" 'BR2_PACKAGE_NEXIQ_FLUTTER_PI' 'accepts the prebuilt-engine embedder too'

# Must follow the upstream Flutter app build pattern (verified against
# Buildroot 2026.02's flutter-engine.mk and flutter-sdk-bin.mk).
assert_grep "$M" 'HOST_FLUTTER_SDK_BIN_FLUTTER'    'uses the host Flutter SDK'
assert_grep "$M" 'build bundle'                    'runs flutter build bundle'
assert_grep "$M" 'HOST_FLUTTER_SDK_BIN_DART_BIN'   'compiles the dill with dart'
assert_grep "$M" 'FLUTTER_ENGINE_GEN_SNAPSHOT'     'AOT-compiles with gen_snapshot'
assert_grep "$M" 'app-aot-elf'                     'produces an AOT ELF snapshot'
assert_grep "$M" 'libapp\.so'                      'produces libapp.so'
assert_grep "$M" 'FLUTTER_ENGINE_RUNTIME_MODE'     'installs under the engine runtime mode'
assert_grep "$M" 'usr/share/flutter'               'installs to the meta-flutter layout path'
assert_grep "$M" 'icudtl\.dat'                     'links icudtl.dat into the bundle'
assert_grep "$M" 'libflutter_engine\.so'           'links the engine into the bundle'
assert_grep "$M" 'kernel_blob\.bin'                'truncates kernel_blob.bin for AOT release'
assert_grep "$M" 'NEXIQ_PLAYER_PKG_NAME = nexiq_player' 'package name matches pubspec name'

# The player source contract the pattern depends on.
assert_grep player/pubspec.yaml '^name: nexiq_player$' 'pubspec name is nexiq_player'
assert_file player/lib/main.dart
for f in player/pubspec.yaml player/lib/main.dart; do
  if git ls-files --error-unmatch "$f" >/dev/null 2>&1; then pass "$f is tracked"; else fail "$f is NOT tracked"; fi
done

# Unit contract: the old /opt/nexiq/player path is gone.
assert_grep "$S" 'flutter-pi'                      'unit runs flutter-pi'
assert_grep "$S" '/usr/share/flutter/nexiq_player' 'unit points at the meta-flutter bundle path'
assert_no_grep "$S" '/opt/nexiq/player'            'no reference to the removed bundle path'
assert_grep "$S" 'After=nexiqd\.service'           'starts after the daemon'
assert_grep "$S" 'ConditionPathExists=/dev/dri/card0' 'refuses to crash-loop without a DRM device'

assert_grep "$PB" 'enable_unit nexiq-player\.service' 'post-build enables nexiq-player.service'
# Video: the Pi's hardware H.264 decoder first. FFmpeg's avdec_h264 outranks
# it by default, and its frames (system memory) can't be handed to VC4: every
# frame on a Pi 3 was dropped ("Couldn't create GBM BO"), and the TV stayed blank.
assert_grep "$S" '^Environment=GST_PLUGIN_FEATURE_RANK=v4l2h264dec:MAX,avdec_h264:NONE$' 'the player decodes H.264 in hardware only'


# Video on a Pi 3: flutter-pi copies a non-dmabuf frame into a GBM BO one row
# as wide as the frame is long, past VC4's 2048 limit, and dropped every frame.
FP=os/buildroot/package/nexiq-flutter-pi/0002-video-copy-frames-into-a-bo-vc4-can-allocate.patch
assert_file "$FP"
assert_grep "$FP" '^\+#define COPY_BO_WIDTH 2048u$' 'frames are copied into BOs VC4 can allocate'
assert_grep "$FP" 'stride != COPY_BO_WIDTH' 'a BO with another pitch is refused, not drawn wrong'

# v4l2h264dec never matched flutter-pi's "v4l2video*dec" check, so its frames
# stayed system memory and were copied. A 1080p clip then froze. The ISP path
# needs dmabuf mode, late frames must be dropped, and the texture sampled linear.
FP3=os/buildroot/package/nexiq-flutter-pi/0003-video-dmabuf-linear-sample.patch
assert_file "$FP3"
assert_grep "$FP3" 'v4l2h264dec' 'the Pi decoder is switched to dmabuf, not only v4l2videodec'
assert_grep "$FP3" 'gst_app_sink_set_drop\(GST_APP_SINK\(sink\), TRUE\)' 'a late frame is dropped instead of freezing the picture'
assert_grep "$FP3" 'GL_TEXTURE_MAG_FILTER, GL_LINEAR' 'a scaled frame is sampled linearly'

# The hardware H.264 decoder (v4l2h264dec) exists only if the v4l2 plugin
# probes its devices when it loads: without it a Pi 3 had "No decoder
# available for type video/x-h264" and decoded in software, or not at all.
assert_grep os/buildroot/configs/nexiq_common.fragment '^BR2_PACKAGE_GST1_PLUGINS_GOOD_PLUGIN_V4L2_PROBE=y$' 'the v4l2 plugin registers the hardware decoders'
for d in $(grep -l '^BR2_PACKAGE_GST1_PLUGINS_GOOD_PLUGIN_V4L2=y$' os/buildroot/configs/*_defconfig); do
  assert_grep "$d" '^BR2_PACKAGE_GST1_PLUGINS_GOOD_PLUGIN_V4L2_PROBE=y$' "$(basename "$d") probes v4l2 decoders"
done

finish
