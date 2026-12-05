#include "core/frame_clock.h"

namespace nexiq {

void FrameClock::presented(Clock::time_point at) {
  if (shown_) {
    const auto gap = at - last_;
    if (gap > period_ / 2 && gap < period_ * 3 / 2) period_ = (period_ * 7 + gap) / 8;
  }
  last_ = at;
  shown_ = true;
}

FrameClock::Clock::time_point FrameClock::next(Clock::time_point now) const {
  if (!shown_ || last_ + period_ < now) return now;
  return last_ + period_;
}

}  // namespace nexiq
