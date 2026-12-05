#include "ui/theme.h"

#include <charconv>
#include <cstdio>
#include <cstdlib>
#include <fstream>
#include <stdexcept>

#include "theme_defaults.h"
#include "ui/screens.h"

namespace nexiq {
namespace {

Color color(const Json& data, const char* key) {
  const auto value = data.at(key).get<std::string>();
  unsigned rgb = 0;
  if (value.size() == 7 && value.front() == '#') {
    const auto result = std::from_chars(value.data() + 1, value.data() + value.size(), rgb, 16);
    if (result.ec == std::errc{} && result.ptr == value.data() + value.size()) return Color::hex(rgb);
  }
  throw std::runtime_error(std::string(key) + " must be an RGB hex color");
}

Theme read(const Json& data) {
  return {data.at("name").get<std::string>(),
          color(data, "bg"),
          color(data, "panel"),
          color(data, "panel2"),
          color(data, "raise"),
          color(data, "line"),
          color(data, "line2"),
          color(data, "text"),
          color(data, "muted"),
          color(data, "faint"),
          color(data, "accent"),
          color(data, "accentInk"),
          color(data, "accentSub"),
          color(data, "ok"),
          color(data, "warn"),
          color(data, "bad")};
}

Theme load() {
  const Json defaults = Json::parse(theme_defaults);
  const char* path = std::getenv("NEXIQ_THEME");
  if (path && *path) {
    try {
      std::ifstream file(path);
      if (!file) throw std::runtime_error("cannot open config");
      const Json overrides = Json::parse(file);
      if (!overrides.is_object()) throw std::runtime_error("expected a JSON object");
      Json merged = defaults;
      for (const auto& [key, value] : overrides.items()) {
        if (!defaults.contains(key)) throw std::runtime_error("unknown theme key " + key);
        merged[key] = value;
      }
      return read(merged);
    } catch (const std::exception& e) {
      std::fprintf(stderr, "theme: %s: %s; using built-in palette\n", path, e.what());
    }
  }
  return read(defaults);
}

}  // namespace

const Theme& theme() {
  static const Theme current = load();
  return current;
}

}  // namespace nexiq
