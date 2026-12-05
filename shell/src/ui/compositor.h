#pragma once

#include <memory>

#include "render/painter.h"
#include "render/target.h"
#include "render/texture.h"
#include "ui/layer.h"

namespace nexiq {

struct CompositeStats {
  int redrawn = 0;
  int composited = 0;
  int blurred = 0;
};

// Turns a layer tree into a frame: first redraws the caches that changed,
// deepest first, then composites every visible layer onto the screen.
class Compositor {
 public:
  static constexpr float design_height = 720;

  explicit Compositor(bool live_backdrop = true) : live_backdrop_(live_backdrop) {}

  // Into the screen, or into another framebuffer (a preview's).
  CompositeStats draw(Layer& root, Size pixels, GLuint framebuffer = 0);

 private:
  void redraw_caches(Layer& layer, float scale);
  void redraw(Layer& layer, Size pixels);
  void composite(Layer& layer, const Mat4& origin, float opacity);
  void backdrop(const Layer& layer, const Mat4& centre, Vec2 size, float alpha);
  void begin(GLuint framebuffer, Size pixels, Vec2 units);

  bool live_backdrop_;
  Painter painter_;
  GLuint framebuffer_ = 0;
  Size pixels_;
  Vec2 units_;
  std::unique_ptr<Texture> copy_;
  Target small_a_;
  Target small_b_;
  CompositeStats stats_;
};

}  // namespace nexiq
