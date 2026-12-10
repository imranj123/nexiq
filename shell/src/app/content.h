#pragma once

#include <memory>
#include <optional>

#include "app/setup.h"
#include "content/layout.h"
#include "content/slides.h"
#include "media/playlist.h"
#include "ui/host.h"

namespace nexiq {

// What plays: the program nexiqd gives, drawn on its own stage. It runs in
// nexiq-content on a device (a crash there leaves the system interface
// working) and inside the shell in a developer's window. With nothing to
// play it shows the empty-content screen. Each slide shown is reported for proof of play.
class ContentApp {
 public:
  using Clock = std::chrono::steady_clock;
  static constexpr auto report_every = std::chrono::seconds(30);

  ContentApp(Layer& stage, Fonts& fonts, Images& images, Icons& icons, Animator& animator,
             DaemonActions* daemon = nullptr);
  ~ContentApp();

  void resize(Vec2 design, float density);
  void news(const DaemonNews& news, Clock::time_point now);
  void press(Key key);
  void update(Clock::time_point display);
  bool complete() const { return host_.complete(); }
  bool playing() const { return playlist_ != nullptr; }
  // The page over the slides (empty, updating), when there is one.
  const Page& shown() const { return shown_; }

 private:
  void start(std::vector<Slide> slides);
  void end_play(const std::string& outcome);
  void report(Clock::time_point now, bool all);
  void show_page();

  Layer& slides_layer_;
  ScreenHost host_;
  Images& images_;
  Fonts& fonts_;
  Icons& icons_;
  Animator& animator_;
  DaemonActions* daemon_;
  Vec2 design_{1280, 720};
  float density_ = 1;
  std::optional<DeviceState> state_;
  std::optional<ContentProgram> program_;
  std::string signature_;
  bool known_ = false;
  std::vector<Slide> slides_;
  std::unique_ptr<Playlist> playlist_;
  std::optional<PlayRecord> current_;
  std::vector<PlayRecord> plays_;
  Clock::time_point reported_at_{};
  Page shown_;
};

}  // namespace nexiq
