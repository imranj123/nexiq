#pragma once

#include <memory>
#include <string>
#include <vector>

#include "motion/animator.h"
#include "ui/focus.h"
#include "ui/screens.h"
#include "ui/view.h"

namespace nexiq {

// Puts screens on the stage. Showing the screen that is up again re-renders
// it (changes move on the focus spring). Each view animates its own entrance
// over a coordinated crossfade when the page changes. Each page keeps its focus, which the screen reads as
// `focus` in its state, and opens on `initial_focus` when its state names one; a focus move tilts a tile
// toward the press.
class ScreenHost {
 public:
  ScreenHost(Layer& stage, Fonts& fonts, Images& images, Icons& icons, Animator& animator);
  ~ScreenHost();
  ScreenHost(const ScreenHost&) = delete;
  ScreenHost& operator=(const ScreenHost&) = delete;

  void resize(Vec2 design, float density);
  // `key` names the page (the screen's id unless given): another key is
  // another page, even on the same screen.
  void show(const Screen& screen, Json state, const std::string& key = {});
  // Nothing on this host: the page that is up fades out.
  void clear();
  // Arrows move focus (true when it moved); other keys are the app's.
  bool press(Key key);
  const std::string& focused() const;
  const std::string& screen() const;
  void update();
  bool complete() const;
  const std::vector<Focusable>& focusables() const;
  Layer& layer() { return stage_; }

 private:
  struct Page;
  void render(Page& page, bool animate);
  std::string key_;
  void position(Page& page);
  void leave(std::unique_ptr<Page> page, Millis delay = {});
  Layer* item_on(const Page* page, const std::string& id) const;

  Layer& stage_;
  Fonts& fonts_;
  Images& images_;
  Icons& icons_;
  Animator& animator_;
  Vec2 design_{1280, 720};
  float density_ = 1;
  std::unique_ptr<Page> page_;
  std::vector<std::unique_ptr<Page>> leaving_;
  std::shared_ptr<bool> alive_ = std::make_shared<bool>(true);
};

}  // namespace nexiq
