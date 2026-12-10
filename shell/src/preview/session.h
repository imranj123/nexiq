#pragma once

#include <memory>

#include "app/setup.h"
#include "preview/preview.h"

namespace nexiq {

// A screen kept between calls (nexiq-preview serve): keys move its focus and
// time moves its animations. Or the whole TV: OS 1's App on a fake nexiqd,
// so an agent walks the Setup Assistant as a person with a remote does.
class Session {
 public:
  // One screen, as `render` draws it.
  explicit Session(const Scene& scene);
  // The app, from nexiqd's state (a protocol/player-fixtures document).
  Session(const Json& daemon_state, Size size, bool reduced_motion);
  ~Session();
  Session(const Session&) = delete;
  Session& operator=(const Session&) = delete;

  void press(Key key);
  // Moves time on, a frame at a time (16 ms), as the panel would.
  void advance(int ms);
  Rendered render();

  std::string screen() const;
  std::string focused() const;
  // What the fake nexiqd holds now (what Setup saved); null for a screen.
  Json daemon_state() const;

 private:
  struct Parts;
  void frame();
  const Page& shown_page() const;
  std::unique_ptr<Parts> parts_;
};

}  // namespace nexiq
