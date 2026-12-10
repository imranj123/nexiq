#include "render/background.h"

#include <gtest/gtest.h>

#include <cmath>

namespace nexiq {
namespace {

constexpr Size hd{1280, 720};

int byte(float v) { return static_cast<int>(std::lround(v * 255)); }

TEST(Background, LightFallsFromTheTopCentre) {
  const Rgb centre = background_at(640, 0, hd);
  const Rgb corner = background_at(0, 0, hd);
  EXPECT_GT(centre.b, corner.b);
  EXPECT_EQ(byte(corner.r), byte(background_at(1280, 0, hd).r));
}

TEST(Background, StaysNearBlackAndNeutral) {
  for (float y = 0; y <= 720; y += 90) {
    for (float x = 0; x <= 1280; x += 160) {
      const Rgb c = background_at(x, y, hd);
      EXPECT_LE(byte(c.b), 0x3A) << x << "," << y;
      EXPECT_LE(byte(c.b) - byte(c.r), 16) << x << "," << y;
    }
  }
}

TEST(Background, ScalesWithThePanel) {
  const Rgb at_720 = background_at(320, 180, hd);
  const Rgb at_1080 = background_at(480, 270, {1920, 1080});
  EXPECT_EQ(byte(at_720.r), byte(at_1080.r));
  EXPECT_EQ(byte(at_720.b), byte(at_1080.b));
}

#if defined(NEXIQ_HEADLESS)
TEST(Background, GpuMatchesTheReference) {
  auto display = open_display(Backend::headless, hd);
  Background background;
  background.draw(display->size());
  display->present();
  const auto pixels = display->pixels();

  for (int y = 0; y < hd.height; y += 7) {
    for (int x = 0; x < hd.width; x += 11) {
      const Rgb want = background_at(static_cast<float>(x) + 0.5f, static_cast<float>(y) + 0.5f, hd);
      const auto* got = &pixels[(static_cast<size_t>(y) * hd.width + x) * 4];
      const int off = std::max({std::abs(got[0] - byte(want.r)), std::abs(got[1] - byte(want.g)),
                                std::abs(got[2] - byte(want.b))});
      // Dithering moves a pixel by at most one step, rounding by one more.
      ASSERT_LE(off, 2) << "at " << x << "," << y << ": got " << int{got[0]} << " " << int{got[1]} << " "
                        << int{got[2]} << ", want " << byte(want.r) << " " << byte(want.g) << " "
                        << byte(want.b);
    }
  }
}
#endif

}  // namespace
}  // namespace nexiq
