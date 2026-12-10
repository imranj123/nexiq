#pragma once

#include <cstdint>
#include <filesystem>
#include <limits>
#include <memory>
#include <string_view>
#include <vector>

#include "render/geometry.h"

namespace nexiq {

class Painter;

// heavy and black are for menu boards' display type (prices, headlines).
enum class Weight : uint8_t { regular, medium, semibold, heavy, black };
enum class Align : uint8_t { start, centre, end };

struct TextStyle {
  float size = 24;
  Weight weight = Weight::regular;
  Color color = Color::white(1);
  float line_height = 1.2f;
  // Extra space between letters, in thousandths of the size (as designers set it).
  float tracking = 0;
  Align align = Align::start;
  int max_lines = 0;
  // On one line, made smaller (never larger) until it fits its box.
  bool shrink = false;
};

struct PlacedGlyph {
  uint32_t glyph;
  float x;  // pen position on the baseline, in design pixels
  float y;
  uint8_t face = 0;
};

// Text shaped and broken into lines, ready to draw. Positions are relative to
// the top-left of its box.
struct TextLayout {
  Weight weight = Weight::regular;
  float size = 0;
  std::vector<PlacedGlyph> glyphs;
  Vec2 bounds;
  int lines = 0;
  bool truncated = false;
};

inline constexpr float unbounded = std::numeric_limits<float>::infinity();

// Inter and bundled script fallbacks, shaped with HarfBuzz and drawn by FreeType without hinting (as
// Flutter's Skia does), through a glyph atlas. Lines wrap at spaces and end in
// an ellipsis past max_lines.
class Fonts {
 public:
  explicit Fonts(const std::filesystem::path& dir);
  ~Fonts();
  Fonts(const Fonts&) = delete;
  Fonts& operator=(const Fonts&) = delete;

  TextLayout layout(std::string_view text, const TextStyle& style, float max_width = unbounded) const;
  // Draws at `origin` (top-left of the layout) into the painter's target.
  void draw(Painter& painter, const TextLayout& layout, Vec2 origin, Color color);

 private:
  struct Impl;
  std::unique_ptr<Impl> impl_;
};

}  // namespace nexiq
