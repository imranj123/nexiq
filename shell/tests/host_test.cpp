#include "ui/host.h"

#include <gtest/gtest.h>

#include "core/assets.h"
#include "media/images.h"
#include "ui/kit.h"

namespace nexiq {
namespace {

using namespace std::chrono_literals;

View tiles(const Json& state) {
  const std::string focus = state.value("focus", "");
  View row{.width = fill, .axis = Axis::row, .gap = 24, .padding = Insets::all(100)};
  for (const char* id : {"a", "b", "c"})
    row.children.push_back(kit::glass_tile(id, focus == id, {}, 120, 90));
  return row;
}

const Screen first{"first", tiles, {{"default", Json::object()}}};
const Screen second{"second", tiles, {{"default", Json::object()}}};

class HostTest : public testing::Test {
 protected:
  HostTest() { stage_.set_frame({0, 0, 1280, 720}); }

  void run_for(std::chrono::milliseconds d) {
    for (const auto end = now_ + d; now_ < end;) {
      now_ += 16ms;
      animator_.tick(now_);
    }
  }

  Fonts fonts_{assets_dir()};
  Images images_{1 << 20};
  Icons icons_{assets_dir() / "icons"};
  Animator animator_;
  Layer stage_;
  ScreenHost host_{stage_, fonts_, images_, icons_, animator_};
  Animator::Clock::time_point now_{};
};

TEST_F(HostTest, FocusStartsOnTheFirstItemAndMovesWithArrows) {
  host_.show(first, Json::object());
  EXPECT_EQ(host_.focused(), "a");
  EXPECT_TRUE(host_.press(Key::right));
  EXPECT_EQ(host_.focused(), "b");
  EXPECT_FALSE(host_.press(Key::select)) << "OK is the app's";
  EXPECT_FALSE(host_.press(Key::up));
}

TEST_F(HostTest, TheScreenDrawsFocusFromItsState) {
  host_.show(first, Json::object());
  host_.press(Key::right);
  run_for(1s);
  const Layer* b = stage_.find("b");
  ASSERT_TRUE(b);
  EXPECT_FLOAT_EQ(b->fill().r, theme().accent.r);
  EXPECT_FLOAT_EQ(b->fill().g, theme().accent.g);
  EXPECT_FLOAT_EQ(b->fill().b, theme().accent.b);
  EXPECT_FLOAT_EQ(b->fill().a, theme().accent.a);
  EXPECT_NEAR(b->scale(), 1.14f, 0.01f);
}

TEST_F(HostTest, ATileTiltsTowardThePressAndSettles) {
  host_.show(first, Json::object());
  host_.press(Key::right);
  run_for(120ms);
  EXPECT_GT(stage_.find("b")->get(Property::rotate_y), 1);
  run_for(2s);
  EXPECT_EQ(stage_.find("b")->get(Property::rotate_y), 0);
}

TEST_F(HostTest, RapidServiceNavigationDoesNotSweepLightAcrossPlayback) {
  const Screen* home = screens().find("home");
  ASSERT_TRUE(home);
  const Json state = home->fixtures.at("default");
  host_.show(*home, state);
  ASSERT_EQ(host_.focused(), "Playback");
  ASSERT_TRUE(host_.press(Key::down));
  EXPECT_EQ(host_.focused(), "Network");
  host_.show(*home, state);
  ASSERT_TRUE(host_.press(Key::down));
  EXPECT_EQ(host_.focused(), "Cloud");
  run_for(320ms);
  EXPECT_FALSE(stage_.find("sheen"));
  ASSERT_TRUE(stage_.find("Network"));
  EXPECT_FALSE(stage_.find("Network")->clips());
}

TEST_F(HostTest, ReducedMotionKeepsOneSize) {
  kit::set_reduced_motion(true);
  host_.show(first, Json::object());
  host_.press(Key::right);
  EXPECT_EQ(stage_.find("b")->get(Property::rotate_y), 0);
  run_for(1s);
  EXPECT_EQ(stage_.find("b")->scale(), 1);
  kit::set_reduced_motion(false);
}

TEST_F(HostTest, AnotherScreenSwitchesPagesAndTheOldOneGoes) {
  host_.show(first, Json::object());
  host_.show(second, Json::object());
  EXPECT_EQ(host_.screen(), "second");
  EXPECT_EQ(stage_.children().size(), 2u) << "both while they cross";
  const Layer& arriving = *stage_.children()[1]->children().front();
  const float start_y = arriving.frame().y;
  const float start_scale = arriving.scale();
  EXPECT_GT(start_y, 0);
  run_for(100ms);
  EXPECT_LT(stage_.children()[0]->opacity(), 1);
  EXPECT_LT(arriving.frame().y, start_y);
  EXPECT_GT(arriving.scale(), start_scale);
  run_for(1s);
  ASSERT_EQ(stage_.children().size(), 1u);
  EXPECT_EQ(stage_.children()[0]->name(), "page:second");
  EXPECT_EQ(stage_.children()[0]->opacity(), 1);
  EXPECT_EQ(stage_.children()[0]->frame().x, 0);
  EXPECT_FLOAT_EQ(arriving.frame().y, 0);
}

TEST_F(HostTest, SetupKeepsChromeStillAndAcceptsInputDuringEntrances) {
  const auto& nearby = *screens().find("setup.nearby");
  host_.show(nearby, nearby.fixtures.at("default"), "discover");
  EXPECT_EQ(host_.focused(), "Set Up Another Way");
  const auto& chooser = *screens().find("setup.chooser");
  host_.show(chooser, chooser.fixtures.at("default"));
  EXPECT_FLOAT_EQ(stage_.children().back()->opacity(), 1) << "outgoing text cannot show through";
  const auto& canvas = *stage_.children().back()->children().front();
  EXPECT_FLOAT_EQ(canvas.frame().y, 0);
  EXPECT_FLOAT_EQ(canvas.scale(), .94f);
  EXPECT_TRUE(host_.press(Key::down));
  EXPECT_EQ(host_.focused(), "Set Up Manually");
  run_for(80ms);
  EXPECT_EQ(stage_.children().size(), 1u);
  host_.show(nearby, nearby.fixtures.at("code"), "code");
  run_for(80ms);
  host_.show(nearby, nearby.fixtures.at("phone-paired"), "paired");
  run_for(1s);
  EXPECT_EQ(stage_.children().size(), 1u);
  EXPECT_EQ(host_.screen(), "setup.nearby");
}

TEST_F(HostTest, SetupReducedMotionSettlesWithoutDecorativeLoops) {
  kit::set_reduced_motion(true);
  animator_.set_reduced_motion(true);
  const auto& nearby = *screens().find("setup.nearby");
  for (const char* fixture : {"default", "connecting", "code", "phone-paired", "all-set"}) {
    host_.show(nearby, nearby.fixtures.at(fixture), fixture);
    run_for(1s);
    EXPECT_FALSE(animator_.running()) << fixture;
  }
  kit::set_reduced_motion(false);
}

TEST_F(HostTest, IntroductionSpansTheDisplayThenResolvesAndStops) {
  const auto& intro = *screens().find("setup.intro");
  host_.show(intro, Json::object());
  run_for(1200ms);
  const auto* line = stage_.find("welcome-line-3");
  ASSERT_TRUE(line);
  EXPECT_LT(line->frame().x, 0);
  EXPECT_GT(line->frame().x + line->frame().width, 1280);
  EXPECT_GT(line->opacity(), .5f);
  ASSERT_TRUE(line->flow_stroke());
  EXPECT_GT(line->get(Property::stroke_phase), .4f);
  const float phase = line->get(Property::stroke_phase);
  const auto* neighbour = stage_.find("welcome-line-2");
  ASSERT_TRUE(neighbour->flow_stroke());
  EXPECT_NE(line->flow_stroke()->offset, neighbour->flow_stroke()->offset);
  host_.show(intro, Json::object());
  EXPECT_FLOAT_EQ(line->get(Property::stroke_phase), phase);
  run_for(1500ms);
  EXPECT_GT(stage_.find("welcome-loop-3")->opacity(), .5f);
  EXPECT_FLOAT_EQ(line->opacity(), 0);
  run_for(1500ms);
  EXPECT_GT(stage_.find("welcome-ray-3")->opacity(), .5f);
  run_for(1400ms);
  EXPECT_GT(stage_.find("welcome-trace-0")->opacity(), .9f);
  EXPECT_FLOAT_EQ(stage_.find("setup-welcome-mark")->opacity(), 0);
  run_for(2600ms);
  EXPECT_FLOAT_EQ(stage_.find("setup-welcome-mark")->opacity(), 1);
  EXPECT_FLOAT_EQ(stage_.find("welcome-trace-0")->opacity(), 0);
  EXPECT_FALSE(animator_.running());
  host_.show(intro, Json::object());
  EXPECT_FALSE(animator_.running()) << "routine refreshes must not restart the sequence";
}

TEST_F(HostTest, PairingArtworkFlowsOnceAndSurvivesDiscoveryRefreshes) {
  const auto& nearby = *screens().find("setup.nearby");
  host_.show(nearby, nearby.fixtures.at("default"), "pairing:0");
  run_for(1200ms);
  const auto* line = stage_.find("pairing-display-line-1");
  ASSERT_TRUE(line);
  ASSERT_TRUE(line->flow_stroke());
  const auto phase = line->get(Property::stroke_phase);
  EXPECT_GT(phase, 0);
  host_.show(nearby, nearby.fixtures.at("default"), "pairing:0");
  EXPECT_EQ(stage_.find("pairing-display-line-1"), line);
  EXPECT_FLOAT_EQ(line->get(Property::stroke_phase), phase);
  run_for(3s);
  EXPECT_FALSE(animator_.running());
  host_.show(nearby, nearby.fixtures.at("connecting"), "pairing:0");
  EXPECT_EQ(stage_.find("pairing-display-line-1"), nullptr);
  const auto* transfer = stage_.find("pairing-arriving-page");
  ASSERT_TRUE(transfer);
  run_for(1s);
  const float transfer_x = transfer->frame().x;
  EXPECT_GT(transfer_x, 80);
  host_.show(nearby, nearby.fixtures.at("connecting"), "pairing:0");
  EXPECT_FLOAT_EQ(transfer->frame().x, transfer_x);
  EXPECT_FALSE(animator_.moving(*stage_.find("pairing-display")));
  EXPECT_FALSE(animator_.moving(*stage_.find("pairing-phone")));
  kit::set_reduced_motion(true);
  animator_.set_reduced_motion(true);
  host_.show(nearby, nearby.fixtures.at("connecting"), "pairing:0");
  run_for(1s);
  EXPECT_FALSE(animator_.running());
  kit::set_reduced_motion(false);
  EXPECT_FLOAT_EQ(stage_.find("pairing-phone")->get(Property::rotate_z), 0);
}

TEST_F(HostTest, PhoneProgressAnimatesOnlyTheChangingRows) {
  const auto& nearby = *screens().find("setup.nearby");
  host_.show(nearby, nearby.fixtures.at("phone-paired"), "authorized:2");
  run_for(1s);
  const auto* words = stage_.find("setup-words");
  const auto* visual = stage_.find("setup-visual");
  const auto* paired = stage_.find("setup-status-0-done");
  ASSERT_TRUE(words);
  ASSERT_TRUE(visual);
  ASSERT_TRUE(paired);
  host_.show(nearby, nearby.fixtures.at("online"), "authorized:2");
  EXPECT_EQ(stage_.children().size(), 1u);
  EXPECT_EQ(stage_.find("setup-words"), words);
  EXPECT_EQ(stage_.find("setup-visual"), visual);
  EXPECT_EQ(stage_.find("setup-status-0-done"), paired);
  EXPECT_FALSE(animator_.moving(*words));
  EXPECT_FALSE(animator_.moving(*visual));
  EXPECT_FALSE(animator_.moving(*paired));
  const auto* wifi = stage_.find("setup-status-1-done");
  ASSERT_TRUE(wifi);
  EXPECT_TRUE(animator_.moving(*wifi));
  EXPECT_LT(wifi->scale(), 1);
  run_for(1s);
  EXPECT_FLOAT_EQ(wifi->scale(), 1);
}

TEST_F(HostTest, OpaquePagesKeepThePreviousBackgroundUntilTheNewPageArrives) {
  const auto view = [](const Json&) { return View{.fill = Color::hex(0x171514)}; };
  const Screen left{"left", view, {}};
  const Screen right{"right", view, {}};
  host_.show(left, Json::object());
  host_.show(right, Json::object());
  run_for(120ms);
  ASSERT_EQ(stage_.children().size(), 2u);
  EXPECT_EQ(stage_.children()[0]->opacity(), 1);
  EXPECT_GT(stage_.children()[1]->opacity(), 0);
  run_for(1s);
  ASSERT_EQ(stage_.children().size(), 1u);
  EXPECT_EQ(stage_.children()[0]->opacity(), 1);
}

TEST_F(HostTest, NarrowModeFitsTheSameLayoutInsideThePanel) {
  host_.resize({960, 720}, 1);
  const Screen edge{
      "edge",
      [](const Json& state) {
        EXPECT_EQ(state.value("viewport_width", 0.f), 1280);
        return View{
            .width = fill,
            .height = fill,
            .axis = Axis::overlay,
            .children = {
                {.id = "edge", .focusable = true, .width = 100, .height = 30, .right = 0, .bottom = 0}}};
      },
      {}};
  host_.show(edge, Json::object());
  const auto& canvas = *stage_.children().front()->children().front();
  EXPECT_NEAR(canvas.scale(), .705f, .001f);
  EXPECT_LT(360 + canvas.frame().height * canvas.scale() / 2, 720);
  EXPECT_LT(480 + canvas.frame().width * canvas.scale() / 2, 960);
  EXPECT_EQ(host_.focused(), "edge");
}

TEST_F(HostTest, GoingAwayMidSwitchIsSafe) {
  {
    Layer stage;
    ScreenHost host(stage, fonts_, images_, icons_, animator_);
    host.show(first, Json::object());
    host.press(Key::right);
    host.show(second, Json::object());
    run_for(50ms);
  }
  run_for(2s);
}

}  // namespace
}  // namespace nexiq
