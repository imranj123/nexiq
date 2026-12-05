#pragma once

#include <optional>
#include <string>

#include "app/setup.h"

namespace nexiq {

// Restarting, shutting down and updating, in OS 0's words
// (player/lib/screens/ota_screen.dart, power_screen.dart) on the boot look.

// Whether nexiqd's update takes the screen: from installing on always; an
// offer or a download only when nothing plays.
bool update_takes_over(const std::optional<OtaStatus>& ota, bool content_playing);
// While content keeps playing through a download: what the pill says.
std::optional<std::string> download_label(const std::optional<OtaStatus>& ota);

Page update_page(const OtaStatus& ota);
// `action` is nexiqd's power: "reboot" or "shutdown".
Page power_page(const std::string& action);

}  // namespace nexiq
