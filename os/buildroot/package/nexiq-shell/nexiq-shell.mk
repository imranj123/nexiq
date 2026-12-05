################################################################################
#
# nexiq-shell — NEXIQ OS 1's system interface, built from shell/
#
################################################################################

NEXIQ_SHELL_VERSION = 1.0.0
NEXIQ_SHELL_SITE = $(NEXIQ_REPO_ROOT)/shell
NEXIQ_SHELL_SITE_METHOD = local
# A developer's build tree in the source would be copied in for nothing.
NEXIQ_SHELL_OVERRIDE_SRCDIR_RSYNC_EXCLUSIONS = --exclude build
NEXIQ_SHELL_LICENSE = Proprietary, OFL-1.1 (Inter and Noto)
NEXIQ_SHELL_LICENSE_FILES = assets/fonts/LICENSE-Inter.txt assets/fonts/LICENSE-NotoSansArabic.txt \
	assets/fonts/LICENSE-NotoSansJP.txt
NEXIQ_SHELL_DEPENDENCIES = mesa3d libdrm freetype harfbuzz jpeg libpng webp lcms2 json-for-modern-cpp \
	libcurl gstreamer1 gst1-plugins-base

# The device preset (shell/CMakePresets.json): DRM/KMS for the shell, EGL
# surfaceless for nexiq-content, no tests, assets from /usr/share/nexiq-shell.
# nexiq-preview is built for development images; post-build removes it from a
# release image (os/AGENTS.md).
NEXIQ_SHELL_CONF_OPTS = \
	-DNEXIQ_DRM=ON \
	-DNEXIQ_WINDOW=OFF \
	-DNEXIQ_HEADLESS=ON \
	-DNEXIQ_TESTS=OFF \
	-DNEXIQ_PREVIEW=ON \
	-DNEXIQ_ASSET_DIR=/usr/share/nexiq-shell

ifeq ($(BR2_PACKAGE_NEXIQ_SHELL_RHEA_PROOF),y)
NEXIQ_SHELL_CONF_OPTS += -DNEXIQ_RHEA_SETTINGS=ON
NEXIQ_SHELL_LICENSE += , Apache-2.0 (Rhea and Roboto), MIT (stb), OFL-1.1 (Roboto Mono)
NEXIQ_SHELL_LICENSE_FILES += third_party/rhea/LICENSE third_party/rhea/NOTICE \
	third_party/rhea/third_party/stb/LICENSE third_party/rhea/third_party/roboto/LICENSE \
	third_party/rhea/third_party/roboto-mono/LICENSE
else
NEXIQ_SHELL_CONF_OPTS += -DNEXIQ_RHEA_SETTINGS=OFF
endif

# Content can read completed media and use decoder/render devices, but cannot
# traverse nexiqd's private runtime directory or read its 0600 credentials.
define NEXIQ_SHELL_USERS
	nexiq-content -1 nexiq-content -1 * - - nexiq,video,render NEXIQ content renderer
endef

define NEXIQ_SHELL_INSTALL_INIT_SYSTEMD
	$(INSTALL) -D -m 0644 $(BR2_EXTERNAL_NEXIQ_PATH)/package/nexiq-shell/nexiq-shell.service \
		$(TARGET_DIR)/usr/lib/systemd/system/nexiq-shell.service
	$(INSTALL) -D -m 0644 $(BR2_EXTERNAL_NEXIQ_PATH)/package/nexiq-shell/70-nexiq-shell.rules \
		$(TARGET_DIR)/usr/lib/udev/rules.d/70-nexiq-shell.rules
endef

$(eval $(cmake-package))
