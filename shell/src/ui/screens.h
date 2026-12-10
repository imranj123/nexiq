#pragma once

#include <functional>
#include <map>
#include <nlohmann/json.hpp>
#include <string>
#include <vector>

#include "ui/view.h"

namespace nexiq {

using Json = nlohmann::json;

// A screen or overlay: an id (`setup.region`, `home`), the view it shows for
// a state, and sample states by name, which the window, the tests and the
// preview all open it with.
struct Screen {
  std::string id;
  std::function<View(const Json& state)> view;
  std::map<std::string, Json> fixtures;
  bool full_bleed = false;
  std::filesystem::path backdrop;
};

// A screen whose state is a plain struct, read from JSON with a from_json
// beside it.
template <class State>
Screen screen(std::string id, View (*view)(const State&), std::map<std::string, Json> fixtures) {
  return {std::move(id), [view](const Json& state) { return view(state.get<State>()); }, std::move(fixtures)};
}

class Screens {
 public:
  void add(Screen screen);
  const Screen* find(std::string_view id) const;
  std::vector<std::string> ids() const;

 private:
  std::vector<Screen> screens_;
};

// Every screen the shell has; a new screen adds one line in screens/all.cpp.
const Screens& screens();

}  // namespace nexiq
