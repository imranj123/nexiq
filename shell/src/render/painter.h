#pragma once

#include <memory>
#include <vector>

#include "platform/display.h"
#include "render/geometry.h"
#include "render/shader.h"

namespace nexiq {

// Draws rounded rectangles, their shadows and textures, with antialiased
// edges, in premultiplied alpha. Coordinates are the current target's design
// units, top-left origin; a matrix given to a draw maps a shape's centre.
class Painter {
 public:
  Painter();
  ~Painter();
  Painter(const Painter&) = delete;
  Painter& operator=(const Painter&) = delete;

  // Starts drawing into the bound framebuffer, `units` wide and high.
  void begin(Size pixels, Vec2 units);
  Size pixels() const { return pixels_; }

  void fill(const Mat4& centre, Vec2 size, float radius, Color color);
  // A linear gradient from `from` to `to`, at a CSS angle (180 runs top to bottom).
  void fill(const Mat4& centre, Vec2 size, float radius, Color from, Color to, float degrees);
  void shadow(const Mat4& centre, Vec2 size, float radius, Color color, float blur);
  // A line `width` wide just inside the shape's edge.
  void border(const Mat4& centre, Vec2 size, float radius, float width, Color color);
  // A solid panel and its inside border in a single draw.
  void panel(const Mat4& centre, Vec2 size, float radius, Color fill, float width, Color border);
  // Uploaded pictures store their top row first; drawn targets, last.
  enum class rows { top_first, bottom_first };
  void image(const Mat4& centre, Vec2 size, float radius, GLuint texture, float opacity,
             rows order = rows::bottom_first);
  // Part of the texture (uv: offset and size, 0 to 1) and a saturation (1 is as is).
  void image(const Mat4& centre, Vec2 size, float radius, GLuint texture, float opacity, rows order, Rect uv,
             float saturation);
  // One direction of a blur, from `texture` over the whole bound target.
  void blur_pass(GLuint texture, Size pixels, Vec2 direction, float spread);
  const Mat4& projection() const { return projection_; }
  Vec2 units() const { return units_; }

  // Draws an animated triangle strip directly; no intermediate texture repaint.
  void flow_stroke(const Mat4& centre, Vec2 size, const FlowStroke& stroke, float phase, Color color);
  void fill(Rect rect, float radius, Color color);
  // Part of a circle's outline with round ends: from `start` (turns, clockwise
  // from 3 o'clock) round `sweep` turns, centred in `box`.
  void arc(Rect area, float thickness, float start, float sweep, Color color);
  // Text: two triangles a glyph, each vertex x, y (design pixels), u, v into
  // an alpha atlas.
  void glyphs(const std::vector<float>& vertices, GLuint atlas, Color color);
  float pixels_per_design_unit() const { return static_cast<float>(pixels_.width) / units_.x; }

 private:
  struct Shape {
    Program program;
    GLint corner, matrix, bounds, half, radius, soft, color, texture, opacity, flip, border, color2,
        direction, uv, saturation;
    Shape(const char* fragment);
  };

  void draw(const Shape& shape, const Mat4& centre, Vec2 size, float radius, float soft, float margin);
  float pixels_per_unit(const Mat4& clip) const;

  Shape fill_;
  Shape panel_;
  Shape image_;
  Shape rectangular_image_;
  GLint rectangular_image_scale_;
  Program glyph_program_;
  GLint glyph_position_, glyph_uv_, glyph_matrix_, glyph_color_, glyph_atlas_;
  Program arc_program_;
  GLint arc_corner_, arc_matrix_, arc_bounds_, arc_radius_, arc_thickness_, arc_start_, arc_sweep_, arc_soft_,
      arc_color_;
  Program blur_program_;
  GLint blur_corner_, blur_texture_, blur_step_;
  GLuint quad_ = 0;
  GLuint glyph_buffer_ = 0;
  struct Flow;
  std::unique_ptr<Flow> flow_;
  Size pixels_;
  Vec2 units_{1, 1};
  Mat4 projection_;
};

}  // namespace nexiq
