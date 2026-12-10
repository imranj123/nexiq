#include "text/text.h"

#include <gtest/gtest.h>

#include "core/assets.h"
#include "platform/display.h"
#include "ui/compositor.h"

namespace nexiq {
namespace {

const Fonts& fonts() {
  static Fonts f(assets_dir());
  return f;
}

TEST(Text, BundledFallbacksShapeTheApprovedLanguageNames) {
  for (const auto* word : {"العربية", "日本語", "NEXIQ 日本語", "Front العربية 01"}) {
    const auto layout = fonts().layout(word, {.size = 24, .weight = Weight::semibold});
    ASSERT_FALSE(layout.glyphs.empty()) << word;
    bool used_fallback = false;
    for (const auto& glyph : layout.glyphs) {
      EXPECT_NE(glyph.glyph, 0u) << word;
      used_fallback |= glyph.face != static_cast<uint8_t>(Weight::semibold);
    }
    EXPECT_TRUE(used_fallback) << word;
  }
}

TEST(Text, WidthScalesWithSize) {
  const TextLayout small = fonts().layout("Where is this display?", {.size = 20});
  const TextLayout large = fonts().layout("Where is this display?", {.size = 40});
  EXPECT_GT(small.bounds.x, 150);
  EXPECT_NEAR(large.bounds.x, small.bounds.x * 2, 0.01);
  EXPECT_EQ(small.lines, 1);
  EXPECT_FLOAT_EQ(small.bounds.y, 24);
}

TEST(Text, MediumIsWiderThanRegular) {
  EXPECT_GT(fonts().layout("Settings", {.size = 30, .weight = Weight::medium}).bounds.x,
            fonts().layout("Settings", {.size = 30}).bounds.x);
}

TEST(Text, HeavierWeightsAreWider) {
  const auto width = [](Weight w) { return fonts().layout("£8.99", {.size = 76, .weight = w}).bounds.x; };
  EXPECT_GT(width(Weight::heavy), width(Weight::semibold));
  EXPECT_GT(width(Weight::black), width(Weight::heavy));
}

TEST(Text, TrackingAddsSpaceBetweenLetters) {
  const float plain = fonts().layout("ABCD", {.size = 20}).bounds.x;
  EXPECT_NEAR(fonts().layout("ABCD", {.size = 20, .tracking = 100}).bounds.x, plain + 4 * 2, 0.01);
}

TEST(Text, WrapsAtSpacesWithinTheWidth) {
  const TextLayout t = fonts().layout("The display will restart to finish the update", {.size = 24}, 220);
  EXPECT_GE(t.lines, 3);
  EXPECT_LE(t.bounds.x, 220);
  EXPECT_FALSE(t.truncated);
}

TEST(Text, BreaksAWordTooLongForTheLine) {
  const TextLayout t = fonts().layout("Supercalifragilisticexpialidocious", {.size = 24}, 120);
  EXPECT_GE(t.lines, 3);
  EXPECT_LE(t.bounds.x, 120);
}

TEST(Text, NewlinesStartLines) { EXPECT_EQ(fonts().layout("One\nTwo\n\nFour", {.size = 20}).lines, 4); }

TEST(Text, EndsInAnEllipsisPastMaxLines) {
  const TextLayout full = fonts().layout("Kitchen display by the front counter", {.size = 24});
  const TextLayout cut =
      fonts().layout("Kitchen display by the front counter", {.size = 24, .max_lines = 1}, 200);
  EXPECT_TRUE(cut.truncated);
  EXPECT_EQ(cut.lines, 1);
  EXPECT_LE(cut.bounds.x, 200);
  EXPECT_NE(cut.glyphs.back().glyph, full.glyphs.back().glyph);
  EXPECT_FALSE(fonts().layout("Kitchen", {.size = 24, .max_lines = 1}, 200).truncated);
}

TEST(Text, AlignsWithinTheWidth) {
  const TextLayout start = fonts().layout("OK", {.size = 24});
  const TextLayout centre = fonts().layout("OK", {.size = 24, .align = Align::centre}, 300);
  const TextLayout end = fonts().layout("OK", {.size = 24, .align = Align::end}, 300);
  EXPECT_NEAR(centre.glyphs[0].x, (300 - start.bounds.x) / 2, 0.01);
  EXPECT_NEAR(end.glyphs[0].x, 300 - start.bounds.x, 0.01);
}

#if defined(NEXIQ_HEADLESS)
TEST(Text, InkFallsInsideTheMeasuredBox) {
  auto display = open_display(Backend::headless, {1280, 720});
  Fonts gpu_fonts(assets_dir());
  auto compositor = std::make_unique<Compositor>();
  const TextLayout title = gpu_fonts.layout("Where is this display?", {.size = 40, .weight = Weight::medium});
  Layer root;
  root.set_frame({0, 0, 1280, 720});
  root.add().set_frame({100, 100, 800, 100}).set_content([&](Painter& p, Vec2) {
    gpu_fonts.draw(p, title, {0, 0}, Color::white(1));
  });
  compositor->draw(root, {1280, 720});
  const auto pixels = display->pixels();

  int left = 1280, right = 0, top = 720, bottom = 0;
  for (int y = 0; y < 720; ++y) {
    for (int x = 0; x < 1280; ++x) {
      if (pixels[(static_cast<size_t>(y) * 1280 + x) * 4] > 128) {
        left = std::min(left, x);
        right = std::max(right, x);
        top = std::min(top, y);
        bottom = std::max(bottom, y);
      }
    }
  }
  ASSERT_LT(left, right) << "nothing drawn";
  EXPECT_NEAR(left, 100 + 3, 3);
  EXPECT_NEAR(right + 1, 100 + title.bounds.x, 3);
  EXPECT_GT(top, 100);
  EXPECT_LT(bottom, 100 + title.bounds.y);
  compositor.reset();
}
#endif

}  // namespace
}  // namespace nexiq
