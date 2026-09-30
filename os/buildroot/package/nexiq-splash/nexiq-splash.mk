################################################################################
#
# nexiq-splash — the Linux stage of the NEXIQ boot screen
#
# Source: package/nexiq-splash/src. Assets: assets/brand/boot-splash*, made by
# assets/brand/boot-splash/make-boot-splash.sh and committed as PNG; they are
# converted to PPM here (ImageMagick is part of the build container, see
# os/docker/Dockerfile — post-image.sh relies on it the same way).
#
################################################################################

NEXIQ_SPLASH_VERSION = 1.0.0
NEXIQ_SPLASH_SITE = $(BR2_EXTERNAL_NEXIQ_PATH)/package/nexiq-splash/src
NEXIQ_SPLASH_SITE_METHOD = local
NEXIQ_SPLASH_LICENSE = Proprietary

NEXIQ_SPLASH_ASSETS = $(NEXIQ_REPO_ROOT)/assets/brand
NEXIQ_SPLASH_FILES = $(BR2_EXTERNAL_NEXIQ_PATH)/package/nexiq-splash/files
NEXIQ_SPLASH_DATA = $(TARGET_DIR)/usr/share/nexiq/splash

define NEXIQ_SPLASH_BUILD_CMDS
	$(TARGET_CC) $(TARGET_CFLAGS) $(TARGET_LDFLAGS) -O2 -Wall -Wextra \
		-o $(@D)/nexiq-splash $(@D)/nexiq-splash.c -lm
endef

define NEXIQ_SPLASH_INSTALL_TARGET_CMDS
	$(INSTALL) -D -m 0755 $(@D)/nexiq-splash $(TARGET_DIR)/usr/bin/nexiq-splash
	$(INSTALL) -d -m 0755 $(NEXIQ_SPLASH_DATA)
	convert $(NEXIQ_SPLASH_ASSETS)/boot-splash.png ppm:$(NEXIQ_SPLASH_DATA)/base.ppm
	convert $(NEXIQ_SPLASH_ASSETS)/boot-splash/bar-full.png ppm:$(NEXIQ_SPLASH_DATA)/bar-full.ppm
	convert $(NEXIQ_SPLASH_ASSETS)/boot-splash/bar-cap.png ppm:$(NEXIQ_SPLASH_DATA)/bar-cap.ppm
	$(INSTALL) -m 0644 $(NEXIQ_SPLASH_ASSETS)/boot-splash/geometry.env $(NEXIQ_SPLASH_DATA)/
	$(INSTALL) -D -m 0644 $(NEXIQ_SPLASH_FILES)/nexiq-splash.service \
		$(TARGET_DIR)/usr/lib/systemd/system/nexiq-splash.service
	$(INSTALL) -D -m 0644 $(NEXIQ_SPLASH_FILES)/nexiq-splash-done.service \
		$(TARGET_DIR)/usr/lib/systemd/system/nexiq-splash-done.service
	$(INSTALL) -D -m 0644 $(NEXIQ_SPLASH_FILES)/nexiq-splash-shutdown.service \
		$(TARGET_DIR)/usr/lib/systemd/system/nexiq-splash-shutdown.service
	$(INSTALL) -D -m 0644 $(NEXIQ_SPLASH_FILES)/70-nexiq-splash.rules \
		$(TARGET_DIR)/usr/lib/udev/rules.d/70-nexiq-splash.rules
endef

$(eval $(generic-package))
