#pragma once

#include "platform/display.h"
#include "render/shader.h"

namespace nexiq {

struct Rgb {
  float r = 0, g = 0, b = 0;
};

// The system background (setup, boot hand-off): near-black graphite with a
// soft neutral light from the top centre and deep slate low on the right.
// Sizes are in design pixels on a 720-line screen and scale with the panel.
Rgb background_at(float x, float y, Size size);

class Background {
 public:
  Background();
  void draw(Size size);

 private:
  Program program_;
  GLint position_;
  GLint size_;
  GLuint vertices_ = 0;
};

}  // namespace nexiq
