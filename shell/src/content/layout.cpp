#include "content/layout.h"

#include <algorithm>

#include "media/images.h"

namespace nexiq {
namespace {

Color color_of(const Json& value) {
  if (!value.is_string()) return Color::black(1);
  const std::string raw = value.get<std::string>();
  if (raw.size() != 7 || raw[0] != '#') return Color::black(1);
  try {
    return Color::hex(static_cast<unsigned>(std::stoul(raw.substr(1), nullptr, 16)));
  } catch (...) {
    return Color::black(1);
  }
}

float number(const Json& j, const char* key, float otherwise) {
  const auto it = j.find(key);
  return it != j.end() && it->is_number() ? it->get<float>() : otherwise;
}

std::optional<Fit> fit_of(const Json& zone) {
  const std::string fit = zone.value("fit", "contain");
  if (fit == "cover" || fit == "fill") return Fit::cover;
  return Fit::contain;
}

// A menu's pictures are the program's cached assets (OS 0's _withMenuImages):
// each item, element and card part with a media id gets its file.
template <typename Find>
Json with_menu_pictures(Json widget, const Find& asset) {
  if (widget.value("type", "") != "menu") return widget;
  const auto config = widget.find("config");
  if (config == widget.end() || !config->is_object()) return widget;
  const auto menu = config->find("menu");
  if (menu == config->end() || !menu->is_object()) return widget;
  const auto picture = [&](Json& j, const char* id_key, const char* path_key) {
    if (const auto* a = asset(j.value(id_key, Json())); a && a->cached && !a->path.empty())
      j[path_key] = a->path;
  };
  if (auto sections = menu->find("sections"); sections != menu->end() && sections->is_array()) {
    for (Json& section : *sections) {
      if (!section.is_object() || !section.contains("items") || !section["items"].is_array()) continue;
      for (Json& item : section["items"]) {
        if (!item.is_object()) continue;
        picture(item, "media_id", "image_path");
        picture(item, "motion_id", "motion_path");
      }
    }
  }
  if (auto style = menu->find("style"); style != menu->end() && style->is_object()) {
    if (auto elements = style->find("elements"); elements != style->end() && elements->is_array()) {
      for (Json& el : *elements) {
        if (!el.is_object()) continue;
        picture(el, "media_id", "image_path");
        if (!el.contains("parts") || !el["parts"].is_array()) continue;
        for (Json& part : el["parts"]) {
          if (part.is_object()) picture(part, "media_id", "image_path");
        }
      }
    }
  }
  return widget;
}

}  // namespace

Json expand_layout(const Json& layout, const ContentProgram& p) {
  Json zones = Json::array();
  const auto asset = [&](const Json& id) -> const Asset* {
    if (!id.is_string()) return nullptr;
    const auto a = p.assets.find(id.get<std::string>());
    return a == p.assets.end() ? nullptr : &a->second;
  };
  for (const Json& raw : layout.value("zones", Json::array())) {
    if (!raw.is_object()) continue;
    Json zone{{"id", raw.value("id", "")},
              {"name", raw.value("name", "")},
              {"x", number(raw, "x", 0)},
              {"y", number(raw, "y", 0)},
              {"w", number(raw, "w", 100)},
              {"h", number(raw, "h", 100)},
              {"z", number(raw, "z", 0)},
              {"fit", raw.value("fit", "contain")},
              {"background", raw.value("background", "")}};
    const Json content = raw.value("content", Json::object());
    const Json ref = content.value("ref", Json());
    const std::string kind = content.value("kind", "");
    if (kind == "widget" && ref.is_string()) {
      if (const auto w = p.widgets.find(ref.get<std::string>()); w != p.widgets.end()) {
        zone["widget"] = with_menu_pictures(*w, asset);
      }
    } else if (kind == "media") {
      if (const Asset* a = asset(ref)) zone["media"] = {{"path", a->path}, {"kind", a->kind}};
    } else if (kind == "playlist" && ref.is_string()) {
      if (const auto pl = p.playlists.find(ref.get<std::string>()); pl != p.playlists.end()) {
        Json items = Json::array();
        for (const Json& it : pl->value("items", Json::array())) {
          if (const Asset* a = it.is_object() ? asset(it.value("asset", Json())) : nullptr;
              a && !a->path.empty()) {
            items.push_back(
                {{"path", a->path}, {"kind", a->kind}, {"duration_ms", it.value("duration_ms", 10000)}});
          }
        }
        zone["playlist"] = {{"name", pl->value("name", "")}, {"items", items}};
      }
    }
    zones.push_back(std::move(zone));
  }
  return {{"name", layout.value("name", "")}, {"template", layout.value("template", "")}, {"zones", zones}};
}

struct LayoutMedia::Zone {
  Json spec;
  Layer* layer = nullptr;
  std::unique_ptr<Playlist> playlist;
  std::unique_ptr<Tree> tree;
  Widget kind;
  Json widget;
  std::optional<std::string> drawn_key;
  Vec2 drawn_size;

