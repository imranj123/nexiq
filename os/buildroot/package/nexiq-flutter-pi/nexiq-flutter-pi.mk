################################################################################
#
# nexiq-flutter-pi — flutter-pi against the prebuilt Flutter engine
#
# Mirrors Buildroot's flutter-pi package, including FILESYSTEM_LAYOUT=meta-flutter
# so the bundle layout nexiq-player installs to is unchanged. The single
# difference is the dependency: nexiq-flutter-engine-bin instead of
# flutter-engine. Upstream's Config.in selects the from-source engine and kconfig
# offers no way to decline a select, so replacing the package is the only route.
#
# Version tracks the revision Buildroot 2026.02 pins for flutter-pi, so the
# embedder and the engine ABI stay a matched pair.
#
################################################################################

NEXIQ_FLUTTER_PI_VERSION = af8c8d66c5f40a6aaf366882bb9ca525be9c600a
NEXIQ_FLUTTER_PI_SITE = https://github.com/ardera/flutter-pi.git
NEXIQ_FLUTTER_PI_SITE_METHOD = git
NEXIQ_FLUTTER_PI_LICENSE = MIT
NEXIQ_FLUTTER_PI_LICENSE_FILES = LICENSE

NEXIQ_FLUTTER_PI_DEPENDENCIES = \
	nexiq-flutter-engine-bin \
	libdrm \
	libinput \
	libxkbcommon \
	systemd \
	gstreamer1 \
	gst1-plugins-base

# Mirrors upstream flutter-pi's options, with its GStreamer video and audio
# player plugins on (the player's video, P8). ENABLE_SOFTWARE stays OFF: this
# appliance always has KMS via vc4-kms-v3d, and software rendering would hide a
# misconfigured overlay behind unusably slow output rather than failing loudly.
NEXIQ_FLUTTER_PI_CONF_OPTS = \
	-DDEBUG_DRM_PLANE_ALLOCATIONS=OFF \
	-DDUMP_ENGINE_LAYERS=OFF \
	-DENABLE_ASAN=OFF \
	-DENABLE_MTRACE=OFF \
	-DENABLE_SOFTWARE=OFF \
	-DENABLE_TESTS=OFF \
	-DENABLE_TSAN=OFF \
	-DENABLE_UBSAN=OFF \
	-DFILESYSTEM_LAYOUT=meta-flutter \
	-DLINT_EGL_HEADERS=OFF \
	-DTRY_BUILD_GSTREAMER_AUDIO_PLAYER_PLUGIN=OFF \
	-DTRY_BUILD_GSTREAMER_VIDEO_PLAYER_PLUGIN=OFF \
	-DTRY_ENABLE_OPENGL=OFF \
	-DTRY_ENABLE_SESSION_SWITCHING=OFF \
	-DTRY_ENABLE_VULKAN=OFF \
	-DVULKAN_DEBUG="OFF" \
	-DUSE_LEGACY_KMS=OFF \
	-DWARN_MISSING_FIELD_INITIALIZERS=OFF \
	-DBUILD_SENTRY_PLUGIN=OFF \
	-DENABLE_OPENGL=ON \
	-DENABLE_VULKAN=OFF \
	-DENABLE_SESSION_SWITCHING=OFF \
	-DBUILD_TEXT_INPUT_PLUGIN=ON \
	-DBUILD_RAW_KEYBOARD_PLUGIN=ON \
	-DBUILD_CHARSET_CONVERTER_PLUGIN=OFF \
	-DBUILD_GSTREAMER_AUDIO_PLAYER_PLUGIN=ON \
	-DBUILD_GSTREAMER_VIDEO_PLAYER_PLUGIN=ON

ifeq ($(BR2_ENABLE_LTO),y)
NEXIQ_FLUTTER_PI_CONF_OPTS += -DLTO=ON
else
NEXIQ_FLUTTER_PI_CONF_OPTS += -DLTO=OFF
endif

$(eval $(cmake-package))
