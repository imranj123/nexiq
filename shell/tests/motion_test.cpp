#include <gtest/gtest.h>

#include <atomic>
#include <chrono>
#include <cstdlib>
#include <new>

#include "motion/animator.h"

namespace {
std::atomic<long> allocations{0};
}

// Counts every allocation, so a test can show frames make none. Every form is
// replaced, so none pairs with the sanitizer's own.
void* operator new(std::size_t size) {
  allocations.fetch_add(1, std::memory_order_relaxed);
  if (void* p = std::malloc(size ? size : 1)) return p;
  throw std::bad_alloc();
}
void* operator new[](std::size_t size) { return operator new(size); }
void* operator new(std::size_t size, const std::nothrow_t&) noexcept {
  allocations.fetch_add(1, std::memory_order_relaxed);
  return std::malloc(size ? size : 1);
}
void* operator new[](std::size_t size, const std::nothrow_t& tag) noexcept { return operator new(size, tag); }
void operator delete(void* p) noexcept { std::free(p); }
void operator delete[](void* p) noexcept { std::free(p); }
void operator delete(void* p, std::size_t) noexcept { std::free(p); }
void operator delete[](void* p, std::size_t) noexcept { std::free(p); }
void operator delete(void* p, const std::nothrow_t&) noexcept { std::free(p); }
void operator delete[](void* p, const std::nothrow_t&) noexcept { std::free(p); }

namespace nexiq {
namespace {

using namespace std::chrono_literals;
using Clock = Animator::Clock;

class MotionTest : public testing::Test {
 protected:
  // Ticks at 60 Hz from a fixed start, the way vsync would.
  void run_for(Clock::duration d) {
    for (const auto end = now_ + d; now_ < end;) step();
  }
  void step() {
    now_ += frame_;
    animator_.tick(now_);
  }

