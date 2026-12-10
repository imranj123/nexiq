#pragma once

#include <filesystem>
#include <map>
#include <memory>
#include <string>
#include <string_view>
#include <tuple>

#include "render/geometry.h"
#include "render/texture.h"

namespace nexiq {

class Painter;

// The interface's line icons (assets/icons, a 24-unit grid), drawn sharp at
// any size: each is rasterised at the pixel size it is shown, once, and tinted
// when drawn.
class Icons {
 public:
  explicit Icons(std::filesystem::path dir);
  ~Icons();

  void draw(Painter& painter, std::string_view name, Rect box, Color color, float stroke = 1.8f);
  bool has(std::string_view name) const;

 private:
  std::shared_ptr<Texture> raster(std::string_view name, int pixels, float stroke);

  std::filesystem::path dir_;
  std::map<std::tuple<std::string, int, int>, std::shared_ptr<Texture>> cache_;
};

}  // namespace nexiq
