#include "ui/kit.h"

#include "core/assets.h"
#include "qrcodegen.hpp"
#include "render/painter.h"

#ifdef NEXIQ_RHEA_SETTINGS
#include "rhea/settings.h"
#endif

namespace nexiq::kit {
namespace {

bool reduced = false;

// The focused look: near-solid white, lifted on its shadow, a little larger
// (drawn at the larger size, so its text stays sharp).
void focus_look(View& v, bool focused, float lift) {
  v.fill = focused ? accent() : v.fill;
  v.shadow = {};
  v.scale = focused && !reduced ? lift : 1;
  v.raster_scale = lift;
}

}  // namespace

void set_reduced_motion(bool r) { reduced = r; }
bool reduced_motion() { return reduced; }

View glass_sheet(std::vector<View> children) {
  return {.width = fill,
          .height = fill,
          .left = 56,
          .right = 56,
          .top = 48,
          .bottom = 48,
          .axis = Axis::overlay,
          .fill = theme().panel,
          .radius = 20,
          .children = std::move(children)};
}

View glass_panel(std::vector<View> children) {
  return {.axis = Axis::column,
          .gap = 18,
          .padding = Insets{40, 32, 40, 32},
          .fill = theme().panel,
          .radius = 20,
          .children = std::move(children)};
}

View glass_tile(std::string id, bool focused, std::vector<View> children, float width, float height) {
  View v{.id = std::move(id),
         .focusable = true,
         .group = "tiles",
         .width = width,
         .height = height,
         .align = Place::centre,
         .justify = Place::centre,
         .fill = white(0.26f),
         .radius = 18,
         .border = {1, focused ? 0.35f : 0.18f},
         .children = std::move(children)};
  if (!focused) {
    v.fill_to = white(0.08f);
    v.gradient = 160;
  }
  focus_look(v, focused, 1.14f);
  if (focused) v.shadow = Shadow{0.5f, 40, 26};
  return v;
}

View pill(const std::string& label, bool focused, std::string id) {
  View v{.id = id.empty() ? label : std::move(id),
         .focusable = true,
         .group = "actions",
         .width = fill,
         .padding = Insets::xy(24, 15),
         .fill = white(0.10f),
         .radius = 999,
         .children = {text(label, {.size = 19,
                                   .weight = focused ? Weight::semibold : Weight::regular,
                                   .color = focused ? ink() : white(1)})}};
  focus_look(v, focused, 1.03f);
  return v;
}

View controls(const Json& items, const Json& state, int width, int columns, int height, int gap, bool tiles) {
#ifdef NEXIQ_RHEA_SETTINGS
  return rhea::controls(items, state.value("focus", ""), width, columns, height, gap, tiles);
#else
  View grid{.width = static_cast<float>(width), .gap = static_cast<float>(gap)};
  int index = 0;
  for (const auto& item : items) {
    if (index++ % columns == 0)
      grid.children.push_back({.width = fill, .axis = Axis::row, .gap = static_cast<float>(gap)});
    const auto label = item.value("label", "");
    const auto id = item.value("id", label);
    const bool focus = state.value("focus", "") == id;
    const auto glyph = item.value("icon", "");
    const auto value = item.value("value", "");
    const auto detail = item.value("detail", "");
    View row = list_row(label, focus, value, item.value("chevron", false), glyph);
    if (tiles) {
      row = {.id = label,
             .focusable = true,
             .group = "settings",
             .width = fill,
             .height = static_cast<float>(height),
             .gap = 10,
             .padding = Insets::xy(25, 20),
             .fill = focus ? theme().accent : theme().panel,
             .radius = 22,
             .children = {
                 icon(glyph, 34, focus ? ink() : theme().accent), spacer(),
                 text(label, {.size = 24, .weight = Weight::semibold, .color = focus ? ink() : theme().text},
                      fill),
                 text(value, {.size = 17, .color = focus ? theme().accent_sub : theme().muted}, fill)}};
    } else if (columns == 3) {
      const auto tone = focus ? ink() : theme().text;
      row = {.id = label,
             .focusable = true,
             .width = fill,
             .height = static_cast<float>(height),
             .align = Place::centre,
             .justify = Place::centre,
             .fill = focus ? accent() : theme().panel2,
             .radius = 12,
             .children = {glyph.empty() ? text(label, {.size = 24, .color = tone})
                                        : icon(glyph, 24, focus ? ink() : accent())}};
    } else if (columns == 4 || !detail.empty()) {
      const bool danger = !detail.empty() && item.value("danger", false);
      const auto tone = focus ? ink() : danger ? theme().bad : theme().text;
      row = {.id = label,
             .focusable = true,
             .width = fill,
             .height = static_cast<float>(height),
             .axis = Axis::row,
             .gap = 12,
             .padding = Insets::xy(18, 0),
             .align = Place::centre,
             .fill = focus ? (danger ? theme().bad : accent()) : theme().panel2,
             .radius = 16,
             .children = {icon(glyph, 24, focus || danger ? tone : theme().muted),
                          {.width = fill,
                           .gap = 2,
                           .children = {text(label,
                                             {.size = detail.empty() ? 18.f : 21.f,
                                              .weight = detail.empty() ? Weight::regular : Weight::semibold,
                                              .color = tone,
                                              .max_lines = 1},
                                             fill),
                                        text(detail.empty() ? value : detail,
                                             {.size = detail.empty() ? 14.f : 16.f,
                                              .color = focus ? (detail.empty() ? theme().accent_sub : tone)
                                                       : item.value("healthy", false) ? live()
                                                                                      : theme().muted,
                                              .max_lines = 1},
                                             fill)}}}};
      if (!detail.empty() && item.value("chevron", false))
        row.children.push_back(icon("chevron-right", 19, focus ? ink() : theme().muted));
    } else {
      row.height = static_cast<float>(height);
      row.padding = Insets::xy(18, 0);
      row.fill = focus ? theme().accent : theme().panel2;
      row.radius = 16;
      if (item.value("check", false))
        row.children.back().children.push_back(icon("check", 19, focus ? ink() : live()));
    }
    row.id = id;
    grid.children.back().children.push_back(std::move(row));
  }
  return grid;
#endif
}

View list_row(const std::string& label, bool focused, const std::string& value, bool chevron,
              const std::string& icon_name) {
  std::vector<View> right;
  if (!value.empty()) right.push_back(text(value, {.size = 18, .color = focused ? ink() : white(0.65f)}));
  if (chevron) right.push_back(icon("chevron-right", 18, focused ? ink() : white(0.65f), 2));
  if (!icon_name.empty()) right.push_back(icon(icon_name, 20, focused ? ink() : white(0.85f), 2));
  View v{.id = label,
         .focusable = true,
         .group = "rows",
         .width = fill,
         .axis = Axis::row,
         .gap = 8,
         .padding = Insets::xy(20, 15),
         .align = Place::centre,
         .children = {text(label, row_text(focused)),
                      spacer(),
                      {.axis = Axis::row, .gap = 8, .align = Place::centre, .children = std::move(right)}}};
  v.children[1].height = 1;
  focus_look(v, focused, 1.0f);
  if (focused) v.radius = 12;
  return v;
}

View choice_row(const std::string& label, bool focused, bool checked, int distance) {
  const float fade = distance <= 0 ? 0.85f : distance == 1 ? 0.85f : distance == 2 ? 0.65f : 0.40f;
  View v{.id = label,
         .focusable = true,
         .group = "choices",
         .width = fill,
         .axis = Axis::row,
         .padding = Insets::xy(22, 14),
         .align = Place::centre,
         .radius = 16,
         .children = {text(label, {.size = 19,
                                   .weight = focused ? Weight::semibold : Weight::regular,
                                   .color = focused ? ink() : white(fade)})}};
  if (checked) {
    v.children.push_back(spacer());
    v.children.back().height = 1;
    v.children.push_back(icon("check", 20, focused ? ink() : live(), 2.6f));
  }
  focus_look(v, focused, 1.03f);
  return v;
}

View ring(float size, float stroke, bool turning) {
  return {.id = "ring",
          .width = size,
          .height = size,
          .spin = turning ? 1.0f : 0,
          .paint = [stroke](Painter& painter, Vec2 box) {
            const float unit = box.x / 24;
            painter.arc({unit * 1.7f, unit * 1.7f, unit * 20.6f, unit * 20.6f}, unit * stroke, -60.0f / 360,
                        46.0f / 59.69f, Color::white(1));
          }};
}

View mark(float size) {
  return {.id = "mark", .width = size, .height = size, .image = assets_dir() / "brand/mark.png"};
}

View dots(int count, int current) {
  View row{.axis = Axis::row, .gap = 6, .align = Place::centre};
  for (int i = 0; i < count; ++i) {
    const bool here = i == current;
    row.children.push_back({.width = here ? 22.0f : 6.0f,
                            .height = 6,
                            .fill = here          ? theme().accent
                                    : i < current ? theme().muted
                                                  : theme().line2,
                            .radius = 3});
  }
  return row;
}

View status_bar(const std::string& label, int steps, int step) {
  View left{.axis = Axis::row,
            .gap = 10,
            .align = Place::centre,
            .children = {mark(24), text(label, {.size = 15, .color = white(0.70f)})}};
  left.children[0].id.clear();
  View bar{.width = fill,
           .left = 36,
           .right = 36,
           .top = 28,
           .axis = Axis::row,
           .align = Place::centre,
           .children = {left, spacer()}};
  bar.children[1].height = 1;
  if (steps > 0) bar.children.push_back(dots(steps, step));
  return bar;
}

View status_bar(const std::string& label, View right) {
  View bar = status_bar(label);
  bar.children.push_back(std::move(right));
  return bar;
}

View glow(float size, float strength, bool green) {
  if (green) {
    return {.width = size * 0.6f,
            .height = size * 0.6f,
            .radius = size,
            .shadow = {strength * 3, size * 0.4f, 0, true},
            .children = {}};
  }
  return {.width = size * 0.55f,
          .height = size * 0.55f,
          .radius = size,
          .shadow = {strength, size * 0.45f, 0, true}};
}

View qr_card(const std::string& data, float size) {
  const auto code = qrcodegen::QrCode::encodeText(data.c_str(), qrcodegen::QrCode::Ecc::MEDIUM);
  const int n = code.getSize();
  std::vector<bool> modules(static_cast<size_t>(n * n));
  for (int y = 0; y < n; ++y) {
    for (int x = 0; x < n; ++x) modules[static_cast<size_t>(y * n + x)] = code.getModule(x, y);
  }
  View centre_mark = mark(size * 0.14f);
  centre_mark.id.clear();
  return {.width = size,
          .height = size,
          .axis = Axis::overlay,
          .padding = Insets::all(size * 0.08f),
          .align = Place::centre,
          .justify = Place::centre,
          .fill = Color::white(1),
          .radius = 32,
          .shadow = {0.45f, 60, 30},
          .children = {{.width = fill,
                        .height = fill,
                        .paint =
                            [modules, n](Painter& painter, Vec2 box) {
                              const float cell = std::min(box.x, box.y) / static_cast<float>(n);
                              for (int y = 0; y < n; ++y) {
                                for (int x = 0; x < n; ++x) {
                                  if (!modules[static_cast<size_t>(y * n + x)]) continue;
                                  painter.fill({static_cast<float>(x) * cell, static_cast<float>(y) * cell,
                                                cell, cell},
                                               0, Color::black(1));
                                }
                              }
                            }},
                       {.width = size * 0.2f,
                        .height = size * 0.2f,
                        .align = Place::centre,
                        .justify = Place::centre,
                        .fill = Color::black(1),
                        .radius = size * 0.05f,
                        .children = {centre_mark}}}};
}

View code_tiles(const std::string& digits) {
  View row{.width = 440, .axis = Axis::row, .gap = 16};
  for (const char d : digits) {
    row.children.push_back({.width = fill,
                            .height = 150,
                            .align = Place::centre,
                            .justify = Place::centre,
                            .fill = white(0.26f),
                            .fill_to = white(0.08f),
                            .gradient = 160,
                            .radius = 24,
                            .border = {1, 0.20f},
                            .shadow = {0.3f, 30, 14},
                            .children = {text(std::string(1, d), {.size = 84, .weight = Weight::semibold})}});
  }
  return row;
}

View details(const std::vector<std::pair<std::string, std::string>>& rows) {
  View group{.width = fill, .gap = 4, .padding = Insets::xy(6, 10), .fill = white(0.07f), .radius = 20};
  for (const auto& [label, value] : rows) {
    View line{.width = fill,
              .axis = Axis::row,
              .padding = Insets::xy(16, 10),
              .align = Place::centre,
              .children = {text(label, {.size = 16, .color = white(0.60f)}), spacer(),
                           text(value, {.size = 22, .weight = Weight::semibold, .tracking = 40})}};
    line.children[1].height = 1;
    group.children.push_back(std::move(line));
  }
  return group;
}

View save_name(const std::string& focus) {
  auto action = pill("Save name", focus == "key:done", "key:done");
  action.width = 224;
  action.left = 64;
  action.top = 548;
  return action;
}

View keyboard(const std::string& value, const std::string& focus, bool shifted, bool digits) {
  static const std::vector<std::string> letters{"qwertyuiop", "asdfghjkl'", "zxcvbnm-."};
  static const std::vector<std::string> numbers{"1234567890", "@#&()/:;!?", "+=_*\"$,%"};
  const auto& rows = digits ? numbers : letters;
  const auto key = [&](const std::string& id, View label, float span, Color base) {
    const bool focused = focus == id;
    View k{.id = id,
           .focusable = true,
           .group = "keyboard",
           .width = span * 49.4f + (span - 1) * 8,
           .height = 52,
           .align = Place::centre,
           .justify = Place::centre,
           .fill = base,
           .radius = 12,
           .children = {std::move(label)}};
    focus_look(k, focused, 1.14f);
    return k;
  };
  const auto letter = [&](char c, bool focused) {
    std::string s(1, c);
    if (shifted && c >= 'a' && c <= 'z') s[0] = static_cast<char>(c - 'a' + 'A');
    return text(s, {.size = 22,
                    .weight = focused ? Weight::semibold : Weight::medium,
                    .color = focused ? ink() : white(1)});
  };
  View board{.width = 610,
             .gap = 10,
             .padding = Insets::all(22),
             .fill = theme().panel,
             .radius = 24,
             .border = {1, 1, theme().line}};
  board.children.push_back(
      {.width = fill,
       .height = 64,
       .padding = Insets::xy(18, 0),
       .justify = Place::centre,
       .fill = theme().panel2,
       .radius = 12,
       .border = {2, 1, theme().accent},
       .children = {text(value + " |", {.size = 26, .weight = Weight::semibold, .max_lines = 1}, fill)}});
  for (size_t r = 0; r < rows.size(); ++r) {
    View row{.axis = Axis::row, .gap = 8};
    for (const char c : rows[r]) {
      const std::string id = std::string("key:") + c;
      row.children.push_back(key(id, letter(c, focus == id), 1, theme().panel2));
    }
    if (r == 2) {
      const bool f = focus == "key:delete";
      row.children.push_back(
          key("key:delete", icon("backspace", 22, f ? ink() : white(1), 1.8f), 1, white(0.16f)));
    }
    board.children.push_back(std::move(row));
  }
  const auto word = [&](const std::string& id, const std::string& label) {
    const bool f = focus == id;
    return text(label,
                {.size = 17, .weight = f ? Weight::semibold : Weight::medium, .color = f ? ink() : white(1)});
  };
  View bottom{
      .axis = Axis::row,
      .gap = 8,
      .children = {key("key:123", word("key:123", digits ? "ABC" : "123"), 2, white(0.16f)),
                   key("key:shift", word("key:shift", "Shift"), 2, shifted ? white(0.30f) : white(0.16f)),
                   key("key:space", word("key:space", "Space"), 6, theme().panel2)}};
  board.children.push_back(std::move(bottom));
  return board;
}

View icon_tile(const std::string& icon_name, float size) {
  return {.width = size,
          .height = size,
          .align = Place::centre,
          .justify = Place::centre,
          .fill = theme().raise,
          .radius = size / 4,
          .border = {1, 0.24f},
          .children = {icon(icon_name, size * 0.47f, white(1), 1.5f)}};
}

View busy_pill(const std::string& words) {
  return {.right = 40,
          .bottom = 40,
          .axis = Axis::row,
          .gap = 14,
          .padding = Insets{14, 24, 14, 18},
          .align = Place::centre,
          .fill = theme().panel,
          .radius = 999,
          .saturation = 1.7f,
          .children = {ring(22, 2), text(words, {.size = 17, .weight = Weight::medium})}};
}

View low_power_pill() {
  return {.left = 48,
          .bottom = 40,
          .axis = Axis::row,
          .gap = 10,
          .padding = Insets::xy(20, 12),
          .align = Place::centre,
          .fill = Color::black(0.55f),
          .radius = 999,
          .border = {1, 0.16f},
          .backdrop = 30,
          .children = {text("Check the power supply", {.size = 16, .weight = Weight::medium})}};
}

View hint(const std::string& words, const std::string& icon_name) {
  return {
      .axis = Axis::row,
      .gap = 10,
      .align = Place::centre,
      .children = {icon(icon_name, 18, white(0.55f), 2), text(words, {.size = 15, .color = white(0.55f)})}};
}

View scrim(float top, float bottom) {
  return {.width = fill,
          .height = fill,
          .axis = Axis::overlay,
          .children = {{.width = fill,
                        .height = 160,
                        .left = 0,
                        .top = 0,
                        .fill = Color::black(top),
                        .fill_to = Color::black(0),
                        .gradient = 180},
                       {.width = fill,
                        .height = 380,
                        .left = 0,
                        .bottom = 0,
                        .fill = Color::black(0),
                        .fill_to = Color::black(bottom),
                        .gradient = 180}}};
}

View group(std::vector<View> rows) {
  View g{.width = fill, .gap = 8};
  for (size_t i = 0; i < rows.size(); ++i) {
    g.children.push_back(std::move(rows[i]));
  }
  return g;
}

View dock_tile(const std::string& id, const std::string& icon_name, bool focused, bool badge) {
  View tile = glass_tile(id, focused, {icon(icon_name, 34, focused ? ink() : white(1), 1.6f)}, 158, 90);
  tile.width = fill;
  tile.axis = Axis::overlay;
  if (badge) {
    tile.children.push_back({.width = 10,
                             .height = 10,
                             .right = 10,
                             .top = 10,
                             .fill = accent(),
                             .radius = 5,
                             .border = {2, 0.6f}});
  }
  return tile;
}

View strip_tile(const std::string& id, const std::string& icon_name, const std::string& sub, bool focused) {
  View tile{
      .id = id,
      .focusable = true,
      .group = "strip",
      .width = fill,
      .height = 96,
      .padding = Insets::xy(16, 14),
      .justify = Place::start,
      .fill = theme().panel2,
      .radius = 16,
      .border = {1, focused ? 0 : 0.16f},
      .children = {
          icon(icon_name, 24, focused ? ink() : white(1), 1.8f),
          spacer(),
          {.gap = 2,
           .children = {text(id, {.size = 15,
                                  .weight = focused ? Weight::semibold : Weight::medium,
                                  .color = focused ? ink() : white(1)}),
                        text(sub, {.size = 13, .color = focused ? theme().accent_sub : theme().muted})}}}};
  tile.children[1].width = 1;
  focus_look(tile, focused, 1.06f);
  return tile;
}

View console_status(const std::string& name, const std::string& time, std::optional<bool> online) {
  auto brand = mark(32);
  brand.id.clear();
  View bar{
      .left = 48,
      .right = 48,
      .top = 20,
      .axis = Axis::row,
      .gap = 16,
      .align = Place::centre,
      .children = {brand,
                   text("NEXIQ OS 1",
                        {.size = 13, .weight = Weight::semibold, .color = theme().muted, .tracking = 150})}};
  if (!name.empty())
    bar.children.push_back(text(name, {.size = 16, .weight = Weight::semibold, .max_lines = 1}, 250));
  bar.children.push_back({.width = fill, .height = 1});
  if (online)
    bar.children.push_back(
        text(*online ? "Online" : "Offline", {.size = 15, .color = *online ? theme().ok : theme().warn}));
  if (!time.empty()) bar.children.push_back(text(time, {.size = 16, .weight = Weight::semibold}));
  return bar;
}

View console_footer(const std::string& keys, const std::string& details) {
  return {.left = 48,
          .right = 48,
          .bottom = 17,
          .axis = Axis::row,
          .gap = 12,
          .children = {text(keys, {.size = 14, .color = theme().muted}),
                       {.width = fill, .height = 1},
                       text(details, {.size = 13, .color = theme().muted})}};
}

View settings_page(SettingsPage p) {
  View side{.width = 328,
            .left = 64,
            .top = 120,
            .gap = 16,
            .children = {std::move(p.visual), {.width = 1, .height = 8}}};
  if (!p.crumb.empty())
    side.children.push_back(text(p.crumb, {.size = 14, .color = theme().muted, .tracking = 90}, 328));
  side.children.push_back(text(p.title, {.size = 44, .weight = Weight::heavy}, 328));
  if (!p.hint.empty())
    side.children.push_back(text(p.hint, {.size = 19, .color = theme().muted, .line_height = 1.42f}, 328));
  View panel{.left = 500,
             .right = 64,
             .top = 104,
             .bottom = 80,
             .gap = 8,
             .justify = Place::centre,
             .children = std::move(p.groups)};
  if (!p.footnote.empty())
    panel.children.push_back(text(p.footnote, {.size = 16, .color = theme().muted}, fill));
  return {.width = fill,
          .height = fill,
          .axis = Axis::overlay,
          .fill = theme().bg,
          .children = {console_status(p.caption, p.clock, p.online), std::move(side), std::move(panel),
                       console_footer("↑ ↓  Move     OK  Select     BACK  Return", p.identity)}};
}

View stage(Stage s) {
  View left{.width = 440, .left = 56, .top = s.top, .gap = 18};
  if (!s.icon.empty()) {
    View tile = icon_tile(s.icon);
    tile.padding.bottom = 0;
    left.children.push_back(tile);
  }
  TextStyle heading_style = title();
  heading_style.size = s.title_size;
  left.children.push_back(text(s.title, heading_style, 440));
  if (!s.body.empty()) left.children.push_back(text(s.body, body(), 440));
  if (!s.actions.empty()) {
    View actions{.width = 340, .gap = 10, .padding = Insets{8, 0, 0, 0}, .children = std::move(s.actions)};
    left.children.push_back(std::move(actions));
  }
  if (!s.note.empty())
    left.children.push_back(text(s.note, {.size = 14, .color = white(0.55f), .line_height = 1.5f}, 440));
  if (!s.back_hint.empty()) {
    View h = hint(s.back_hint);
    h.padding.top = 20;
    left.children.push_back(std::move(h));
  }

  View side = std::move(s.side);
  if (!side.right && !side.left) side.right = 56;
  if (!side.top && !side.bottom) side.top = 92;

  View indicator;
  if (s.steps > 0) {
    indicator = {.axis = Axis::row,
                 .gap = 12,
                 .align = Place::centre,
                 .children = {text("Step " + std::to_string(std::min(s.step + 1, s.steps)) + " of " +
                                       std::to_string(s.steps),
                                   {.size = 15, .color = theme().muted}),
                              {.padding = Insets::xy(16, 12),
                               .fill = theme().panel2,
                               .radius = 16,
                               .children = {dots(s.steps, s.step)}}}};
  }
  if (s.status) indicator = std::move(*s.status);
  View header = status_bar("NEXIQ OS 1  ·  Setup", std::move(indicator));
  header.left = header.right = 64;
  header.top = 36;
  left.left = 64;
  return {.width = fill,
          .height = fill,
          .axis = Axis::overlay,
          .fill = theme().bg,
          .children = {std::move(header), std::move(left), std::move(side), console_footer("BACK  Return")}};
}

}  // namespace nexiq::kit
