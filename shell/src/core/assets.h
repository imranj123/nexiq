#pragma once

#include <cstdlib>
#include <filesystem>

namespace nexiq {

// Fonts and images that ship with the shell: NEXIQ_ASSETS if set, otherwise
// where this build put them (the source tree, or /usr/share on a device).
inline std::filesystem::path assets_dir() {
  if (const char* dir = std::getenv("NEXIQ_ASSETS")) return dir;
  return NEXIQ_ASSET_DIR;
}

}  // namespace nexiq
