NEXIQ_DATA_SECURITY_VERSION = 1
NEXIQ_DATA_SECURITY_SITE = $(NEXIQ_REPO_ROOT)/os/security
NEXIQ_DATA_SECURITY_SITE_METHOD = local
NEXIQ_DATA_SECURITY_LICENSE = Proprietary

define NEXIQ_DATA_SECURITY_BUILD_CMDS
	$(TARGET_CC) $(TARGET_CFLAGS) -Wall -Wextra -Werror $(@D)/nexiq-board-secret.c \
		$(TARGET_LDFLAGS) -o $(@D)/nexiq-board-secret
endef

define NEXIQ_DATA_SECURITY_INSTALL_TARGET_CMDS
	$(INSTALL) -D -m 0700 $(@D)/nexiq-board-secret $(TARGET_DIR)/usr/bin/nexiq-board-secret
	$(INSTALL) -D -m 0700 $(@D)/data-key.sh $(TARGET_DIR)/usr/lib/nexiq/data-key.sh
	$(INSTALL) -D -m 0700 $(@D)/unlock-data.sh $(TARGET_DIR)/usr/lib/nexiq/unlock-data.sh
	$(INSTALL) -D -m 0700 $(@D)/recreate-encrypted-data.sh $(TARGET_DIR)/usr/lib/nexiq/recreate-encrypted-data.sh
endef

$(eval $(generic-package))
