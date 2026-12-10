#include <fstream>
#include <stdexcept>

#include "core/assets.h"
#include "ui/screens.h"

namespace nexiq {

void add_review_screens(Screens& all) {
  const auto directory = assets_dir() / "review";
  std::ifstream file(directory / "screens.json");
  // Release images and slim desktop installations can omit the review pack.
  if (!file) return;
  const auto catalog = Json::parse(file);
  for (const auto& [id, entry] : catalog.items()) {
    Screen example;
    if (entry.contains("screen")) {
      const auto* base = all.find(entry.at("screen").get<std::string>());
      if (!base) throw std::logic_error("unknown review screen " + id);
      const auto fixture = entry.value("fixture", "default");
      const auto& original = base->fixtures.at(fixture);
      Json state = original;
      state.update(entry.value("state", Json::object()));
      example.view = base->view;
      example.fixtures.emplace("default", std::move(state));
      example.full_bleed = base->id == "boot" || base->id == "sleep";
    } else {
      example.view = [](const Json&) { return View{}; };
      example.fixtures.emplace("default", Json::object());
      example.full_bleed = true;
    }
    example.id = "review." + id;
    if (entry.contains("artwork"))
      example.backdrop = directory / (entry.at("artwork").get<std::string>() + ".png");
    all.add(std::move(example));
  }
}

}  // namespace nexiq
