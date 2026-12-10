#pragma once

#include <chrono>

namespace nexiq {

using Millis = std::chrono::milliseconds;
using Nanos = std::chrono::nanoseconds;

// A CSS-style cubic Bézier easing from (0, 0) to (1, 1).
struct Bezier {
  float x1, y1, x2, y2;

  float at(float progress) const;
  // dy/dx at that progress.
  float slope(float progress) const;
};

namespace curves {
inline constexpr Bezier linear{0, 0, 1, 1};
inline constexpr Bezier ease_out{0.215f, 0.61f, 0.355f, 1};  // easeOutCubic
inline constexpr Bezier ease_in_out{0.645f, 0.045f, 0.355f, 1};
inline constexpr Bezier ease_in{0.55f, 0.055f, 0.675f, 0.19f};
}  // namespace curves

struct Tween {
  Millis duration{180};
  Bezier curve = curves::ease_out;
  Millis delay{};
};

// A spring described the way designers tune one: how long it takes to get
// there (response, seconds) and how much it settles before (damping ratio:
// 1 arrives without overshoot, lower bounces).
struct Spring {
  float response = 0.35f;
  float damping = 0.86f;
  Millis delay{};
};

// Where a spring is after `seconds`, measured from its target.
struct SpringState {
  float offset;
  float velocity;
};
SpringState spring_at(const Spring& spring, float offset, float velocity, float seconds);

// The interface's motion, matching OS 0's TvMotion where it has one.
namespace tv_motion {
inline constexpr Spring focus{0.35f, 0.86f};
inline constexpr Spring page{0.34f, 0.82f};
inline constexpr Spring setup{0.42f, 0.80f};
inline constexpr Millis setup_stagger{40};
inline constexpr Tween fade{Millis(180)};
inline constexpr Tween push{Millis(320)};
inline constexpr Tween slide{Millis(400), curves::ease_in_out};
inline constexpr float push_dx = 24;
}  // namespace tv_motion

}  // namespace nexiq
