#include "preview/preview.h"

#include <png.h>

#include <cstdio>
#include <stdexcept>

#include "preview/session.h"

namespace nexiq {
namespace {

void write_png_bytes(png_structp png, png_bytep data, png_size_t length) {
  auto* out = static_cast<std::vector<uint8_t>*>(png_get_io_ptr(png));
  out->insert(out->end(), data, data + length);
}

}  // namespace

Scene scene_from(const Json& j) {
  Scene s;
  s.screen = j.at("screen").get<std::string>();
  s.fixture = j.value("fixture", s.fixture);
  if (j.contains("state")) s.state = j.at("state");
  s.focus = j.value("focus", "");
  s.time_ms = j.value("time_ms", 0);
  if (j.contains("size"))
    s.size = {j.at("size").at("width").get<int>(), j.at("size").at("height").get<int>()};
  s.board = j.value("board", s.board);
  s.reduced_motion = j.value("reduced_motion", false);
  if (s.size.width < 16 || s.size.height < 16 || s.size.width > 7680 || s.size.height > 4320) {
    throw std::invalid_argument("size must be between 16x16 and 7680x4320");
  }
  if (s.time_ms < 0) throw std::invalid_argument("time_ms must not be negative");
  return s;
}

Json to_json(const Scene& s) {
  Json j{{"screen", s.screen}};
  if (s.state) {
    j["state"] = *s.state;
  } else {
    j["fixture"] = s.fixture;
  }
  if (!s.focus.empty()) j["focus"] = s.focus;
  j["time_ms"] = s.time_ms;
  j["size"] = {{"width", s.size.width}, {"height", s.size.height}};
  j["board"] = s.board;
  j["reduced_motion"] = s.reduced_motion;
  return j;
}

Json list_screens() {
  Json list = Json::array();
  for (const std::string& id : screens().ids()) {
    Json fixtures = Json::array();
    for (const auto& [name, state] : screens().find(id)->fixtures) fixtures.push_back(name);
    list.push_back({{"id", id}, {"fixtures", fixtures}});
  }
  return {{"screens", list}};
}

std::vector<uint8_t> encode_png(Size size, const std::vector<uint8_t>& rgba) {
  std::vector<uint8_t> out;
  png_structp png = png_create_write_struct(PNG_LIBPNG_VER_STRING, nullptr, nullptr, nullptr);
  png_infop info = png_create_info_struct(png);
  if (setjmp(png_jmpbuf(png))) {
    png_destroy_write_struct(&png, &info);
    throw std::runtime_error("cannot encode PNG");
  }
  png_set_write_fn(png, &out, write_png_bytes, nullptr);
  png_set_IHDR(png, info, static_cast<png_uint_32>(size.width), static_cast<png_uint_32>(size.height), 8,
               PNG_COLOR_TYPE_RGB, PNG_INTERLACE_NONE, PNG_COMPRESSION_TYPE_DEFAULT, PNG_FILTER_TYPE_DEFAULT);
  png_write_info(png, info);
  std::vector<uint8_t> row(static_cast<size_t>(size.width) * 3);
  for (int y = 0; y < size.height; ++y) {
    const uint8_t* src = &rgba[static_cast<size_t>(y) * size.width * 4];
    for (int x = 0; x < size.width; ++x) std::copy_n(src + x * 4, 3, &row[static_cast<size_t>(x) * 3]);
    png_write_row(png, row.data());
  }
  png_write_end(png, nullptr);
  png_destroy_write_struct(&png, &info);
  return out;
}

Rendered render(const Scene& scene) {
  Session session(scene);
  session.advance(scene.time_ms);
  return session.render();
}

}  // namespace nexiq
