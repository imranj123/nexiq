#pragma once

#include <optional>
#include <string>
#include <vector>

#include "ui/screens.h"

namespace nexiq {
class Animator;
class Layer;
}  // namespace nexiq

namespace nexiq {

// protocol/shell-preview/schemas/scene.schema.json
struct Scene {
  std::string screen;
  std::string fixture = "default";
  std::optional<Json> state;
  std::string focus;
  int time_ms = 0;
  Size size{1280, 720};
  std::string board = "pi5";
  bool reduced_motion = false;
};

Scene scene_from(const Json& json);
Json to_json(const Scene& scene);

struct Rendered {
  std::vector<uint8_t> png;
  Json tree;  // protocol/shell-preview/schemas/tree.schema.json
};

// Draws the scene offscreen with the current GL context. The same scene gives
// the same bytes.
Rendered render(const Scene& scene);

// A layer tree as protocol/shell-preview's tree.schema.json describes it.
Json describe_layers(const Layer& root, const std::string& focused, const Animator& animator);

// Every screen and its fixtures.
Json list_screens();

std::vector<uint8_t> encode_png(Size size, const std::vector<uint8_t>& rgba);

}  // namespace nexiq
