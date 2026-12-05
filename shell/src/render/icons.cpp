#include "render/icons.h"

#include <cmath>
#include <cstdio>
#include <fstream>
#include <iterator>
#include <vector>

#include "render/painter.h"

#define NANOSVG_IMPLEMENTATION
#define NANOSVGRAST_IMPLEMENTATION
#if defined(__GNUC__)
#pragma GCC diagnostic push
#pragma GCC diagnostic ignored "-Wconversion"
#pragma GCC diagnostic ignored "-Wshadow"
#pragma GCC diagnostic ignored "-Wsign-conversion"
#pragma GCC diagnostic ignored "-Wunused-function"
#pragma GCC diagnostic ignored "-Wimplicit-fallthrough"
#pragma GCC diagnostic ignored "-Wdouble-promotion"
#pragma GCC diagnostic ignored "-Wfloat-conversion"
#endif
#include "nanosvg.h"
#include "nanosvgrast.h"
#if defined(__GNUC__)
#pragma GCC diagnostic pop
#endif

namespace nexiq {

Icons::Icons(std::filesystem::path dir) : dir_(std::move(dir)) {}

Icons::~Icons() = default;

bool Icons::has(std::string_view name) const {
  return std::filesystem::exists(dir_ / (std::string(name) + ".svg"));
}

std::shared_ptr<Texture> Icons::raster(std::string_view name, int pixels, float stroke) {
  const auto key = std::make_tuple(std::string(name), pixels, static_cast<int>(std::lround(stroke * 100)));
  if (const auto it = cache_.find(key); it != cache_.end()) return it->second;

  std::ifstream in(dir_ / (std::string(name) + ".svg"));
  std::string svg{std::istreambuf_iterator<char>(in), std::istreambuf_iterator<char>()};
  if (svg.empty()) return cache_[key] = nullptr;
  char width[32];
  std::snprintf(width, sizeof width, "stroke-width=\"%.2f\"", static_cast<double>(stroke));
  if (const size_t at = svg.find("stroke-width=\"1.8\""); at != std::string::npos) svg.replace(at, 18, width);

  NSVGimage* image = nsvgParse(svg.data(), "px", 96);
  if (!image) return cache_[key] = nullptr;
  NSVGrasterizer* rasterizer = nsvgCreateRasterizer();
  std::vector<uint8_t> rgba(static_cast<size_t>(pixels) * pixels * 4);
  nsvgRasterize(rasterizer, image, 0, 0, static_cast<float>(pixels) / 24, rgba.data(), pixels, pixels,
                pixels * 4);
  nsvgDeleteRasterizer(rasterizer);
  nsvgDelete(image);

  auto texture = std::make_shared<Texture>(Size{pixels, pixels});
  glBindTexture(GL_TEXTURE_2D, texture->id());
  glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
  glTexSubImage2D(GL_TEXTURE_2D, 0, 0, 0, pixels, pixels, GL_RGBA, GL_UNSIGNED_BYTE, rgba.data());
  return cache_[key] = texture;
}

void Icons::draw(Painter& painter, std::string_view name, Rect box, Color color, float stroke) {
  const float ppu = painter.pixels_per_design_unit();
  const float side = std::min(box.width, box.height);
  const int pixels = std::max(1, static_cast<int>(std::lround(side * ppu)));
  const auto texture = raster(name, pixels, stroke);
  if (!texture) return;
  const float x0 = std::round((box.x + (box.width - side) / 2) * ppu) / ppu;
  const float y0 = std::round((box.y + (box.height - side) / 2) * ppu) / ppu;
  const float x1 = x0 + static_cast<float>(pixels) / ppu;
  const float y1 = y0 + static_cast<float>(pixels) / ppu;
  const std::vector<float> quad{x0, y0, 0, 0, x1, y0, 1, 0, x0, y1, 0, 1,
                                x1, y0, 1, 0, x1, y1, 1, 1, x0, y1, 0, 1};
  painter.glyphs(quad, texture->id(), color);
}

}  // namespace nexiq
