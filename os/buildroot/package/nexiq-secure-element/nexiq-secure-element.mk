################################################################################
# Pinned official CryptoAuthLib, limited to Microchip hardware by its license.
################################################################################
NEXIQ_SECURE_ELEMENT_VERSION = d49c7d578efb09d4a498d5ab86839d4c17812f15
NEXIQ_SECURE_ELEMENT_SITE = $(call github,MicrochipTech,cryptoauthlib,$(NEXIQ_SECURE_ELEMENT_VERSION))
NEXIQ_SECURE_ELEMENT_LICENSE = Microchip-product-restricted
NEXIQ_SECURE_ELEMENT_LICENSE_FILES = license.txt
NEXIQ_SECURE_ELEMENT_INSTALL_STAGING = YES
NEXIQ_SECURE_ELEMENT_CONF_OPTS = \
	-DATCA_HAL_I2C=ON -DATCA_ATECC608_SUPPORT=ON \
	-DATCA_BUILD_SHARED_LIBS=OFF -DATCA_USE_ATCAB_FUNCTIONS=ON \
	-DATCA_PRINTF=OFF -DBUILD_TESTS=OFF -DSETUP_INSTALLER=OFF \
	-DDEFAULT_LIB_PATH=lib -DDEFAULT_INC_PATH=include/cryptoauthlib

define NEXIQ_SECURE_ELEMENT_BUILD_HELPER
	$(TARGET_CC) $(TARGET_CFLAGS) -Wall -Wextra -Werror \
		-isystem $(@D)/lib -isystem $(@D)/buildroot-build/lib \
		$(NEXIQ_REPO_ROOT)/os/security/nexiq-se.c \
		$(@D)/buildroot-build/lib/libcryptoauth.a $(TARGET_LDFLAGS) \
		-o $(@D)/nexiq-se
endef
NEXIQ_SECURE_ELEMENT_POST_BUILD_HOOKS += NEXIQ_SECURE_ELEMENT_BUILD_HELPER

define NEXIQ_SECURE_ELEMENT_INSTALL_HELPER
	$(INSTALL) -D -m 0755 $(@D)/nexiq-se $(TARGET_DIR)/usr/bin/nexiq-se
	$(INSTALL) -D -m 0644 $(@D)/license.txt $(TARGET_DIR)/usr/share/licenses/nexiq-secure-element/license.txt
	$(INSTALL) -D -m 0644 $(BR2_EXTERNAL_NEXIQ_PATH)/package/nexiq-secure-element/secure-element.conf \
		$(TARGET_DIR)/usr/lib/tmpfiles.d/nexiq-secure-element.conf
endef
NEXIQ_SECURE_ELEMENT_POST_INSTALL_TARGET_HOOKS += NEXIQ_SECURE_ELEMENT_INSTALL_HELPER

$(eval $(cmake-package))
