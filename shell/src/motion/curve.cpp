#include "motion/curve.h"

#include <algorithm>
#include <cmath>
#include <numbers>

namespace nexiq {
namespace {

struct Cubic {
  float a, b, c;
  Cubic(float p1, float p2) : a(1 + 3 * p1 - 3 * p2), b(3 * p2 - 6 * p1), c(3 * p1) {}
  float at(float t) const { return ((a * t + b) * t + c) * t; }
  float slope(float t) const { return (3 * a * t + 2 * b) * t + c; }
};

float solve(const Cubic& x, float target) {
  float t = target;
  for (int i = 0; i < 8; ++i) {
    const float error = x.at(t) - target;
    if (std::abs(error) < 1e-6f) return t;
    const float d = x.slope(t);
    if (std::abs(d) < 1e-6f) break;
    t -= error / d;
  }
  float low = 0, high = 1;
  t = target;
  for (int i = 0; i < 32 && high - low > 1e-6f; ++i) {
    (x.at(t) < target ? low : high) = t;
    t = (low + high) / 2;
  }
  return t;
}

}  // namespace

float Bezier::at(float progress) const {
  if (progress <= 0) return 0;
  if (progress >= 1) return 1;
  return Cubic(y1, y2).at(solve(Cubic(x1, x2), progress));
}

float Bezier::slope(float progress) const {
  const Cubic x(x1, x2);
  const float t = solve(x, std::clamp(progress, 0.0f, 1.0f));
  const float dx = x.slope(t);
  return dx > 1e-6f ? Cubic(y1, y2).slope(t) / dx : 0;
}

SpringState spring_at(const Spring& spring, float offset, float velocity, float seconds) {
  const float w = 2 * std::numbers::pi_v<float> / std::max(spring.response, 1e-3f);
  const float z = spring.damping;
  const float t = seconds;
  if (std::abs(z - 1) < 1e-3f) {
    const float e = std::exp(-w * t);
    const float c = velocity + w * offset;
    return {e * (offset + c * t), e * (velocity - w * c * t)};
  }
  if (z < 1) {
    const float wd = w * std::sqrt(1 - z * z);
    const float e = std::exp(-z * w * t);
    const float b = (velocity + z * w * offset) / wd;
    const float cos = std::cos(wd * t);
    const float sin = std::sin(wd * t);
    return {e * (offset * cos + b * sin), e * (velocity * cos - (offset * wd + z * w * b) * sin)};
  }
  const float root = std::sqrt(z * z - 1);
  const float r1 = -w * (z - root);
  const float r2 = -w * (z + root);
  const float c2 = (velocity - r1 * offset) / (r2 - r1);
  const float c1 = offset - c2;
  const float e1 = std::exp(r1 * t);
  const float e2 = std::exp(r2 * t);
  return {c1 * e1 + c2 * e2, r1 * c1 * e1 + r2 * c2 * e2};
}

}  // namespace nexiq
