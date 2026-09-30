################################################################################
# NEXIQ appliance OS — BR2_EXTERNAL package includes.
#
# $(BR2_EXTERNAL_NEXIQ_PATH) is os/buildroot; the repository root is therefore
# $(BR2_EXTERNAL_NEXIQ_PATH)/../.. — packages that build from in-repo sources
# (nexiqd, nexiq-player) resolve their source directories that way.
################################################################################

NEXIQ_REPO_ROOT = $(BR2_EXTERNAL_NEXIQ_PATH)/../..

include $(sort $(wildcard $(BR2_EXTERNAL_NEXIQ_PATH)/package/*/*.mk))
