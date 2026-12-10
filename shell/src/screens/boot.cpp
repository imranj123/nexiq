#include <algorithm>

#include "ui/kit.h"
#include "ui/screens.h"
#include "ui/theme.h"

namespace nexiq {
namespace {

// Keep the firmware splash quiet. The shell adds a thin activity line.
struct Boot {
  bool turning = true;
  std::string name, device_id;
};

void from_json(const Json& j, Boot& b) {
  b.turning = j.value("turning", true);
  b.name = j.value("name", "");
  b.device_id = j.value("device_id", "");
}

View activity(float width, float height, std::optional<float> progress = std::nullopt) {
  View bar{.id = "activity",
           .width = width,
           .height = height,
           .axis = Axis::overlay,
           .fill = theme().line,
           .radius = height / 2};
  View segment{.width = progress ? width * *progress : width * .3f,
               .height = height,
               .left = 0,
               .fill = theme().accent,
               .radius = height / 2};
  if (!progress) segment.travel = Travel{width * .7f, Millis(1600), {}, true};
  bar.children.push_back(std::move(segment));
  return bar;
}

View boot(const Boot& b) {
  const auto& t = theme();
  auto mark = kit::mark(144);
  mark.top = 196;
  View title{.top = 371,
             .gap = 2,
             .align = Place::centre,
             .children = {
                 text("NEXIQ", {.size = 40, .weight = Weight::heavy, .tracking = 250}),
                 text("OS 1", {.size = 17, .weight = Weight::semibold, .color = t.muted, .tracking = 250})}};
  View partner{.top = 591,
               .gap = 10,
               .align = Place::centre,
               .children = {text("Powered by", {.size = 14, .weight = Weight::medium, .color = t.muted}),
                            icon("difference", 32, t.text)}};
  View page{.width = fill,
            .height = fill,
            .axis = Axis::overlay,
            .justify = Place::centre,
            .fill = t.bg,
            .children = {std::move(mark), std::move(title), std::move(partner)}};
  if (b.turning) {
    auto bar = activity(160, 3);
    bar.top = 512;
    page.children.push_back(std::move(bar));
    auto caption = text("Starting your display", {.size = 16, .color = t.muted});
    caption.top = 530;
    page.children.push_back(std::move(caption));
    const auto identity = b.name.empty()        ? b.device_id
                          : b.device_id.empty() ? b.name
                                                : b.name + " · " + b.device_id;
    page.children.push_back(kit::console_footer(identity, "NEXIQ OS 1"));
  }
  return page;
}

// Restarting, shutting down and each step of an update (app/update.cpp):
// the boot look with what is happening under the mark, a bar when the step
// says how far it is, and the details at the foot.
struct Power {
  std::string title, words, badge, graphic, action, device_id;
  bool moving = true;
  std::optional<float> progress;
};

void from_json(const Json& j, Power& p) {
  p.title = j.value("title", "");
  p.words = j.value("words", "");
  p.badge = j.value("badge", "");
  p.graphic = j.value("graphic", "brand");
  p.action = j.value("action", "");
  p.device_id = j.value("device_id", "");
  p.moving = j.value("moving", true);
  if (const auto it = j.find("progress"); it != j.end() && it->is_number()) {
    p.progress = std::clamp(it->get<float>(), 0.0f, 1.0f);
  }
}

View power(const Power& p) {
  const auto& t = theme();
  View illustration = kit::mark(128);
  if (p.graphic == "check") {
    illustration = {.width = 112,
                    .height = 112,
                    .align = Place::centre,
                    .justify = Place::centre,
                    .fill = t.panel,
                    .radius = 56,
                    .border = {2, 1, t.ok},
                    .children = {icon("check", 56, t.ok, 2.6f)}};
  }
  auto headline = text(p.title, {.size = 48, .weight = Weight::heavy, .align = Align::centre}, fill);
  headline.enter = Enter{.delay = Millis(120), .duration = Millis(620), .from_offset = {0, 16}};
  auto copy = text(p.words, {.size = 22, .color = t.muted, .line_height = 1.4f, .align = Align::centre}, 780);
  copy.enter = Enter{.delay = Millis(190), .duration = Millis(620), .from_offset = {0, 16}};
  View panel{.width = fill,
             .top = 178,
             .gap = 24,
             .padding = Insets::xy(48, 0),
             .align = Place::centre,
             .children = {std::move(illustration), std::move(headline), std::move(copy)}};
  if (p.progress || p.moving) {
    View progress{.width = 400,
                  .gap = 12,
                  .enter = Enter{.delay = Millis(260), .duration = Millis(620), .from_offset = {0, 16}},
                  .children = {activity(400, 6, p.progress)}};
    View meta{.width = fill,
              .axis = Axis::row,
              .gap = 10,
              .children = {text(p.badge, {.size = 14, .color = t.muted, .tracking = 100}),
                           {.width = fill, .height = 1}}};
    if (p.progress)
      meta.children.push_back(text(std::to_string(static_cast<int>(*p.progress * 100 + .5f)) + "%",
                                   {.size = 15, .color = t.muted}));
    progress.children.push_back(std::move(meta));
    panel.children.push_back(std::move(progress));
  }
  if (!p.action.empty()) {
    auto action = kit::pill(p.action, true);
    action.width = 230;
    panel.children.push_back(std::move(action));
  }

  return {.width = fill,
          .height = fill,
          .axis = Axis::overlay,
          .fill = t.bg,
          .children = {std::move(panel), kit::console_footer(p.device_id, "NEXIQ OS 1")}};
}

}  // namespace

Screen power_screen() {
  return screen<Power>(
      "power", power,
      {{"default",
        {{"title", "Restarting"},
         {"words", "This takes about a minute. It comes back on its own. Leave the power connected."}}},
       {"installing",
        {{"title", "Installing Update"},
         {"words", "Version 1.0.1. Installing. This takes a few minutes. Leave the power connected."},
         {"progress", 0.65}}},
       {"finishing",
        {{"title", "Finishing Update"},
         {"words",
          "Version 1.0.1 is running. Checking that everything works: about a minute. You don't need to "
          "do anything."}}},
       {"offered",
        {{"title", "Update Available"},
         {"words", "Version 1.0.1. The update will install when this screen is idle."},
         {"moving", false}}}});
}

Screen boot_screen() {
  return screen<Boot>("boot", boot, {{"default", Json::object()}, {"still", {{"turning", false}}}});
}

}  // namespace nexiq
