################################################################################
#
# nexiq-player — NEXIQ signage Flutter application
#
# Follows Buildroot's Flutter application pattern (see
# package/flutter-packages/flutter-animations-example). The app is AOT-compiled
# on the host with gen_snapshot into libapp.so, then installed in the
# meta-flutter layout: <prefix>/lib/libapp.so and <prefix>/data/flutter_assets.
#
# That layout is required, not a preference: Buildroot builds flutter-pi with
# FILESYSTEM_LAYOUT=meta-flutter, so the old
# "flutter-pi /opt/nexiq/player" invocation no longer applies.
#
################################################################################

NEXIQ_PLAYER_VERSION = 1.0.0
NEXIQ_PLAYER_SITE = $(NEXIQ_REPO_ROOT)/player
NEXIQ_PLAYER_SITE_METHOD = local
# Local builds leave .dart_tool (a package_config pointing at that machine's
# Flutter SDK) and build/ in the source. Copying them in makes a `-rebuild`,
# which skips configure's `flutter clean && pub get`, compile against paths
# that don't exist here.
NEXIQ_PLAYER_OVERRIDE_SRCDIR_RSYNC_EXCLUSIONS = --exclude .dart_tool --exclude build
NEXIQ_PLAYER_LICENSE = Proprietary

# Either embedder works. The prebuilt-engine variant is preferred: upstream's
# flutter-engine compiles the engine from source at Chromium scale.
NEXIQ_PLAYER_DEPENDENCIES = host-flutter-sdk-bin
ifeq ($(BR2_PACKAGE_NEXIQ_FLUTTER_PI),y)
NEXIQ_PLAYER_DEPENDENCIES += nexiq-flutter-engine-bin nexiq-flutter-pi
else
NEXIQ_PLAYER_DEPENDENCIES += flutter-engine flutter-pi
endif

# The runtime mode and the host AOT compiler come from whichever engine package
# is in use. nexiq-flutter-engine-bin deliberately installs gen_snapshot under
# the same name upstream uses, so one fallback covers both.
NEXIQ_PLAYER_RUNTIME_MODE = $(or $(FLUTTER_ENGINE_RUNTIME_MODE),$(NEXIQ_FLUTTER_ENGINE_BIN_RUNTIME_MODE),release)
NEXIQ_PLAYER_GEN_SNAPSHOT = $(or $(FLUTTER_ENGINE_GEN_SNAPSHOT),$(HOST_DIR)/bin/flutter_gen_snapshot)

# Must match `name:` in player/pubspec.yaml — the dart invocation below resolves
# the entry point as package:$(NEXIQ_PLAYER_PKG_NAME)/main.dart, so the pubspec
# name and lib/main.dart location are a hard contract.
NEXIQ_PLAYER_PKG_NAME = nexiq_player

NEXIQ_PLAYER_INSTALL_DIR = \
	$(TARGET_DIR)/usr/share/flutter/$(NEXIQ_PLAYER_PKG_NAME)/$(NEXIQ_PLAYER_RUNTIME_MODE)

define NEXIQ_PLAYER_CONFIGURE_CMDS
	cd $(@D) && \
		$(HOST_FLUTTER_SDK_BIN_FLUTTER) clean && \
		$(HOST_FLUTTER_SDK_BIN_FLUTTER) pub get && \
		$(HOST_FLUTTER_SDK_BIN_FLUTTER) build bundle
endef

define NEXIQ_PLAYER_BUILD_CMDS
	cd $(@D) && \
		$(HOST_FLUTTER_SDK_BIN_DART_BIN) \
			--native-assets $(@D)/.dart_tool/flutter_build/*/native_assets.json \
			package:$(NEXIQ_PLAYER_PKG_NAME)/main.dart && \
		$(HOST_FLUTTER_SDK_BIN_ENV) $(NEXIQ_PLAYER_GEN_SNAPSHOT) \
			--deterministic \
			--obfuscate \
			--snapshot_kind=app-aot-elf \
			--elf=libapp.so \
			.dart_tool/flutter_build/*/app.dill
endef

define NEXIQ_PLAYER_INSTALL_TARGET_CMDS
	mkdir -p $(NEXIQ_PLAYER_INSTALL_DIR)/data $(NEXIQ_PLAYER_INSTALL_DIR)/lib
	cp -dprf $(@D)/build/flutter_assets $(NEXIQ_PLAYER_INSTALL_DIR)/data/

	$(INSTALL) -D -m 0755 $(@D)/libapp.so \
		$(NEXIQ_PLAYER_INSTALL_DIR)/lib/libapp.so

	ln -sf /usr/share/flutter/$(NEXIQ_PLAYER_RUNTIME_MODE)/data/icudtl.dat \
		$(NEXIQ_PLAYER_INSTALL_DIR)/data/
	ln -sf /usr/lib/libflutter_engine.so $(NEXIQ_PLAYER_INSTALL_DIR)/lib/

	# kernel_blob.bin is only meaningful for JIT/debug runs; an AOT release
	# bundle must keep the path present but empty.
	$(RM) $(NEXIQ_PLAYER_INSTALL_DIR)/data/flutter_assets/kernel_blob.bin
	touch $(NEXIQ_PLAYER_INSTALL_DIR)/data/flutter_assets/kernel_blob.bin
endef

$(eval $(generic-package))
