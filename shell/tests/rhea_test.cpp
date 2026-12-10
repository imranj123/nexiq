#include <gtest/gtest.h>

#include <algorithm>

#include "core/assets.h"
#include "media/images.h"
#include "preview/preview.h"
#include "render/target.h"
#include "rhea/host.h"
#include "ui/host.h"
#include "ui/kit.h"

namespace nexiq::rhea {
namespace {

TEST(RheaHost, LayoutAndInputDoNotNeedAWindowSystemOrGpu) {
  Window window({400, 200});
  Rid column = Rwidget_create(R_WIDGET_VBOX);
  Rpanel_set_spacing(column, 12);
  Rid first = Rwidget_add_child(column, Rbutton_create("First"));
  Rid second = Rwidget_add_child(column, Rbutton_create("Second"));
  Rwidget_set_size(first, 400, 48);
  Rwidget_set_size(second, 400, 48);
  window.content(column);
  window.update();
  float x, y, width, height;
  Rwidget_get_rect(second, &x, &y, &width, &height);
  EXPECT_FLOAT_EQ(y, 60);
  EXPECT_FLOAT_EQ(width, 400);
  EXPECT_GT(window.frame().instances.size(), 0u);
  Rwidget_focus(first);
  window.key(R_KEY_TAB);
  EXPECT_TRUE(Rwidget_is_focused(second));
}

TEST(RheaHost, WindowsKeepIndependentFramesAndClosingOneKeepsTheOtherAlive) {
  Window first({400, 200});
  first.content(Rbutton_create("First"));
  first.update();
  {
    Window second({300, 100});
    second.content(Rbutton_create("Second"));
    second.update();
    EXPECT_EQ(second.frame().width, 300u);
    EXPECT_EQ(first.frame().width, 400u);
  }
  first.resize({500, 240});
  first.update();
  EXPECT_EQ(first.frame().width, 500u);
  EXPECT_EQ(first.frame().height, 240u);
}

TEST(RheaHost, RuntimeCanBeRecreatedWithoutStaleWindowOrTextureHandles) {
  for (int i = 0; i < 3; ++i) {
    Window window({200, 100});
    window.content(Rlabel_create("Network"));
    window.update();
    EXPECT_FALSE(window.frame().commands.empty());
  }
}

class RheaGpu : public testing::Test {
 protected:
  RheaGpu()
      : display_(open_display(
#ifdef NEXIQ_HEADLESS
            Backend::headless,
#else
            Backend::window,
#endif
            {1280, 720}, Visibility::hidden)) {
  }

  std::array<uint8_t, 4> pixel(int x, int y) {
    std::array<uint8_t, 4> value{};
    glReadPixels(x, 719 - y, 1, 1, GL_RGBA, GL_UNSIGNED_BYTE, value.data());
    return value;
  }

