#pragma once

#include <array>
#include <chrono>
#include <functional>
#include <initializer_list>
#include <span>
#include <variant>
#include <vector>

#include "motion/curve.h"
#include "ui/layer.h"

namespace nexiq {

using Motion = std::variant<Tween, Spring>;

// A value at a point of an animation's duration, from 0 to 1.
struct Keyframe {
  float at;
  float value;
};

// Runs every animation of the interface, once a frame. Set layer properties
// inside animate() and they move there instead of jumping:
//
//   animator.animate(tv_motion::focus, [&] { tile.set_scale(1.08f); });
//
// A property that is already moving starts its new animation from where it
// is, at the speed it is going, so interrupted motion never jumps. Reading a
// layer gives where it is now; target() gives where it is going.
class Animator final : public LayerAnimations {
 public:
  using Clock = std::chrono::steady_clock;
  using Done = std::function<void()>;
  static constexpr size_t max_keyframes = 8;

  Animator();
  ~Animator();
  Animator(const Animator&) = delete;
  Animator& operator=(const Animator&) = delete;

  void animate(const Motion& motion, const std::function<void()>& changes, Done done = {});
  void keyframes(Layer& layer, Property property, std::initializer_list<Keyframe> frames, Tween timing,
                 Done done = {});
  void keyframes(Layer& layer, Property property, std::span<const Keyframe> frames, Tween timing,
                 Done done = {});
  // Sets what `changes` sets at once, even inside animate().
  void immediately(const std::function<void()>& changes);
  // Keyframes that start over at the end, until stopped (a spinner).
  void repeat(Layer& layer, Property property, std::initializer_list<Keyframe> frames, Tween timing);
  void stop(Layer& layer, Property property);
  float target(const Layer& layer, Property property) const;
  bool moving(const Layer& layer) const;

  // Reduced motion: position, size, scale and tilt change at once; opacity,
  // colour and shadow fade.
  void set_reduced_motion(bool reduced) { reduced_ = reduced; }

  // Moves everything to where it is at `now`, the time the next frame shows.
  // True while anything is still moving.
  bool tick(Clock::time_point now);
  bool running() const { return !channels_.empty(); }
  size_t animations() const { return channels_.size(); }

  bool capture(Layer& layer, Property property, float to) override;
  void forget(Layer& layer) override;

 private:
  enum class Kind : uint8_t { tween, spring, keys };

  struct Channel {
    Channel(Layer& l, Property p, Kind k) : layer(&l), property(p), kind(k) {}

    Layer* layer;
    Property property;
    Kind kind;
    bool scheduled = false;
    bool started = false;
    bool finished = false;
    bool repeats = false;
    int group = -1;
    Clock::time_point begin{};
    Millis delay{};
    float from = 0, to = 0, launch = 0, value = 0, velocity = 0;
    Tween tween;
    Spring spring;
    std::array<Keyframe, max_keyframes> keys{};
    size_t key_count = 0;
  };

  struct Group {
    int remaining = 0;
    Done done;
  };

  void add(Channel channel);
  void start(size_t index, Clock::time_point now);
  void evaluate(Channel& c, Clock::time_point now);
  void finish(Channel& c);
  int open_group(Done done);
  void release_finished();

  std::vector<Channel> channels_;
  std::vector<Group> groups_;
  const Motion* motion_ = nullptr;
  int group_ = -1;
  bool reduced_ = false;
};

}  // namespace nexiq
