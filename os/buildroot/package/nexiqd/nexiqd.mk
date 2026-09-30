################################################################################
#
# nexiqd — NEXIQ device daemon (Go)
#
# Built from daemon/ in this repository. Dependencies are vendored
# (daemon/vendor) because the package build step has no network access.
#
# NEXIQD_INSTALL_BINS is deliberately NOT set: Buildroot's golang infrastructure
# raises an explicit $(error) for it now ("no longer supported"). The infra
# derives the binary name from NEXIQD_BUILD_TARGETS and installs it to
# $(TARGET_DIR)/usr/bin/nexiqd, which is what nexiqd.service expects.
#
################################################################################

NEXIQD_VERSION = 1.0.0
NEXIQD_SITE = $(NEXIQ_REPO_ROOT)/daemon
NEXIQD_SITE_METHOD = local
NEXIQD_LICENSE = Proprietary

# The golang infra derives the module path from _SITE when _GOMOD is unset. For
# a local site that yields a nonsense path ("repo/repo/os/cmd/nexiqd ... is not
# in std"), so name the module explicitly. Must match `module` in daemon/go.mod.
NEXIQD_GOMOD = github.com/nexiq/signage/daemon
NEXIQD_BUILD_TARGETS = cmd/nexiqd

# Vendored modules: never reach the network from a package build.
NEXIQD_GO_ENV = \
	GOFLAGS="-mod=vendor" \
	CGO_ENABLED=0

# nexiqd runs unprivileged, as nexiq: no password, no shell, no home. Its
# directory on the data partition (/data/nexiq/daemon) is made at boot by
# usr/lib/tmpfiles.d/nexiq-data.conf, since /data is mounted over the image.
define NEXIQD_USERS
	nexiq -1 nexiq -1 * - - - NEXIQ device daemon
endef

$(eval $(golang-package))