  std::unique_ptr<Display> display_;
  Fonts fonts_{assets_dir()};
};

TEST_F(RheaGpu, ViewportTextDoesNotPaintBlackOverTheFocusedRow) {
  const Screen* screen = screens().find("settings.page");
  ASSERT_NE(screen, nullptr);
  Json state = screen->fixtures.at("default");
  state["focus"] = "General";
  View view = screen->view(state);
  const auto canvas = std::ranges::find(view.children, "rhea-settings", &View::id);
  ASSERT_NE(canvas, view.children.end());
  ASSERT_TRUE(canvas->host_paint);
  Target target;
  target.begin({1280, 720});
  glViewport(0, 0, 1280, 720);
  Painter painter;
  Icons icons(assets_dir() / "icons");
  painter.begin({1280, 720}, {canvas->width, canvas->height});
  canvas->host_paint(painter, {canvas->width, canvas->height}, fonts_, icons);
  // Inside the first Ember tile, clear of the title and icon.
  const auto color = pixel(200, 60);
  EXPECT_NEAR(color[0], 255, 2);
  EXPECT_NEAR(color[1], 143, 2);
  EXPECT_NEAR(color[2], 87, 2);
}

TEST_F(RheaGpu, RoundedFillClippingAndAlphaPreserveTheHostsFramebuffer) {
  Target target;
  target.begin({1280, 720});
  glViewport(0, 0, 1280, 720);
  Painter painter;
  painter.begin({1280, 720}, {1280, 720});
  painter.fill({0, 0, 1280, 720}, 0, Color::hex(0x0000FF));
  Frame frame{1280, 720};
  RDrawInstance rectangle{};
  rectangle.rect[0] = 100;
  rectangle.rect[1] = 100;
  rectangle.rect[2] = 300;
  rectangle.rect[3] = 200;
  rectangle.clip[0] = 150;
  rectangle.clip[1] = 0;
  rectangle.clip[2] = 1280;
  rectangle.clip[3] = 720;
  rectangle.radii[0] = rectangle.radii[1] = rectangle.radii[2] = rectangle.radii[3] = 20;
  rectangle.color = 0x800000FFu;
  frame.instances.push_back(rectangle);
  RDrawCommand command{};
  command.type = R_DRAW_INSTANCES;
  command.instance_count = 1;
  frame.commands.push_back(command);
  const auto framebuffer = target.framebuffer();
  Renderer renderer;
  renderer.draw(frame, painter, fonts_);
  GLint bound;
  glGetIntegerv(GL_FRAMEBUFFER_BINDING, &bound);
  EXPECT_EQ(static_cast<GLuint>(bound), framebuffer);
  EXPECT_NEAR(pixel(200, 150)[0], 128, 2);
  EXPECT_NEAR(pixel(200, 150)[2], 127, 2);
  EXPECT_EQ(pixel(140, 150)[0], 0);
  EXPECT_EQ(pixel(299, 101)[0], 0);
  EXPECT_FALSE(glIsEnabled(GL_SCISSOR_TEST));
}

TEST_F(RheaGpu, SettingsRetainsFocusAndDeterministicReducedMotionPreviews) {
  Scene scene;
  scene.screen = "settings.page";
  scene.focus = "Network";
  scene.reduced_motion = true;
  const auto first = render(scene);
  const auto second = render(scene);
  EXPECT_EQ(first.png, second.png);
  EXPECT_EQ(first.tree, second.tree);
  const std::string tree = first.tree.dump();
  EXPECT_NE(tree.find("rhea-settings"), std::string::npos);
  EXPECT_NE(tree.find("Network"), std::string::npos);
}

TEST_F(RheaGpu, ResizingAnExistingTextureInvalidatesItsGpuCopy) {
  Target target;
  target.begin({1280, 720});
  glViewport(0, 0, 1280, 720);
  Painter painter;
  painter.begin({1280, 720}, {1280, 720});
  Window window({1280, 720});
  const uint8_t red[] = {255, 0, 0, 255};
  const Rid texture = Rtexture_create_from_pixels(red, 1, 1);
  const Rid image = Rwidget_create(R_WIDGET_IMAGE);
  Rimage_set_texture(image, texture);
  window.content(image);
  window.update();
  Renderer renderer;
  renderer.draw(window.frame(), painter, fonts_);
  EXPECT_EQ(pixel(640, 360)[0], 255);
  const uint8_t green[] = {0, 255, 0, 255, 0, 255, 0, 255, 0, 255, 0, 255, 0, 255, 0, 255};
  Rtexture_update(texture, green, 2, 2);
  window.update();
  renderer.draw(window.frame(), painter, fonts_);
  EXPECT_EQ(pixel(640, 360)[0], 0);
  EXPECT_EQ(pixel(640, 360)[1], 255);
  Rtexture_destroy(texture);
}

TEST_F(RheaGpu, BuiltInGlyphAtlasIsUploadedAndDoesNotClearTheHostBackground) {
  Target target;
  target.begin({1280, 720});
  glViewport(0, 0, 1280, 720);
  Painter painter;
  painter.begin({1280, 720}, {1280, 720});
  painter.fill({0, 0, 1280, 720}, 0, Color::hex(0x0000FF));
  Window window({1280, 720});
  Rid label = Rlabel_create("Network");
  Rlabel_set_text_size(label, 40);
  window.content(label);
  window.update();
  Renderer renderer;
  renderer.draw(window.frame(), painter, fonts_);
  EXPECT_EQ(pixel(1000, 600)[2], 255);
  int visible = 0;
  for (int y = 0; y < 60; ++y) {
    for (int x = 0; x < 250; ++x)
      if (pixel(x, y)[0] > 100) ++visible;
  }
  EXPECT_GT(visible, 100);
}

}  // namespace
}  // namespace nexiq::rhea
