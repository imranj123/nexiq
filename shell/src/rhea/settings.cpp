#include "rhea/settings.h"

#include <algorithm>

#include "rhea/host.h"
#include "ui/theme.h"

namespace nexiq::rhea {
namespace {

void background(Rid widget, Color color) {
  Rborder_set_background(widget, color.r, color.g, color.b, color.a);
}

// Rhea owns layout. NEXIQ shapes text and rasterizes its existing icon set
// into the viewport, so the same artwork and fonts work on a Pi and in previews.
struct Item {
  std::string text;
  TextStyle style;
  bool icon = false;
};

class SettingsPage {
 public:
  SettingsPage(const Json& entries, const std::string& focus, Size size, int columns, int height, int gap,
               bool tiles)
      : window_(size) {
    const uint8_t clear[4]{};
    transparent_ = Rtexture_create_from_pixels(clear, 1, 1);
    const Rid groups = Rwidget_create(R_WIDGET_VBOX);
    Rpanel_set_spacing(groups, static_cast<float>(gap));
    Rid line = R_INVALID_ID;
    int index = 0;
    const auto& t = theme();
    const float item_width =
        static_cast<float>(size.width - (columns - 1) * gap) / static_cast<float>(columns);
    for (const auto& row : entries) {
      if (index++ % columns == 0) {
        line = Rwidget_add_child(groups, Rwidget_create(R_WIDGET_HBOX));
        Rpanel_set_spacing(line, static_cast<float>(gap));
      }
      const auto label = row.value("label", "");
      const auto id = row.value("id", label);
      const auto glyph = row.value("icon", "");
      const auto value = row.value("value", "");
      const auto detail = row.value("detail", "");
      const bool focused = id == focus;
      const bool danger = row.value("danger", false);
      const Color ink = focused ? t.accent_ink : danger ? t.bad : t.text;
      const Color supporting = focused ? t.accent_sub : row.value("healthy", false) ? t.ok : t.muted;
      const Rid border = Rwidget_add_child(line, Rwidget_create(R_WIDGET_BORDER));
      Rwidget_set_size(border, item_width, static_cast<float>(height));
      Rwidget_set_focusable(border, R_TRUE);
      const float radius = tiles ? 22 : 16;
      Rborder_set_corner_radius(border, radius, radius, radius, radius);
      background(border, focused ? (!detail.empty() && danger ? t.bad : t.accent)
                         : tiles ? t.panel
                                 : t.panel2);
      const Rid contents = Rwidget_add_child(border, Rwidget_create(tiles ? R_WIDGET_VBOX : R_WIDGET_HBOX));
      if (tiles) {
        Rborder_set_padding(border, 28, 25, 28, 18);
        const Rid tile_icon =
            item(contents, {glyph, {.color = focused ? t.accent_ink : t.accent}, true}, 34, 34);
        Rslot_set_halign(tile_icon, R_HALIGN_LEFT);
        const Rid space = Rwidget_add_child(contents, Rwidget_create(R_WIDGET_VBOX));
        Rslot_set_fill(space, 1);
        item(contents, {label, {.size = 26, .weight = Weight::semibold, .color = ink, .max_lines = 1}}, -1,
             34);
        item(contents, {value, {.size = 17, .color = supporting, .max_lines = 1}}, -1, 26);
      } else if (columns == 3) {
        // The PIN grid uses centred numerals and symbol keys. Keep the
        // action names in the focus/preview tree.
        const Rid key =
            glyph.empty()
                ? item(
                      contents,
                      {label, {.size = 24, .weight = Weight::semibold, .color = ink, .align = Align::centre}},
                      -1, 30)
                : item(contents, {glyph, {.color = focused ? ink : t.accent}, true}, 24, 24);
        if (glyph.empty()) {
          Rslot_set_fill(key, 1);
        } else {
          Rborder_set_padding(border, (item_width - 24) / 2, 0, (item_width - 24) / 2, 0);
        }
      } else {
        Rborder_set_padding(border, 18, 0, 18, 0);
        Rpanel_set_spacing(contents, 12);
        if (!glyph.empty())
          item(contents,
               {glyph,
                {.color = focused                     ? ink
                          : danger && !detail.empty() ? t.bad
                                                      : t.muted},
                true},
               24, 24);
        if (columns == 4 || !detail.empty()) {
          const Rid copy = Rwidget_add_child(contents, Rwidget_create(R_WIDGET_VBOX));
          Rslot_set_fill(copy, 1);
          Rslot_set_valign(copy, R_VALIGN_CENTER);
          item(copy,
               {label,
                {.size = detail.empty() ? 18.f : 21.f,
                 .weight = Weight::semibold,
                 .color = ink,
                 .max_lines = 1}},
               -1, detail.empty() ? 24.f : 27.f);
          item(copy,
               {detail.empty() ? value : detail,
                {.size = detail.empty() ? 14.f : 16.f,
                 .color = !detail.empty() && focused ? ink : supporting,
                 .max_lines = 1}},
               -1, 20);
        } else {
          const Rid label_widget =
              item(contents, {label, {.size = 21, .weight = Weight::semibold, .color = ink, .max_lines = 1}},
                   -1, 28);
          Rslot_set_fill(label_widget, 1);
          if (!value.empty())
            item(contents, {value, {.size = 17, .color = supporting, .align = Align::end, .max_lines = 1}},
                 std::min(230.0f, item_width * 0.39f), 24);
        }
        if (columns != 4 && (row.value("check", false) || row.value("chevron", false)))
          item(contents,
               {row.value("check", false) ? "check" : "chevron-right",
                {.color = focused ? ink : t.muted},
                true},
               19, 19);
      }
      rows_.push_back({id, label, border});
    }
    window_.content(groups);
    window_.update();
  }