  Clock::duration frame_ = std::chrono::microseconds(16667);
  Clock::time_point now_{};
  Animator animator_;
  Layer layer_;
};

TEST(Bezier, EndsAndKnownPoints) {
  EXPECT_EQ(curves::ease_out.at(0), 0);
  EXPECT_EQ(curves::ease_out.at(1), 1);
  EXPECT_NEAR(curves::linear.at(0.3f), 0.3f, 1e-4);
  EXPECT_NEAR(curves::ease_out.at(0.5f), 0.875f, 0.01f);
  float last = 0;
  for (float t = 0; t <= 1; t += 0.01f) {
    EXPECT_GE(curves::ease_in_out.at(t), last - 1e-5f);
    last = curves::ease_in_out.at(t);
  }
}

TEST(Spring, CriticalAndUnderdampedSettleWithoutDrift) {
  const Spring critical{0.35f, 1};
  const SpringState c = spring_at(critical, 100, 0, 1);
  EXPECT_NEAR(c.offset, 0, 0.1);
  EXPECT_GT(spring_at(critical, 100, 0, 0.1f).offset, 0) << "no overshoot";

  const Spring bouncy{0.35f, 0.5f};
  float lowest = 100;
  for (float t = 0; t < 1; t += 0.01f) lowest = std::min(lowest, spring_at(bouncy, 100, 0, t).offset);
  EXPECT_LT(lowest, -1) << "overshoots";
}

TEST(Spring, VelocityIsTheDerivative) {
  for (const float damping : {0.5f, 1.0f, 1.6f}) {
    const Spring s{0.4f, damping};
    const float h = 1e-3f;
    const float a = spring_at(s, 50, 200, 0.2f).offset;
    const float b = spring_at(s, 50, 200, 0.2f + h).offset;
    EXPECT_NEAR(spring_at(s, 50, 200, 0.2f + h / 2).velocity, (b - a) / h, 1.0) << damping;
  }
}

TEST_F(MotionTest, ATweenFollowsItsCurveAndLands) {
  animator_.animate(Tween{180ms, curves::linear}, [&] { layer_.set_opacity(0); });
  EXPECT_EQ(layer_.opacity(), 1) << "nothing moves before the first frame";
  EXPECT_EQ(animator_.target(layer_, Property::opacity), 0);
  step();
  EXPECT_EQ(layer_.opacity(), 1) << "the first frame is the start";
  now_ += 90ms;
  animator_.tick(now_);
  EXPECT_NEAR(layer_.opacity(), 0.5f, 1e-3);
  run_for(200ms);
  EXPECT_EQ(layer_.opacity(), 0);
  EXPECT_FALSE(animator_.running());
}

TEST_F(MotionTest, ASpringArrivesInAboutItsResponse) {
  animator_.animate(tv_motion::focus, [&] { layer_.set_scale(1.08f); });
  run_for(350ms);
  EXPECT_NEAR(layer_.scale(), 1.08f, 0.004f);
  run_for(2s);
  EXPECT_EQ(layer_.scale(), 1.08f);
  EXPECT_FALSE(animator_.running());
}

TEST_F(MotionTest, RetargetingKeepsValueAndVelocity) {
  for (const Motion motion : {Motion(tv_motion::focus), Motion(Tween{300ms})}) {
    Layer layer;
    animator_.animate(motion, [&] { layer.set_position({300, 0}); });
    run_for(100ms);
    const float before = layer.get(Property::x);
    step();
    const float speed = layer.get(Property::x) - before;
    ASSERT_GT(speed, 1);

    animator_.animate(motion, [&] { layer.set_position({0, 0}); });
    const float at_turn = layer.get(Property::x);
    step();
    EXPECT_NEAR(layer.get(Property::x) - at_turn, speed, speed * 0.35f)
        << "keeps going the same way at first";
    run_for(2s);
    EXPECT_EQ(layer.get(Property::x), 0);
  }
}

TEST_F(MotionTest, DelaysMakeSequences) {
  Layer other;
  animator_.animate(Tween{100ms, curves::linear}, [&] { layer_.set_opacity(0); });
  animator_.animate(Tween{100ms, curves::linear, 100ms}, [&] { other.set_opacity(0); });
  step();
  run_for(100ms);
  EXPECT_EQ(layer_.opacity(), 0);
  EXPECT_GT(other.opacity(), 0.99f) << "starts only when the first ends";
  run_for(120ms);
  EXPECT_EQ(other.opacity(), 0);
}

TEST_F(MotionTest, KeyframesPassThroughEachValue) {
  animator_.keyframes(layer_, Property::opacity, {{0, 0}, {0.5f, 1}, {1, 0.2f}},
                      Tween{200ms, curves::linear});
  step();
  EXPECT_EQ(layer_.opacity(), 0);
  now_ += 100ms;
  animator_.tick(now_);
  EXPECT_NEAR(layer_.opacity(), 1, 1e-3);
  run_for(150ms);
  EXPECT_NEAR(layer_.opacity(), 0.2f, 1e-6);
}

TEST_F(MotionTest, DoneRunsOnceWhenEveryPropertyLands) {
  int done = 0;
  animator_.animate(
      tv_motion::focus, [&] { layer_.set_scale(1.08f).set_shadow({0.45f, 40, 18}); }, [&] { ++done; });
  run_for(200ms);
  EXPECT_EQ(done, 0);
  run_for(2s);
  EXPECT_EQ(done, 1);

  animator_.animate(tv_motion::focus, [&] { layer_.set_scale(1.08f); }, [&] { ++done; });
  EXPECT_EQ(done, 2) << "nothing to animate is done at once";
}

TEST_F(MotionTest, ReducedMotionMovesAtOnceAndFadesTheRest) {
  animator_.set_reduced_motion(true);
  animator_.animate(tv_motion::focus, [&] { layer_.set_scale(1.08f).set_opacity(0.5f); });
  EXPECT_EQ(layer_.scale(), 1.08f);
  step();
  run_for(90ms);
  EXPECT_GT(layer_.opacity(), 0.5f);
  run_for(120ms);
  EXPECT_EQ(layer_.opacity(), 0.5f);
}

TEST_F(MotionTest, ALayerThatGoesTakesItsAnimationsWithIt) {
  auto doomed = std::make_unique<Layer>();
  animator_.animate(tv_motion::focus, [&] { doomed->set_scale(2); });
  step();
  doomed.reset();
  EXPECT_EQ(animator_.animations(), 0u);
  step();
}

TEST(Animator, ALayerCanOutliveItsAnimator) {
  Layer layer;
  {
    Animator animator;
    animator.animate(Tween{Millis(50)}, [&] { layer.set_opacity(0); });
    auto now = Animator::Clock::time_point{};
    for (int i = 0; i < 10; ++i) animator.tick(now += Millis(16));
  }
  layer.set_opacity(1);
}

TEST_F(MotionTest, FramesAllocateNothing) {
  std::vector<std::unique_ptr<Layer>> layers;
  for (int i = 0; i < 100; ++i) layers.push_back(std::make_unique<Layer>());
  animator_.animate(tv_motion::focus, [&] {
    for (auto& l : layers) l->set_position({100, 50}).set_scale(1.1f);
  });
  animator_.animate(Tween{400ms}, [&] {
    for (auto& l : layers) l->set_opacity(0.4f).set_radius(20);
  });
  ASSERT_EQ(animator_.animations(), 500u);
  step();
  const long before = allocations.load();
  run_for(200ms);
  EXPECT_EQ(allocations.load() - before, 0);
}

TEST_F(MotionTest, FiveHundredPropertiesFitTheBudget) {
  std::vector<std::unique_ptr<Layer>> layers;
  for (int i = 0; i < 100; ++i) layers.push_back(std::make_unique<Layer>());
  animator_.animate(tv_motion::focus, [&] {
    for (auto& l : layers) l->set_position({100, 50}).set_scale(1.1f).set_tilt(4, -6);
  });
  step();
  const auto start = std::chrono::steady_clock::now();
  constexpr int frames = 30;
  for (int i = 0; i < frames; ++i) step();
  const auto per_frame = (std::chrono::steady_clock::now() - start) / frames;
  RecordProperty("tick_us",
                 static_cast<int>(std::chrono::duration_cast<std::chrono::microseconds>(per_frame).count()));
#ifdef NEXIQ_SANITIZED
  // Under ASan and UBSan at -O0 on a shared runner, time says nothing about a
  // Pi: the budget is checked by the unsanitized builds.
  GTEST_SKIP() << "timing budget is not meaningful in a sanitized build";
#endif
  // A Pi 3 is roughly ten times slower than a developer's machine.
  EXPECT_LT(per_frame, 500us);
}

}  // namespace
}  // namespace nexiq
