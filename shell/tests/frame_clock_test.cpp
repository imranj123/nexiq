#include "core/frame_clock.h"

#include <gtest/gtest.h>

namespace nexiq {
namespace {

using namespace std::chrono_literals;
using Time = FrameClock::Clock::time_point;

TEST(FrameClock, TheNextFrameIsOnePeriodAfterTheLast) {
  FrameClock clock;
  const Time t{1s};
  clock.presented(t);
  EXPECT_EQ(clock.next(t + 2ms), t + clock.period());
}

TEST(FrameClock, LearnsAFiftyHertzPanel) {
  FrameClock clock;
  Time t{1s};
  for (int i = 0; i < 60; ++i) clock.presented(t += 20ms);
  const std::chrono::duration<double, std::milli> period = clock.period();
  EXPECT_NEAR(period.count(), 20, 0.1);
}

TEST(FrameClock, ADroppedFrameDoesNotChangeThePeriod) {
  FrameClock clock;
  const auto period = clock.period();
  clock.presented(Time{1s});
  clock.presented(Time{1s} + 2 * period);
  EXPECT_EQ(clock.period(), period);
}

TEST(FrameClock, AfterIdleTheNextFrameIsNow) {
  FrameClock clock;
  clock.presented(Time{1s});
  EXPECT_EQ(clock.next(Time{5s}), Time{5s});
}

}  // namespace
}  // namespace nexiq
