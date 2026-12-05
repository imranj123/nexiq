#pragma once

#include <chrono>
#include <optional>
#include <string>
#include <vector>

#include "daemon/models.h"

namespace nexiq {

// One thing the content shows, and what proof of play says about it
// (OS 0's Program.slides()).
struct Slide {
  std::string kind;  // image, video or layout
  std::string path;  // the cached file (pictures and clips play from it)
  int duration_ms = 10000;
  std::string playlist_id, item_id, layout_id, asset_id;
  Json layout;  // a layout's zones, for layout slides
};

std::vector<Slide> slides_of(const ContentProgram& program);
// What can play now: pictures and clips whose files are cached.
std::vector<Slide> playable(const std::vector<Slide>& slides);
// Changes only when what plays changes (so a new manifest with the same
// playlist doesn't start it over).
std::string signature_of(const ContentProgram& program);

// A slide shown, for /v1/player/pop.
struct PlayRecord {
  std::chrono::system_clock::time_point started;
  int duration_ms = 0;
  std::string outcome = "played";  // played, skipped or error
  std::string playlist_id, item_id, layout_id, asset_id;
};
Json to_json(const PlayRecord& play);

}  // namespace nexiq
