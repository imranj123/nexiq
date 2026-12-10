#pragma once

#include <chrono>

namespace nexiq {

// When the frame being built will be on screen, from when the last ones were.
// Animations are evaluated at that time, so motion stays even under load.
class FrameClock {
 public:
  using Clock = std::chrono::steady_clock;

  void presented(Clock::time_point at);
  Clock::time_point next(Clock::time_point now) const;
  Clock::duration period() const { return period_; }

 private:
  Clock::time_point last_{};
  bool shown_ = false;
  Clock::duration period_ = std::chrono::microseconds(16667);
};

}  // namespace nexiq
