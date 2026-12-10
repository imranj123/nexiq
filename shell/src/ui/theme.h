#pragma once

#include <string>

#include "render/geometry.h"

namespace nexiq {

struct Theme {
  std::string name;
  Color bg, panel, panel2, raise, line, line2;
  Color text, muted, faint, accent, accent_ink, accent_sub;
  Color ok, warn, bad;
};

// Loaded once, before the first screen. An invalid optional override leaves
// the complete built-in palette in use.
const Theme& theme();

}  // namespace nexiq
