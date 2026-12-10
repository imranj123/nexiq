#pragma once

#include <map>
#include <optional>
#include <span>
#include <string>
#include <vector>

#include "input/keys.h"
#include "render/geometry.h"

namespace nexiq {

// Something that can take focus, where it is on screen, and the row or list
// it belongs to (rows and lists remember their last item).
struct Focusable {
  std::string id;
  Rect bounds;
  std::string group;
};

// The tvOS rule: a press moves to the nearest item that lies in its direction,
// preferring ones in line with the current item. Moving into a row or list
// lands on the item it last had, if that one is in the direction too.
class Focus {
 public:
  const std::string& current() const { return current_; }
  // Keeps the current item if it is still there; else the first one.
  void update(std::span<const Focusable> items);
  // True when focus moved.
  bool move(Key direction, std::span<const Focusable> items);
  void set(const std::string& id, std::span<const Focusable> items);

 private:
  void remember(std::span<const Focusable> items);

  std::string current_;
  std::map<std::string, std::string> last_in_group_;
};

}  // namespace nexiq
