#include "ui/view.h"

#include <gtest/gtest.h>

#include <algorithm>

#include "core/assets.h"
#include "media/images.h"
#include "motion/animator.h"
#include "platform/display.h"
#include "ui/compositor.h"
#include "ui/kit.h"
#include "ui/screens.h"

namespace nexiq {
namespace {

Fonts& fonts() {
  static Fonts f(assets_dir());
  return f;
}

View box(float w, float h, std::string id = {}) { return {.id = std::move(id), .width = w, .height = h}; }

TEST(Layout, AColumnStacksWithGapsAndCentres) {
  const View v{.width = fill,
               .height = fill,
               .gap = 10,
               .align = Place::centre,
               .justify = Place::centre,
               .children = {box(100, 50), box(200, 30)}};
  const Placed p = lay_out(v, {1000, 500}, fonts());
  EXPECT_EQ(p.children[0].frame.x, 450);
  EXPECT_EQ(p.children[0].frame.y, (500 - 90) / 2.0f);
  EXPECT_EQ(p.children[1].frame.y, p.children[0].frame.y + 60);
  EXPECT_EQ(p.children[1].frame.x, 400);
}

TEST(Layout, FillTakesWhatIsLeftInARow) {
  const View v{.width = fill,
               .axis = Axis::row,
               .gap = 20,
               .padding = Insets::xy(40, 0),
               .children = {box(100, 10), box(fill, 10), box(100, 10)}};
  const Placed p = lay_out(v, {1000, 10}, fonts());
  EXPECT_EQ(p.children[0].frame.x, 40);
  EXPECT_EQ(p.children[1].frame.width, 1000 - 80 - 200 - 40);
  EXPECT_EQ(p.children[2].frame.x + 100, 960);
}

TEST(Layout, OverlayPlacesOnBothAxes) {
  const View v{.width = fill,
               .height = fill,
               .axis = Axis::overlay,
               .align = Place::end,
               .justify = Place::end,
               .children = {box(100, 40)}};
  const Placed p = lay_out(v, {1280, 720}, fonts());
  EXPECT_EQ(p.children[0].frame.x, 1180);
  EXPECT_EQ(p.children[0].frame.y, 680);
}

TEST(Layout, TextIsAsLargeAsItsWordsAndWrapsInAWidth) {
  const View one = text("Where is this display?", {.size = 20});
  const Placed p = lay_out({.children = {one}}, {1280, 720}, fonts());
  EXPECT_NEAR(p.children[0].frame.width, fonts().layout("Where is this display?", {.size = 20}).bounds.x,
              0.01);
  const Placed wrapped =
      lay_out({.children = {text("Where is this display?", {.size = 20}, 120)}}, {1280, 720}, fonts());
  EXPECT_EQ(wrapped.children[0].frame.width, 120);
  EXPECT_GT(wrapped.children[0].text.lines, 1);
}

class TreeTest : public testing::Test {
 protected:
  TreeTest() { host_.set_frame({0, 0, 1280, 720}); }
  Layer host_;
  Images images_{1 << 20};
  Icons icons_{assets_dir() / "icons"};
  Tree tree_{host_, fonts(), images_, icons_};
};

TEST_F(TreeTest, RenderingAgainReusesLayersById) {
  tree_.show({.children = {box(10, 10, "a"), box(10, 10, "b")}}, {1280, 720});
  Layer* a = tree_.find("a");
  Layer* b = tree_.find("b");
  tree_.show({.children = {box(10, 10, "b"), box(20, 10, "a"), box(10, 10, "c")}}, {1280, 720});
  EXPECT_EQ(tree_.find("a"), a);
  EXPECT_EQ(tree_.find("b"), b);
  EXPECT_EQ(a->frame().width, 20);
  const auto& kids = a->parent()->children();
  ASSERT_EQ(kids.size(), 3u);
  EXPECT_EQ(kids[0].get(), b) << "order follows the view";
  tree_.show({.children = {box(10, 10, "c")}}, {1280, 720});
  EXPECT_EQ(tree_.find("a"), nullptr);
}

TEST_F(TreeTest, ChangesAnimateAndNewNodesStartInPlace) {
  Animator animator;
  tree_.show({.children = {{.id = "tile", .width = 100, .height = 100, .fill = Color::white(0.1f)}}},
             {1280, 720}, &animator);
  EXPECT_FLOAT_EQ(tree_.find("tile")->fill().a, 0.1f) << "new: already there";
  tree_.show({.children = {{.id = "tile", .width = 100, .height = 100, .fill = Color::white(0.9f)},
                           {.id = "new", .width = 50, .height = 50, .opacity = 0.5f}}},
             {1280, 720}, &animator);
  EXPECT_FLOAT_EQ(tree_.find("tile")->fill().a, 0.1f) << "changed: on its way";
  EXPECT_FLOAT_EQ(tree_.find("new")->opacity(), 0.5f);
  auto now = Animator::Clock::time_point{};
  for (int i = 0; i < 120; ++i) animator.tick(now += std::chrono::milliseconds(16));
  EXPECT_FLOAT_EQ(tree_.find("tile")->fill().a, 0.9f);
}

TEST_F(TreeTest, SpringEntranceSurvivesFocusAndStateRefreshes) {
  Animator animator;
  tree_.set_animator(&animator);
  const View view{.children = {{.id = "title",
                                .width = 100,
                                .height = 40,
                                .enter = Enter{.delay = Millis(40),
                                               .duration = Millis(180),
                                               .from_offset = {0, 12},
                                               .spring = tv_motion::setup}}}};
  tree_.show(view, {1280, 720});
  auto* title = tree_.find("title");
  ASSERT_TRUE(title);
  tree_.show(view, {1280, 720});  // Initial focus resolution.
  EXPECT_FLOAT_EQ(title->frame().y, 12);
  EXPECT_FLOAT_EQ(title->opacity(), 0);
  auto now = Animator::Clock::time_point{};
  animator.tick(now);
  for (int i = 0; i < 60; ++i) {
    animator.tick(now += Millis(16));
    const auto y = title->frame().y;
    tree_.show(view, {1280, 720}, &animator);
    EXPECT_FLOAT_EQ(title->frame().y, y);
    if (i == 15) {
      EXPECT_FLOAT_EQ(title->opacity(), 1);
      EXPECT_NEAR(title->frame().y, 0, 1.f);
    }
  }
  EXPECT_FLOAT_EQ(title->frame().y, 0);
  EXPECT_FALSE(animator.running());
}

TEST_F(TreeTest, ReducedMotionEntranceNeverStartsDisplacedOrWaitsForStagger) {
  Animator animator;
  tree_.set_animator(&animator);
  kit::set_reduced_motion(true);
  const View view{.children = {{.id = "title",
                                .width = 100,
                                .height = 40,
                                .enter = Enter{.delay = Millis(300),
                                               .from_offset = {0, 12},
                                               .from_scale = .9f,
                                               .spring = tv_motion::setup}}}};
  tree_.show(view, {1280, 720});
  auto* title = tree_.find("title");
  EXPECT_FLOAT_EQ(title->frame().y, 0);
  EXPECT_FLOAT_EQ(title->scale(), 1);
  auto now = Animator::Clock::time_point{};
  animator.tick(now);
  animator.tick(now += Millis(200));
  EXPECT_FLOAT_EQ(title->opacity(), 1);
  EXPECT_FALSE(animator.running());
  kit::set_reduced_motion(false);
}

TEST_F(TreeTest, FiniteArtworkSequenceSurvivesRefreshAndStops) {
  Animator animator;
  tree_.set_animator(&animator);
  const View view{
      .children = {
          {.id = "ink",
           .width = 80,
           .height = 40,
           .arrival = {{Property::x, {{0, -400}, {.5f, 200}, {1, 0}}, {Millis(1000), curves::linear}},
                       {Property::opacity, {{0, 0}, {.5f, 1}, {1, 1}}, {Millis(1000), curves::linear}}}}}};
  tree_.show(view, {1280, 720});
  auto* ink = tree_.find("ink");
  ASSERT_TRUE(ink);
  EXPECT_FLOAT_EQ(ink->frame().x, -400);
  auto now = Animator::Clock::time_point{};
  animator.tick(now);
  animator.tick(now += Millis(500));
  EXPECT_FLOAT_EQ(ink->frame().x, 200);
  tree_.show(view, {1280, 720}, &animator);
  EXPECT_FLOAT_EQ(ink->frame().x, 200);
  animator.tick(now += Millis(600));
  EXPECT_FLOAT_EQ(ink->frame().x, 0);
  EXPECT_FLOAT_EQ(ink->opacity(), 1);
  EXPECT_FALSE(animator.running());
  tree_.show(view, {1280, 720}, &animator);
  EXPECT_FALSE(animator.running());
}

TEST_F(TreeTest, EnablingReducedMotionStopsAnActiveArtworkSequence) {
  Animator animator;
  tree_.set_animator(&animator);
  const View view{.children = {{.id = "ink",
                                .width = 80,
                                .height = 40,
                                .arrival = {{Property::x, {{0, -400}, {1, 0}}, {Millis(1000)}}}}}};
  tree_.show(view, {1280, 720});
  auto now = Animator::Clock::time_point{};
  animator.tick(now);
  animator.tick(now += Millis(300));
  kit::set_reduced_motion(true);
  tree_.show(view, {1280, 720});
  animator.tick(now += Millis(16));
  EXPECT_FLOAT_EQ(tree_.find("ink")->frame().x, 0);
  EXPECT_FALSE(animator.running());
  kit::set_reduced_motion(false);
}

TEST_F(TreeTest, ReducedMotionSkipsArtworkChoreography) {
  Animator animator;
  tree_.set_animator(&animator);
  kit::set_reduced_motion(true);
  const View view{.children = {{.id = "ink",
                                .width = 80,
                                .height = 40,
                                .arrival = {{Property::x, {{0, -400}, {1, 0}}, {Millis(1000)}}}}}};
  tree_.show(view, {1280, 720});
  EXPECT_FLOAT_EQ(tree_.find("ink")->frame().x, 0);
  EXPECT_FALSE(animator.running());
  kit::set_reduced_motion(false);
}

void expect_visible(const View& view, const Placed& placed, Vec2 origin, Vec2 viewport) {
  const Vec2 position{origin.x + placed.frame.x, origin.y + placed.frame.y};
  if (view.focusable || !view.text.empty() || !view.semantic_text.empty()) {
    const auto label = view.text.empty() ? view.id : view.text;
    EXPECT_GE(position.x, -0.5f) << label;
    EXPECT_GE(position.y, -0.5f) << label;
    EXPECT_LE(position.x + placed.frame.width, viewport.x + .5f) << label;
    EXPECT_LE(position.y + placed.frame.height, viewport.y + .5f) << label;
  }
  for (size_t i = 0; i < placed.children.size(); ++i)
    expect_visible(view.children[i], placed.children[i], position, viewport);
}

TEST(Screens, EveryFixtureKeepsControlsAndTextOnScreen) {
  ASSERT_FALSE(screens().ids().empty());
  const Vec2 viewport{1280, 720};
  for (const auto& id : screens().ids()) {
    const Screen& screen = *screens().find(id);
    EXPECT_FALSE(screen.fixtures.empty()) << id;
    for (const auto& [name, fixture] : screen.fixtures) {
      SCOPED_TRACE(id + " / " + name);
      Json state = fixture;
      state["viewport_width"] = viewport.x;
      const auto view = screen.view(state);
      expect_visible(view, lay_out(view, viewport, fonts()), {}, viewport);
    }
  }
}

#if defined(NEXIQ_RHEA_SETTINGS)
TEST(Screens, ApprovedReviewPackHasEveryScreen) {
  const auto ids = screens().ids();
  EXPECT_EQ(std::ranges::count_if(ids, [](const auto& id) { return id.starts_with("review."); }), 67);
  for (const auto& id : ids) {
    const auto* screen = screens().find(id);
    if (!screen->backdrop.empty()) {
      EXPECT_TRUE(std::filesystem::is_regular_file(screen->backdrop)) << id;
    }
  }
}
#endif

#if defined(NEXIQ_HEADLESS)
TEST(Screens, TheSampleRendersById) {
  auto display = open_display(Backend::headless, {1280, 720});
  Fonts gpu_fonts(assets_dir());
  Images images(1 << 20);
  auto compositor = std::make_unique<Compositor>();
  Layer root;
  root.set_frame({0, 0, 1280, 720});
  {
    Icons icons(assets_dir() / "icons");
    Tree tree(root, gpu_fonts, images, icons);
    const Screen& s = *screens().find("sample");
    tree.show(s.view(s.fixtures.at("second")), {1280, 720});
    compositor->draw(root, {1280, 720});
    const Layer* picked = tree.find("Kitchen");
    ASSERT_TRUE(picked);
    const auto pixels = display->pixels();
    const Rect f = picked->frame();
    const Rect row = picked->parent()->frame();
    const Rect column = picked->parent()->parent()->frame();
    const int x = static_cast<int>(column.x + row.x + f.x + 6);
    const int y = static_cast<int>(column.y + row.y + f.y + 6);
    EXPECT_GT(pixels[(static_cast<size_t>(y) * 1280 + x) * 4], 200) << "the picked choice is light";
  }
  compositor.reset();
}
#endif

}  // namespace
}  // namespace nexiq
