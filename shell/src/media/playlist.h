#pragma once

#include <chrono>
#include <filesystem>
#include <functional>
#include <memory>
#include <optional>
#include <span>
#include <utility>
#include <vector>

#include "media/picture.h"
#include "motion/animator.h"
#include "render/texture.h"
#include "ui/layer.h"
#include "ui/screens.h"

namespace nexiq {

class Images;

struct PlaylistItem {
  enum class Kind { image, video, layout };
  Kind kind = Kind::image;
  std::filesystem::path file;
  // How long a picture (or a layout) stays up; a clip plays to its end.
  Millis duration{8000};
  // How it fills the stage: pictures cover it, clips keep their shape inside it.
  std::optional<Fit> fit;
  // A layout's zones (content/layout.h), with what each shows.
  Json layout;
};

// What one playlist item shows. Prepared ahead (ready), started at the
// switch, and finished when its time is up.
class Media {
 public:
  using Clock = std::chrono::steady_clock;
  virtual ~Media() = default;
  virtual bool ready() const = 0;
  virtual bool failed() const = 0;
  virtual void start(Clock::time_point at) = 0;
  // Once a frame; true when the picture changed.
  virtual bool update(Clock::time_point display) = 0;
  // Time left once started, if known.
  virtual std::optional<Nanos> remaining(Clock::time_point display) const = 0;
  virtual bool finished(Clock::time_point display) const = 0;
  virtual std::shared_ptr<const Texture> texture() const = 0;
  // Something drawn with layers rather than one texture (a layout) builds
  // them here, inside the slot.
  virtual void attach(Layer&) {}
};

using OpenMedia = std::function<std::unique_ptr<Media>(const PlaylistItem&)>;

// Pictures from Images and clips from Video, sized for the panel as it is
// when each item is prepared.
OpenMedia open_media(Images& images, std::function<Size()> panel);

// Plays items in order, for ever, on a stage layer. The next item is prepared
// while the current one plays (a picture decoded, a clip paused on its first
// frame), so a cut is gapless and a crossfade lays the next slide over the
// current one. An item that fails is skipped.
class Playlist {
 public:
  using Clock = Media::Clock;
  static constexpr auto lead = std::chrono::seconds(2);

  Playlist(Layer& stage, Animator& animator, OpenMedia open, std::vector<PlaylistItem> items,
           Millis crossfade = Millis(0));
  ~Playlist();

  // Once a frame. True when the picture changed.
  bool update(Clock::time_point display);
  // The item on screen, if any.
  std::optional<size_t> showing() const;
  // Keep a previously presented frame when a later item fails.
  bool unavailable() const { return !current_ && retry_at_ != Clock::time_point::min(); }

  // What happened since the last call: an item came on screen, or one
  // couldn't be shown and was skipped (for proof of play).
  struct Event {
    size_t index;
    bool shown;
    bool interrupted = false;
  };
  std::vector<Event> take_events() { return std::exchange(events_, {}); }

 private:
  struct Slot {
    size_t index = 0;
    std::unique_ptr<Media> media;
    Layer* layer = nullptr;
    bool failed = false;
  };

  void prepare_next(Clock::time_point display);
  void place(Slot& slot);
  static void drop(Slot& slot);
  void switch_to_next(Clock::time_point display);
  bool next_is_due(Clock::time_point display) const;

  Layer& stage_;
  Animator& animator_;
  OpenMedia open_;
  std::vector<PlaylistItem> items_;
  Millis crossfade_;
  std::optional<Slot> current_;
  std::optional<Slot> next_;
  std::vector<Slot> leaving_;
  size_t upcoming_ = 0;
  int failures_in_a_row_ = 0;
  Clock::time_point retry_at_ = Clock::time_point::min();
  std::shared_ptr<bool> alive_ = std::make_shared<bool>(true);
  std::vector<Event> events_;
};

// The panel rate that shows content of this frame rate evenly, if a better
// one than the current is available: 50 Hz for 25 or 50 fps, 24 for film.
std::optional<double> matching_refresh(double fps, double current, std::span<const double> available);

}  // namespace nexiq
