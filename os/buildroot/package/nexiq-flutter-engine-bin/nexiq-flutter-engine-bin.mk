################################################################################
#
# nexiq-flutter-engine-bin — prebuilt Flutter engine for ARM64
#
# Alternative to Buildroot's flutter-engine, which builds the engine from source
# at Chromium scale (7.7 GB of source, ~30-60 GB and many hours to compile).
# These are ardera's binaries — what flutter-pi is normally deployed with.
#
# VERSION PINNING IS LOAD-BEARING. The AOT snapshot format and the embedder ABI
# are locked to an exact engine revision, so the engine here must belong to the
# same Flutter SDK that host-flutter-sdk-bin installs. A mismatch builds cleanly
# and fails at runtime.
#
#   Buildroot's FLUTTER_SDK_BIN_VERSION ......... 3.29.2
#   flutter/flutter@3.29.2 bin/internal/engine.version
#                                        ........ 18b71d647a292a980abb405ac7d16fe1f0b20434
#
# If host-flutter-sdk-bin's version ever changes, look up that tag's
# bin/internal/engine.version and update NEXIQ_FLUTTER_ENGINE_BIN_VERSION plus
# every hash below. os/tests/pkg-engine-bin.sh asserts the two stay in step.
#
################################################################################

NEXIQ_FLUTTER_ENGINE_BIN_VERSION = 18b71d647a292a980abb405ac7d16fe1f0b20434
NEXIQ_FLUTTER_ENGINE_BIN_SITE = https://github.com/ardera/flutter-ci/releases/download/engine/$(NEXIQ_FLUTTER_ENGINE_BIN_VERSION)
NEXIQ_FLUTTER_ENGINE_BIN_LICENSE = BSD-3-Clause
NEXIQ_FLUTTER_ENGINE_BIN_LICENSE_FILES =

# Which CPU-tuned engine to fetch.
ifeq ($(BR2_PACKAGE_NEXIQ_FLUTTER_ENGINE_BIN_CPU_PI3),y)
NEXIQ_FLUTTER_ENGINE_BIN_CPU = pi3-64
else ifeq ($(BR2_PACKAGE_NEXIQ_FLUTTER_ENGINE_BIN_CPU_PI4),y)
NEXIQ_FLUTTER_ENGINE_BIN_CPU = pi4-64
else
NEXIQ_FLUTTER_ENGINE_BIN_CPU = aarch64-generic
endif

# gen_snapshot runs on the BUILD host, so it is selected by host architecture,
# not target. ardera publishes both, which means an ARM64 host (Apple Silicon
# under Docker) can do the Dart AOT step natively instead of emulated.
ifeq ($(HOSTARCH),aarch64)
NEXIQ_FLUTTER_ENGINE_BIN_HOST = Linux-ARM64
else
NEXIQ_FLUTTER_ENGINE_BIN_HOST = Linux-X64
endif

NEXIQ_FLUTTER_ENGINE_BIN_SOURCE = engine-$(NEXIQ_FLUTTER_ENGINE_BIN_CPU)-release.tar.xz
NEXIQ_FLUTTER_ENGINE_BIN_EXTRA_DOWNLOADS = \
	universal.tar.xz \
	gen-snapshot-$(NEXIQ_FLUTTER_ENGINE_BIN_HOST)-aarch64-generic-release.tar.xz

# The engine tarballs are flat: engine-*.tar.xz holds libflutter_engine.so,
# universal.tar.xz holds icudtl.dat and flutter_embedder.h, and the gen-snapshot
# tarball holds gen_snapshot. None of them have a top-level directory, so
# strip-components must not be used.
define NEXIQ_FLUTTER_ENGINE_BIN_EXTRACT_CMDS
	$(call suitable-extractor,$(NEXIQ_FLUTTER_ENGINE_BIN_SOURCE)) \
		$(NEXIQ_FLUTTER_ENGINE_BIN_DL_DIR)/$(NEXIQ_FLUTTER_ENGINE_BIN_SOURCE) | \
		$(TAR) --strip-components=0 -C $(@D) $(TAR_OPTIONS) -
	$(call suitable-extractor,universal.tar.xz) \
		$(NEXIQ_FLUTTER_ENGINE_BIN_DL_DIR)/universal.tar.xz | \
		$(TAR) --strip-components=0 -C $(@D) $(TAR_OPTIONS) -
	$(call suitable-extractor,gen-snapshot-$(NEXIQ_FLUTTER_ENGINE_BIN_HOST)-aarch64-generic-release.tar.xz) \
		$(NEXIQ_FLUTTER_ENGINE_BIN_DL_DIR)/gen-snapshot-$(NEXIQ_FLUTTER_ENGINE_BIN_HOST)-aarch64-generic-release.tar.xz | \
		$(TAR) --strip-components=0 -C $(@D) $(TAR_OPTIONS) -
endef

# The engine runtime mode. Only release is fetched; a debug player would need the
# debug engine and a JIT bundle, which this appliance never ships.
NEXIQ_FLUTTER_ENGINE_BIN_RUNTIME_MODE = release

# Without this Buildroot never runs the staging step: INSTALL_STAGING_CMDS and the
# post-staging hook that installs gen_snapshot are silently skipped, the package
# still stamps itself installed, and nexiq-player then fails to find
# flutter_gen_snapshot.
NEXIQ_FLUTTER_ENGINE_BIN_INSTALL_STAGING = YES

# Paths mirror Buildroot's own flutter-engine so nexiq-player's bundle layout and
# its icudtl.dat symlink keep working unchanged.
define NEXIQ_FLUTTER_ENGINE_BIN_INSTALL_STAGING_CMDS
	$(INSTALL) -D -m 0644 $(@D)/libflutter_engine.so \
		$(STAGING_DIR)/usr/lib/libflutter_engine.so
	$(INSTALL) -D -m 0644 $(@D)/flutter_embedder.h \
		$(STAGING_DIR)/usr/include/flutter_embedder.h
	$(INSTALL) -D -m 0644 $(@D)/icudtl.dat \
		$(STAGING_DIR)/usr/share/flutter/$(NEXIQ_FLUTTER_ENGINE_BIN_RUNTIME_MODE)/data/icudtl.dat
endef

define NEXIQ_FLUTTER_ENGINE_BIN_INSTALL_TARGET_CMDS
	$(INSTALL) -D -m 0644 $(@D)/libflutter_engine.so \
		$(TARGET_DIR)/usr/lib/libflutter_engine.so
	$(INSTALL) -D -m 0644 $(@D)/icudtl.dat \
		$(TARGET_DIR)/usr/share/flutter/$(NEXIQ_FLUTTER_ENGINE_BIN_RUNTIME_MODE)/data/icudtl.dat
endef

# gen_snapshot AOT-compiles the Dart app on the host. Installed under the name
# Buildroot's flutter-engine uses, so nexiq-player.mk can reference either.
define NEXIQ_FLUTTER_ENGINE_BIN_INSTALL_HOST_GEN_SNAPSHOT
	$(INSTALL) -D -m 0755 $(@D)/gen_snapshot $(HOST_DIR)/bin/flutter_gen_snapshot
endef
NEXIQ_FLUTTER_ENGINE_BIN_POST_INSTALL_STAGING_HOOKS += NEXIQ_FLUTTER_ENGINE_BIN_INSTALL_HOST_GEN_SNAPSHOT

$(eval $(generic-package))
