#include "ui/compositor.h"

#include <gtest/gtest.h>

#include <array>

#include "media/playlist.h"
#include "platform/display.h"

#if defined(NEXIQ_HEADLESS)
namespace nexiq {
namespace {

using Pixel = std::array<int, 3>;

class CompositorTest : public testing::Test {
 protected:
  static constexpr Size hd{1280, 720};

  CompositorTest() : display_(open_display(Backend::headless, hd)) { root_.set_frame({0, 0, 1280, 720}); }

  CompositeStats frame() {
    const auto stats = compositor_->draw(root_, hd);
    display_->present();
    pixels_ = display_->pixels();
    return stats;
  }

  Pixel at(int x, int y) const {
    const auto* p = &pixels_[(static_cast<size_t>(y) * hd.width + static_cast<size_t>(x)) * 4];
    return {p[0], p[1], p[2]};
  }

  static Layer::Paint solid(Color color) {
    return [color](Painter& painter, Vec2 size) { painter.fill({0, 0, size.x, size.y}, 0, color); };
  }

  std::unique_ptr<Display> display_;
  std::unique_ptr<Compositor> compositor_ = std::make_unique<Compositor>();
  Layer root_;
  std::vector<uint8_t> pixels_;
};

constexpr Pixel black{0, 0, 0};
constexpr Pixel white{255, 255, 255};
constexpr Pixel red{255, 0, 0};

TEST_F(CompositorTest, FlowStrokeBendsLocallyWithoutRepaintingATexture) {
  auto& stroke = root_.add().set_frame({140, 270, 1000, 180}).set_fill(Color::white(1));
  stroke.set_flow_stroke(FlowStroke{2, 60, 1.3f, .1f});
  const auto centres = [&] {
    std::array<float, 5> values{};
    for (int column = 0; column < 5; ++column) {
      float mass = 0, weighted = 0;
      for (int y = 270; y < 450; ++y) {
        const float ink = static_cast<float>(at(240 + column * 180, y)[0]);
        mass += ink;
        weighted += ink * static_cast<float>(y);
      }
      EXPECT_GT(mass, 100);
      values[static_cast<size_t>(column)] = mass > 0 ? weighted / mass : 0;
    }
    return values;
  };
  stroke.set(Property::stroke_phase, .15f);
  EXPECT_EQ(frame().redrawn, 0);
  const auto first = centres();
  stroke.set(Property::stroke_phase, .55f);
  EXPECT_TRUE(root_.needs_frame());
  EXPECT_EQ(frame().redrawn, 0);
  const auto second = centres();
  float least = 1000, most = -1000;
  for (size_t i = 0; i < first.size(); ++i) {
    least = std::min(least, second[i] - first[i]);
    most = std::max(most, second[i] - first[i]);
  }
  EXPECT_LT(least, -20);
  EXPECT_GT(most, 20) << "different parts must bend in opposite directions, not translate together";
  EXPECT_EQ(stroke.frame().x, 140);
  EXPECT_EQ(stroke.frame().y, 270);
  EXPECT_EQ(stroke.get(Property::rotate_z), 0);
  EXPECT_EQ(at(640, 200), black);
  EXPECT_EQ(at(640, 500), black);
}

TEST_F(CompositorTest, RoundedCornersAreCutWithSmoothEdges) {
  root_.add().set_frame({100, 100.5f, 200, 100}).set_radius(20).set_fill(Color::white(1));
  frame();
  EXPECT_EQ(at(200, 150), white);
  EXPECT_EQ(at(101, 101), black);
  EXPECT_NEAR(at(150, 100)[0], 128, 8) << "an edge through a pixel's centre covers half of it";
  EXPECT_EQ(at(100, 150), white);
  EXPECT_EQ(at(99, 150), black);
}

TEST_F(CompositorTest, OpacityAndScaleAboutTheCentre) {
  root_.add().set_frame({100, 100, 100, 100}).set_scale(2).set_opacity(0.5f).set_fill(Color::white(1));
  frame();
  EXPECT_NEAR(at(60, 60)[0], 128, 1);
  EXPECT_EQ(at(40, 150), black);
}

TEST_F(CompositorTest, CachedContentLooksLikeADirectFill) {
  root_.add().set_frame({100, 100, 200, 100}).set_radius(20).set_fill(Color::hex(0x3366CC));
  root_.add().set_frame({400, 100, 200, 100}).set_radius(20).set_content(solid(Color::hex(0x3366CC)));
  frame();
  for (int y = 96; y < 205; y += 3) {
    for (int x = 96; x < 305; x += 3) {
      const Pixel direct = at(x, y);
      const Pixel cached = at(x + 300, y);
      for (int c = 0; c < 3; ++c) ASSERT_NEAR(direct[c], cached[c], 2) << x << "," << y;
    }
  }
}

TEST_F(CompositorTest, ClippingCutsChildrenToTheCorners) {
  Layer& panel = root_.add().set_frame({100, 100, 200, 200}).set_radius(40).set_clips(true);
  panel.add().set_frame({-50, -50, 400, 400}).set_fill(Color::hex(0xFF0000));
  frame();
  EXPECT_EQ(at(200, 200), red);
  EXPECT_EQ(at(90, 200), black);
  EXPECT_EQ(at(104, 104), black);
}

TEST_F(CompositorTest, MovingALayerRedrawsNothing) {
  Layer& a = root_.add().set_frame({0, 0, 100, 100}).set_content(solid(Color::white(1)));
  root_.add().set_frame({200, 0, 100, 100}).set_content(solid(Color::white(1)));
  root_.add().set_frame({400, 0, 100, 100}).set_content(solid(Color::white(1)));
  EXPECT_EQ(frame().redrawn, 3);

  a.set_position({50, 50}).set_scale(1.1f).set_opacity(0.8f).set_tilt(4, -6);
  EXPECT_TRUE(root_.needs_frame());
  EXPECT_EQ(frame().redrawn, 0);
  EXPECT_FALSE(root_.needs_frame());
  EXPECT_NEAR(at(105, 105)[0], 204, 1);
}

TEST_F(CompositorTest, ReusedVideoTextureStillRequestsPresentation) {
  struct ReusedTexture : Media {
    std::shared_ptr<Texture> pixels = std::make_shared<Texture>(Size{64, 64});
    bool ready() const override { return true; }
    bool failed() const override { return false; }
    void start(Clock::time_point) override {}
    bool update(Clock::time_point) override { return true; }
    std::optional<Nanos> remaining(Clock::time_point) const override { return std::chrono::minutes(1); }
    bool finished(Clock::time_point) const override { return false; }
    std::shared_ptr<const Texture> texture() const override { return pixels; }
  };
  Animator animator;
  Playlist playlist(root_, animator, [](const PlaylistItem&) { return std::make_unique<ReusedTexture>(); },
                    {{.kind = PlaylistItem::Kind::video}});
  const auto now = Media::Clock::now();
  playlist.update(now);
  playlist.update(now + std::chrono::milliseconds(17));
  ASSERT_EQ(playlist.showing(), 0u);
  frame();
  ASSERT_FALSE(root_.needs_frame());
  playlist.update(now + std::chrono::milliseconds(34));
  EXPECT_TRUE(root_.needs_frame());
}

TEST_F(CompositorTest, InvalidatingRedrawsOnlyThatLayer) {
  root_.add().set_frame({0, 0, 100, 100}).set_content(solid(Color::white(1)));
  Layer& b = root_.add().set_frame({200, 0, 100, 100}).set_content(solid(Color::white(1)));
  frame();
  b.invalidate();
  EXPECT_EQ(frame().redrawn, 1);
  b.set_size({120, 100});
  EXPECT_EQ(frame().redrawn, 1);
}

TEST_F(CompositorTest, AChangeInsideAClipRedrawsTheClipOnly) {
  Layer& panel = root_.add().set_frame({100, 100, 200, 200}).set_clips(true);
  Layer& inner = panel.add().set_frame({0, 0, 50, 50}).set_fill(Color::white(1));
  root_.add().set_frame({400, 0, 100, 100}).set_content(solid(Color::white(1)));
  frame();
  inner.set_position({20, 20});
  EXPECT_EQ(frame().redrawn, 1);
  EXPECT_EQ(at(125, 125), white);
  EXPECT_EQ(at(105, 105), black);
}

TEST_F(CompositorTest, GlassBlursWhatIsBehindIt) {
  root_.add().set_frame({0, 0, 640, 720}).set_fill(Color::white(1));
  Layer& glass = root_.add().set_frame({440, 200, 400, 300}).set_radius(30).set_backdrop(40, 1);
  glass.set_fill(Color::white(0.0f));
  EXPECT_EQ(frame().blurred, 1);
  EXPECT_EQ(at(470, 350)[0], 255) << "far inside the white half, still white";
  EXPECT_EQ(at(810, 350)[0], 0) << "far inside the black half, still black";
  const int edge = at(640, 350)[0];
  EXPECT_GT(edge, 60);
  EXPECT_LT(edge, 200) << "at the edge, the two halves blur together";
  EXPECT_EQ(at(639, 150)[0], 255) << "outside the glass, the edge stays sharp";
  EXPECT_EQ(at(641, 150)[0], 0);
}

TEST_F(CompositorTest, FlatBackdropKeepsContrastWithoutCopyingTheFrame) {
  root_.add().set_frame({0, 0, 1280, 720}).set_fill(Color::white(1));
  root_.add()
      .set_frame({440, 200, 400, 300})
      .set_radius(30)
      .set_backdrop(40, 1)
      .set_fill(Color::white(0.1f))
      .set_border(2, 1, Color::hex(0xFF0000));
  compositor_ = std::make_unique<Compositor>(false);
  EXPECT_EQ(frame().blurred, 0);
  EXPECT_NEAR(at(640, 350)[0], 129, 2);
  EXPECT_EQ(at(640, 200), red);
  EXPECT_EQ(at(441, 201), white);
  EXPECT_EQ(at(400, 350), white);
}

TEST_F(CompositorTest, GradientsRunAtTheirAngle) {
  root_.add().set_frame({100, 100, 200, 400}).set_fill(Color::white(1)).set_gradient(Color::black(1), 180);
  frame();
  EXPECT_GT(at(200, 110)[0], 230) << "top";
  EXPECT_LT(at(200, 490)[0], 25) << "bottom";
  EXPECT_NEAR(at(200, 300)[0], 128, 8) << "middle";
}

TEST_F(CompositorTest, BordersSitInsideTheEdge) {
  root_.add().set_frame({100, 100, 200, 200}).set_border(2, 1);
  frame();
  EXPECT_EQ(at(100, 200)[0], 255);
  EXPECT_EQ(at(101, 200)[0], 255);
  EXPECT_EQ(at(103, 200)[0], 0);
  EXPECT_EQ(at(99, 200)[0], 0);
}

TEST_F(CompositorTest, PicturesShowTopRowFirst) {
  auto picture = std::make_shared<Texture>(Size{1, 2});
  const uint8_t rows[] = {255, 0, 0, 255, 0, 0, 255, 255};
  glBindTexture(GL_TEXTURE_2D, picture->id());
  glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
  glTexSubImage2D(GL_TEXTURE_2D, 0, 0, 0, 1, 2, GL_RGBA, GL_UNSIGNED_BYTE, rows);
  root_.add().set_frame({100, 100, 100, 200}).set_image(picture);
  frame();
  EXPECT_EQ(at(150, 110), red);
  EXPECT_EQ(at(150, 290), (Pixel{0, 0, 255}));
}

}  // namespace
}  // namespace nexiq
#endif
