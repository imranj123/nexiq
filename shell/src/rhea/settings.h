#pragma once

#include "ui/screens.h"

namespace nexiq::rhea {

// Rhea lays out and paints controls. Its bounds feed the shell's D-pad focus.
View controls(const Json& entries, const std::string& focus, int width, int columns = 1, int row_height = 64,
              int gap = 8, bool tiles = false);

}  // namespace nexiq::rhea
