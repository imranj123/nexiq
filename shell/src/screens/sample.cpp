#include <algorithm>

#include "ui/screens.h"

namespace nexiq {
namespace {

struct Sample {
  std::string title;
  std::vector<std::string> choices;
  int picked = 0;
};

void from_json(const Json& j, Sample& s) {
  s.title = j.value("title", "");
  s.choices = j.value("choices", std::vector<std::string>{});
  s.picked = j.value("picked", 0);
  const auto focused = std::ranges::find(s.choices, j.value("focus", ""));
  if (focused != s.choices.end()) s.picked = static_cast<int>(focused - s.choices.begin());
}

View choice(const std::string& name, bool picked) {
  return {.id = name,
          .focusable = true,
          .group = "choices",
          .width = 240,
          .height = 64,
          .align = Place::centre,
          .justify = Place::centre,
          .fill = picked ? Color::white(0.94f) : Color::white(0.12f),
          .radius = 14,
          .children = {text(name, {.size = 24,
                                   .weight = Weight::medium,
                                   .color = picked ? Color::hex(0x1C1C1E) : Color::white(0.92f)})}};
}

View sample(const Sample& s) {
  std::vector<View> row;
  for (size_t i = 0; i < s.choices.size(); ++i)
    row.push_back(choice(s.choices[i], static_cast<int>(i) == s.picked));
  return {.width = fill,
          .height = fill,
          .gap = 48,
          .align = Place::centre,
          .justify = Place::centre,
          .children = {text(s.title, {.size = 44, .weight = Weight::medium}),
                       {.axis = Axis::row, .gap = 24, .children = row}}};
}

}  // namespace

Screen sample_screen() {
  return screen<Sample>(
      "sample", sample,
      {{"default", {{"title", "Where is this display?"}, {"choices", {"Lobby", "Kitchen", "Counter"}}}},
       {"second",
        {{"title", "Where is this display?"}, {"choices", {"Lobby", "Kitchen", "Counter"}}, {"picked", 1}}}});
}

}  // namespace nexiq
