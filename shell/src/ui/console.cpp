#include <algorithm>

#include "render/painter.h"
#include "ui/kit.h"

namespace nexiq::kit {
namespace {

View eyebrow(const std::string& text_value, Color tone) {
  return text(text_value, {.size = 14, .weight = Weight::semibold, .color = tone, .tracking = 135});
}

View rise(View view, int delay) {
  view.enter = Enter{.delay = Millis(delay), .duration = Millis(620), .from_offset = {0, 16}};
  return view;
}

View box(float size, View glyph) {
  return {.width = size,
          .height = size,
          .align = Place::centre,
          .justify = Place::centre,
          .fill = theme().panel2,
          .radius = size / 2,
          .children = {std::move(glyph)}};
}

}  // namespace

Enter setup_enter(int order, Vec2 offset, float scale) {
  return {.delay = tv_motion::setup_stagger * std::clamp(order, 0, 4),
          .duration = tv_motion::fade.duration,
          .from_offset = offset,
          .from_scale = scale,
          .spring = tv_motion::setup};
}

View console_dialog(const Json& s) {
  const auto& t = theme();
  const auto kind = s.value("tone", "");
  const Color tone = kind == "bad" ? t.bad : kind == "warn" ? t.warn : t.accent;
  View context{
      .width = 520,
      .left = 64,
      .top = 132,
      .gap = 19,
      .children = {
          box(88, icon(s.value("icon", kind.empty() ? "info" : "alert"), 40, tone)),
          eyebrow(s.value("badge", "Settings"), tone),
          text(s.value("title", ""), {.size = 48, .weight = Weight::heavy, .line_height = 1.1f}, fill),
          text(s.value("body", ""), {.size = 22, .color = t.muted, .line_height = 1.42f}, 500)}};
  if (s.contains("progress")) {
    const float progress = std::clamp(s.value("progress", 0.0f), 0.f, 1.f);
    context.children.push_back(
        {.width = 420,
         .height = 4,
         .axis = Axis::overlay,
         .fill = t.line,
         .radius = 2,
         .children = {{.width = 420 * progress, .height = 4, .fill = tone, .radius = 2}}});
    context.children.push_back(text(s.value("countdown", ""), {.size = 15, .color = t.muted}));
  }
  const auto actions = s.value("actions", Json::array());
  const auto heading = s.value("action_heading", "");
  const bool detailed = !heading.empty();
  const auto viewport = std::max(1280.f, s.value("viewport_width", 1280.f));
  const int width = detailed ? static_cast<int>(viewport / 2) - 124 : 516;
  auto choices = controls(actions, s, width, 1, detailed ? 84 : 72, 12);
  if (detailed) {
    choices = {.width = static_cast<float>(width),
               .gap = 18,
               .children = {text(heading, {.size = 20, .weight = Weight::semibold, .color = t.text}),
                            std::move(choices)}};
  }
  choices.right = 64;
  choices.top = detailed ? 212.f : 380.f - choices.height / 2;
  choices.enter = Enter{.delay = Millis(120), .duration = Millis(540), .from_offset = {24, 0}};
  auto header = console_status(s.value("name", ""), s.value("time", ""));
  return {.width = fill,
          .height = fill,
          .axis = Axis::overlay,
          .fill = t.bg,
          .children = {std::move(header), rise(std::move(context), 0), std::move(choices),
                       console_footer(s.value("back_hint", "↑ ↓  Move     OK  Choose     BACK  Cancel"),
                                      s.value("device_id", ""))}};
}

View setup_frame(const Json& s, int step, bool complete) {
  const auto& t = theme();
  View indicator{
      .axis = Axis::row,
      .gap = 16,
      .align = Place::centre,
      .children = {text(complete ? "Setup complete" : "Step " + std::to_string(step + 1) + " of 4",
                        {.size = 15, .weight = Weight::semibold, .color = complete ? t.text : t.muted}),
                   {.padding = Insets::xy(16, 12),
                    .fill = t.panel2,
                    .radius = 16,
                    .children = {dots(4, complete ? 4 : step)}}}};
  auto header = status_bar("NEXIQ OS 1  ·  Setup", std::move(indicator));
  header.id = "setup-header";
  header.left = header.right = 64;
  header.top = 36;
  const auto device = s.value("device_id", "");
  const auto model = s.value("model", "");
  return {.width = fill,
          .height = fill,
          .axis = Axis::overlay,
          .fill = t.bg,
          .children = {std::move(header),
                       console_footer(device.empty() ? "" : "Display ID  " + device,
                                      model.empty() ? "NEXIQ OS 1" : "NEXIQ OS 1  ·  " + model)}};
}

View setup_split(const Json& s, int step, const std::string& badge, const std::string& title,
                 const std::string& copy, View visual) {
  auto page = setup_frame(s, step);
  auto headline = text(
      title, {.size = title.size() > 26 ? 46.f : 52.f, .weight = Weight::heavy, .line_height = 1.1f}, fill);
  auto label = eyebrow(badge, theme().accent);
  auto body = text(copy, {.size = 22, .color = theme().muted, .line_height = 1.42f}, fill);
  label.enter = setup_enter();
  headline.enter = setup_enter(1);
  body.enter = setup_enter(2);
  page.children.push_back({.width = 540,
                           .left = 64,
                           .top = 192,
                           .gap = 22,
                           .children = {std::move(label), std::move(headline), std::move(body)}});
  visual.right = 64;
  if (!visual.top) visual.top = 168;
  if (!visual.enter) visual.enter = setup_enter(1, {16, 0});
  page.children.push_back(std::move(visual));
  return page;
}

View setup_connection(const std::string& title, const std::string& detail, bool connecting) {
  const auto& t = theme();
  View visual{.width = 528, .height = 440, .axis = Axis::overlay};
  visual.children.push_back(setup_devices(connecting));
  visual.children.push_back({.width = fill,
                             .top = 320,
                             .gap = 10,
                             .align = Place::centre,
                             .children = {text(title, {.size = 28, .weight = Weight::heavy}),
                                          text(detail, {.size = 17, .color = t.muted})}});
  return visual;
}

View setup_devices(bool connecting) {
  const auto& t = theme();
  const auto arrive = [](Property property, std::initializer_list<Keyframe> frames) {
    return ArrivalTrack{property, std::vector<Keyframe>(frames), {Millis(3200), curves::ease_in_out}};
  };
  View display{.id = "pairing-display",
               .width = 302,
               .height = 190,
               .left = 174,
               .top = 62,
               .axis = Axis::overlay,
               .fill = t.raise,
               .radius = 16,
               .border = {1, 1, t.line2},
               .enter = setup_enter(0, {12, 0}),
               .children = {{.left = 7, .right = 7, .top = 7, .bottom = 7, .fill = t.bg, .radius = 10}}};
  View phone{.id = "pairing-phone",
             .width = 78,
             .height = 142,
             .left = 48,
             .top = 138,
             .axis = Axis::overlay,
             .fill = t.panel,
             .radius = 16,
             .border = {1, 1, t.line2},
             .enter = setup_enter(1, {-12, 0}),
             .children = {{.width = 16, .height = 2, .left = 31, .top = 9, .fill = t.muted, .radius = 1},
                          {.width = 24, .height = 2, .left = 27, .bottom = 8, .fill = t.muted, .radius = 1}}};
  // Discovery plays once inside each screen; connection joins the two screens.
  for (int i = 0; !connecting && i < 3; ++i) {
    const float n = static_cast<float>(i) - 1;
    const Color ink = i == 1 ? t.accent : t.muted;
    const float finish = 1.25f;
    const auto phase = ArrivalTrack{
        Property::stroke_phase, {{0, 0}, {1, finish + n * .08f}}, {Millis(3200), curves::ease_in_out}};
    display.children.push_back(
        {.id = "pairing-display-line-" + std::to_string(i),
         .width = 254,
         .height = 100,
         .left = 24,
         .top = 45 + n * 13,
         .fill = ink,
         .opacity = .8f,
         .arrival = {phase, arrive(Property::opacity, {{0, 0}, {.15f, .8f}, {1, .8f}})},
         .flow_stroke = FlowStroke{1.5f, 15 + n * 2, .85f, n * .12f}});
    phone.children.push_back({.id = "pairing-phone-line-" + std::to_string(i),
                              .width = 48,
                              .height = 52,
                              .left = 15,
                              .top = 45 + n * 7,
                              .fill = ink,
                              .opacity = .8f,
                              .arrival = {phase, arrive(Property::opacity, {{0, 0}, {.15f, .8f}, {1, .8f}})},
                              .flow_stroke = FlowStroke{1.2f, 6, .65f, n * .12f}});
  }
  if (connecting) {
    // A shared page leaves the phone and arrives inside the display.
    phone.children.push_back(
        {.id = reduced_motion() ? "pairing-phone-page-still" : "pairing-phone-page",
         .width = 40,
         .height = 58,
         .left = 19,
         .top = 42,
         .axis = Axis::overlay,
         .fill = t.accent_sub,
         .radius = 7,
         .border = {1, .6f, t.accent},
         .wave = reduced_motion() ? 0.f : 1.8f,
         .children = {{.width = 22, .height = 2, .left = 9, .top = 16, .fill = t.accent, .radius = 1},
                      {.width = 16, .height = 2, .left = 9, .top = 24, .fill = t.muted, .radius = 1}}});
    display.children.push_back(
        {.id = reduced_motion() ? "pairing-arriving-page-still" : "pairing-arriving-page",
         .width = 94,
         .height = 76,
         .left = 48,
         .top = 57,
         .axis = Axis::overlay,
         .fill = t.panel2,
         .radius = 10,
         .border = {1, 1, t.line2},
         .travel = reduced_motion() ? std::nullopt : std::optional{Travel{112, Millis(2400)}},
         .children = {{.width = 42, .height = 3, .left = 16, .top = 22, .fill = t.accent, .radius = 1.5f},
                      {.width = 60, .height = 3, .left = 16, .top = 34, .fill = t.faint, .radius = 1.5f},
                      {.width = 32, .height = 3, .left = 16, .top = 46, .fill = t.faint, .radius = 1.5f}}});
  }
  View art{.id = "pairing-art",
           .width = 528,
           .height = 312,
           .axis = Axis::overlay,
           .children = {{.width = 2, .height = 23, .left = 324, .top = 252, .fill = t.line2},
                        {.width = 72, .height = 2, .left = 289, .top = 275, .fill = t.line2, .radius = 1},
                        std::move(display),
                        std::move(phone)}};
  return art;
}

View setup_network(const std::string& title, const std::string& detail, bool offline, bool connecting) {
  const auto& t = theme();
  const Color stroke = offline ? t.line2 : t.accent;
  View graphic{.width = 246, .height = 160, .axis = Axis::overlay, .justify = Place::centre};
  for (int index = 0; index < 3; ++index) {
    const float diameter = static_cast<float>(index * 72 + 96);
    graphic.children.push_back({.width = diameter,
                                .height = diameter,
                                .top = 150 - diameter / 2,
                                .wave = !offline && connecting ? 2.4f : 0.f,
                                .wave_delay = static_cast<float>(index) * .28f,
                                .paint = [stroke](Painter& painter, Vec2 size) {
                                  painter.arc({0, 0, size.x, size.y}, 7, .625f, .25f, stroke);
                                }});
  }
  graphic.children.push_back({.width = 16, .height = 16, .top = 142, .fill = stroke, .radius = 8});
  if (offline)
    graphic.children.push_back(
        {.width = 245, .height = 7, .top = 76, .fill = t.warn, .radius = 4, .rotate = 39});
  View network{.width = 528,
               .height = 430,
               .gap = 18,
               .padding = Insets{62, 10, 0, 10},
               .align = Place::centre,
               .children = {std::move(graphic),
                            text(title, {.size = 28, .weight = Weight::heavy, .align = Align::centre}, fill),
                            text(detail, {.size = 17, .color = t.muted, .align = Align::centre}, fill)}};
  return network;
}

View pairing_tiles(const std::string& code, const std::string& label, const std::string& detail,
                   std::optional<float> progress, const std::string& countdown) {
  const auto& t = theme();
  const float width = std::min(492.f, static_cast<float>(code.size()) * 110.f);
  auto tiles = code_tiles(code);
  tiles.width = width;
  tiles.gap = 14;
  for (size_t i = 0; i < tiles.children.size(); ++i) {
    auto& tile = tiles.children[i];
    tile.height = 132;
    tile.radius = 16;
    tile.fill = t.panel2;
    tile.fill_to.reset();
    tile.shadow = {};
    tile.border = {1, 1, t.line2};
    tile.children.front().style.size = code.size() > 4 ? 42.f : 68.f;
    tile.enter = setup_enter(static_cast<int>(i), {0, 10});
  }
  View panel{
      .width = 528,
      .gap = 23,
      .padding = Insets{48, 0, 0, 0},
      .align = Place::centre,
      .children = {eyebrow(label, t.muted), std::move(tiles), text(detail, {.size = 17, .color = t.muted})}};
  if (progress) {
    panel.children.push_back(
        {.width = 270,
         .height = 4,
         .axis = Axis::overlay,
         .fill = t.line,
         .radius = 2,
         .children = {
             {.width = 270 * std::clamp(*progress, 0.f, 1.f), .height = 4, .fill = t.accent, .radius = 2}}});
  }
  if (!countdown.empty()) panel.children.push_back(text(countdown, {.size = 15, .color = t.muted}));
  return panel;
}

}  // namespace nexiq::kit
