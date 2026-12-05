#include "ui/kit.h"
#include "ui/screens.h"

namespace nexiq {
namespace {

using namespace kit;

struct Sampler {
  std::string focus;
};

void from_json(const Json& j, Sampler& s) { s.focus = j.value("focus", "Wi-Fi"); }

View column(const std::string& heading_text, std::vector<View> items) {
  View c = glass_panel({});
  c.width = 340;
  c.height = fill;
  c.children.push_back(text(heading_text, {.size = 22, .weight = Weight::semibold}));
  for (auto& i : items) c.children.push_back(std::move(i));
  return c;
}

// Every piece of the kit, for review and for tests: focus moves over them.
View sampler(const Sampler& s) {
  const auto is = [&](const std::string& id) { return s.focus == id; };
  View tiles{.axis = Axis::row, .gap = 24, .padding = Insets{12, 0, 0, 0}};
  for (const char* name : {"wifi", "display", "settings"}) {
    tiles.children.push_back(
        glass_tile(name, is(name), {icon(name, 40, is(name) ? ink() : white(1), 1.6f)}, 84, 84));
  }
  return {
      .width = fill,
      .height = fill,
      .axis = Axis::overlay,
      .children = {{.width = fill,
                    .height = fill,
                    .axis = Axis::row,
                    .gap = 28,
                    .padding = Insets::all(56),
                    .children = {column("Pills", {pill("Wi-Fi", is("Wi-Fi")),
                                                  pill("Set Up Manually", is("Set Up Manually"))}),
                                 column("Rows", {list_row("General", is("General")),
                                                 list_row("Network", is("Network"), "Shop-Guest"),
                                                 list_row("Sleep Now", is("Sleep Now"), {}, false, "moon")}),
                                 column("Tiles and choices",
                                        {tiles, choice_row("United Kingdom", is("United Kingdom"), true, 0),
                                         choice_row("Spain", is("Spain"), false, 2), ring()})}},
                   busy_pill("Updating content"),
                   low_power_pill()}};
}

}  // namespace

Screen kit_screen() {
  return screen<Sampler>(
      "kit", sampler,
      {{"default", Json::object()}, {"tile", {{"focus", "display"}}}, {"row", {{"focus", "Network"}}}});
}

}  // namespace nexiq
