#include "content/slides.h"

#include <algorithm>
#include <ctime>

#include "content/layout.h"

namespace nexiq {

std::vector<Slide> slides_of(const ContentProgram& p) {
  std::vector<Slide> out;
  if (p.target_kind == "playlist") {
    const auto list = p.playlists.find(p.target_ref);
    if (list == p.playlists.end() || !list->is_object()) return out;
    const auto items = list->find("items");
    if (items == list->end() || !items->is_array()) return out;
    for (const Json& raw : *items) {
      if (!raw.is_object()) continue;
      Slide s;
      s.duration_ms = std::clamp(raw.value("duration_ms", 10000), 1000, 86400000);
      s.playlist_id = p.target_ref;
      s.item_id = raw.value("item_id", "");
      s.asset_id = raw.value("asset", "");
      if (!s.asset_id.empty()) {
        s.kind = raw.value("kind", "image");
        if (const auto a = p.assets.find(s.asset_id); a != p.assets.end()) s.path = a->second.path;
      } else {
        s.kind = "layout";
        s.layout = raw.value("slide", Json::object());
      }
      out.push_back(std::move(s));
    }
  } else if (p.target_kind == "layout") {
    const auto layout = p.layouts.find(p.target_ref);
    if (layout == p.layouts.end() || !layout->is_object()) return out;
    Slide s;
    s.kind = "layout";
    s.duration_ms = 15000;
    s.layout_id = p.target_ref;
    s.layout = *layout;
    out.push_back(std::move(s));
  }
  return out;
}

std::vector<Slide> playable(const std::vector<Slide>& slides) {
  std::vector<Slide> ready;
  for (const Slide& s : slides) {
    if (s.kind == "layout" || !s.path.empty()) ready.push_back(s);
  }
  return ready;
}

std::string signature_of(const ContentProgram& p) {
  Json sig = Json::array({p.target_kind, p.target_ref});
  for (const Slide& s : slides_of(p)) {
    // What the zones show lives outside the layout: files, playlists, widgets.
    const Json shown = s.kind == "layout" ? expand_layout(s.layout, p) : s.layout;
    sig.push_back({s.item_id, s.asset_id, s.duration_ms, shown, s.path});
  }
  return sig.dump();
}

Json to_json(const PlayRecord& play) {
  const std::time_t t = std::chrono::system_clock::to_time_t(play.started);
  std::tm utc{};
  gmtime_r(&t, &utc);
  char when[32];
  std::strftime(when, sizeof when, "%Y-%m-%dT%H:%M:%SZ", &utc);
  Json j{{"started_at", when}, {"duration_ms", play.duration_ms}, {"outcome", play.outcome}};
  if (!play.playlist_id.empty()) j["playlist_id"] = play.playlist_id;
  if (!play.item_id.empty()) j["item_id"] = play.item_id;
  if (!play.layout_id.empty()) j["layout_id"] = play.layout_id;
  if (!play.asset_id.empty()) j["asset_id"] = play.asset_id;
  return j;
}

}  // namespace nexiq
