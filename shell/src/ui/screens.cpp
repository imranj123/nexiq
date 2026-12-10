#include "ui/screens.h"

#include <algorithm>
#include <stdexcept>

namespace nexiq {

void add_all_screens(Screens& screens);

void Screens::add(Screen screen) {
  if (find(screen.id)) throw std::logic_error("two screens are called " + screen.id);
  screens_.push_back(std::move(screen));
}

const Screen* Screens::find(std::string_view id) const {
  const auto it = std::ranges::find(screens_, id, &Screen::id);
  return it == screens_.end() ? nullptr : &*it;
}

std::vector<std::string> Screens::ids() const {
  std::vector<std::string> ids;
  for (const Screen& s : screens_) ids.push_back(s.id);
  return ids;
}

const Screens& screens() {
  static const Screens all = [] {
    Screens s;
    add_all_screens(s);
    return s;
  }();
  return all;
}

}  // namespace nexiq