  ~SettingsPage() { Rtexture_destroy(transparent_); }

  View view() const {
    View canvas{.id = "rhea-settings",
                .width = static_cast<float>(window_.frame().width),
                .height = static_cast<float>(window_.frame().height),
                .axis = Axis::overlay};
    // Only Rhea paints the rows. The shell uses their geometry for remote
    // focus, stable action IDs and previews.
    for (const auto& [id, label, widget] : rows_) {
      float x, y, width, height;
      Rwidget_get_rect(widget, &x, &y, &width, &height);
      canvas.children.push_back({.id = id,
                                 .focusable = true,
                                 .group = "settings",
                                 .width = width,
                                 .height = height,
                                 .left = x,
                                 .top = y,
                                 .semantic_text = label});
    }
    return canvas;
  }

  void draw(Painter& painter, Fonts& fonts, Icons& icons) {
    renderer_.draw(window_.frame(), painter, fonts, &icons);
  }

 private:
  Rid item(Rid parent, Item value, float width, float height) {
    auto payload = std::make_unique<Item>(std::move(value));
    const Rid widget = Rwidget_add_child(parent, Rwidget_create(R_WIDGET_VIEWPORT));
    Rwidget_set_focusable(widget, R_FALSE);
    Rwidget_set_size(widget, width, height);
    Rslot_set_valign(widget, R_VALIGN_CENTER);
    Rviewport_set_texture(widget, transparent_);
    Rviewport_set_draw_callback(
        widget,
        [](const RViewportDrawInfo* info, void* data) {
          auto& context = *static_cast<DrawContext*>(info->command_buffer);
          const auto& item = *static_cast<Item*>(data);
          const Vec2 units = context.painter.units();
          const float sx = units.x / static_cast<float>(info->framebuffer_width);
          const float sy = units.y / static_cast<float>(info->framebuffer_height);
          const Rect rect{static_cast<float>(info->x) * sx, static_cast<float>(info->y) * sy,
                          static_cast<float>(info->width) * sx, static_cast<float>(info->height) * sy};
          if (item.icon) {
            if (context.icons) context.icons->draw(context.painter, item.text, rect, item.style.color);
          } else {
            const auto layout = context.fonts.layout(item.text, item.style, rect.width);
            context.fonts.draw(context.painter, layout, {rect.x, rect.y}, item.style.color);
          }
        },
        payload.get());
    items_.push_back(std::move(payload));
    return widget;
  }

  std::vector<std::unique_ptr<Item>> items_;
  Window window_;
  Rid transparent_ = R_INVALID_ID;
  Renderer renderer_;
  struct Row {
    std::string id;
    std::string label;
    Rid widget;
  };
  std::vector<Row> rows_;
};

}  // namespace

View controls(const Json& entries, const std::string& focus, int width, int columns, int row_height, int gap,
              bool tiles) {
  const int rows = (static_cast<int>(entries.size()) + columns - 1) / columns;
  if (rows == 0) return {};
  auto page = std::make_shared<SettingsPage>(entries, focus, Size{width, rows * (row_height + gap) - gap},
                                             columns, row_height, gap, tiles);
  View canvas = page->view();
  canvas.host_paint = [page](Painter& painter, Vec2, Fonts& fonts, Icons& icons) {
    page->draw(painter, fonts, icons);
  };
  return canvas;
}

}  // namespace nexiq::rhea