  ~Zone() {
    playlist.reset();
    tree.reset();
  }
};

LayoutMedia::LayoutMedia(Json layout, Kit kit, Millis duration, bool alone)
    : layout_(std::move(layout)), kit_(kit), duration_(duration), alone_(alone) {}

LayoutMedia::~LayoutMedia() { zones_.clear(); }

void LayoutMedia::attach(Layer& slot) {
  slot_ = &slot;
  attached_at_ = Clock::now();
  slot.set_fill(Color::black(1));
  std::vector<Json> specs;
  for (const Json& z : layout_.value("zones", Json::array())) specs.push_back(z);
  std::ranges::stable_sort(specs, {}, [](const Json& z) { return z.value("z", 0.0f); });
  for (Json& spec : specs) {
    auto zone = std::make_unique<Zone>();
    zone->layer = &slot.add(spec.value("id", "zone"));
    zone->layer->set_fill(color_of(spec.value("background", Json())));
    zone->spec = spec;
    Layer& stage = *zone->layer;
    const auto panel = [layer = zone->layer, density = kit_.density] {
      return Size{static_cast<int>(layer->frame().width * density),
                  static_cast<int>(layer->frame().height * density)};
    };
    std::vector<PlaylistItem> items;
    if (spec.contains("media")) {
      const Json& m = spec["media"];
      if (!m.value("path", "").empty()) {
        items.push_back(
            {m.value("kind", "image") == "video" ? PlaylistItem::Kind::video : PlaylistItem::Kind::image,
             m.value("path", ""), Millis(86400000), fit_of(spec)});
      }
    } else if (spec.contains("playlist")) {
      for (const Json& it : spec["playlist"].value("items", Json::array())) {
        items.push_back(
            {it.value("kind", "image") == "video" ? PlaylistItem::Kind::video : PlaylistItem::Kind::image,
             it.value("path", ""), Millis(std::clamp(it.value("duration_ms", 10000), 1000, 86400000)),
             fit_of(spec)});
      }
    }
    if (!items.empty()) {
      zone->playlist = std::make_unique<Playlist>(stage, kit_.animator, open_media(kit_.images, panel),
                                                  std::move(items), Millis(600));
    } else {
      zone->widget = spec.value("widget", Json::object());
      const std::string type = zone->widget.value("type", "");
      zone->kind = widget_for(type.empty() ? "label" : type);
      if (type.empty()) {
        const std::string title = spec.contains("playlist") ? spec["playlist"].value("name", "") : "";
        zone->widget = {{"type", "label"},
                        {"name", title.empty() ? spec.value("name", "") : title},
                        {"faint", title.empty()}};
      }
      zone->tree = std::make_unique<Tree>(stage, kit_.fonts, kit_.images, kit_.icons);
      zone->tree->set_density(kit_.density);
      zone->tree->set_animator(&kit_.animator);
    }
    zones_.push_back(std::move(zone));
  }
  lay_out();
}

void LayoutMedia::lay_out() {
  if (!slot_) return;
  const Rect f = slot_->frame();
  for (auto& z : zones_) {
    const Json& s = z->spec;
    z->layer->set_frame({f.width * s.value("x", 0.0f) / 100, f.height * s.value("y", 0.0f) / 100,
                         f.width * s.value("w", 100.0f) / 100, f.height * s.value("h", 100.0f) / 100});
  }
}

bool LayoutMedia::update(Clock::time_point display) {
  lay_out();
  const auto now = std::chrono::system_clock::now();
  const auto shown = std::chrono::duration_cast<Millis>(display - (started_ ? *started_ : attached_at_));
  for (auto& z : zones_) {
    if (z->playlist) {
      z->playlist->update(display);
      // The enclosing layout is reported as one play. Drain zone events so
      // a looping layout doesn't accumulate an unbounded play history.
      z->playlist->take_events();
    }
    if (!z->tree) continue;
    const Rect f = z->layer->frame();
    const WidgetContext context{now, std::max(Millis(0), shown), {f.width, f.height}};
    std::string key = z->kind.key ? z->kind.key(z->widget, context) : std::string();
    if (z->kind.view && (key != z->drawn_key || f.width != z->drawn_size.x || f.height != z->drawn_size.y)) {
      z->tree->show(z->kind.view(z->widget, context), context.size, &kit_.animator);
      z->drawn_key = std::move(key);
      z->drawn_size = context.size;
    }
    z->tree->update();
  }
  return false;
}

std::optional<Nanos> LayoutMedia::remaining(Clock::time_point display) const {
  if (!started_ || alone_) return std::nullopt;
  return std::max(Nanos(0), std::chrono::duration_cast<Nanos>(*started_ + duration_ - display));
}

bool LayoutMedia::finished(Clock::time_point display) const {
  return started_ && !alone_ && display >= *started_ + duration_;
}

}  // namespace nexiq
