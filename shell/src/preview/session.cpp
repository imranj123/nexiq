#include "preview/session.h"

#include <chrono>
#include <thread>

#include "app/app.h"
#include "app/content.h"
#include "core/assets.h"
#include "daemon/fake.h"
#include "media/images.h"
#include "motion/animator.h"
#include "render/background.h"
#include "render/target.h"
#include "ui/compositor.h"
#include "ui/host.h"
#include "ui/kit.h"

namespace nexiq {
namespace {

std::string hex(Color c) {
  const auto byte = [](float v) {
    return static_cast<unsigned>(std::lround(std::clamp(v, 0.0f, 1.0f) * 255));
  };
  char out[10];
  std::snprintf(out, sizeof out, "#%02X%02X%02X%02X", byte(c.r), byte(c.g), byte(c.b), byte(c.a));
  return out;
}

float rounded(float v) { return std::round(v * 100) / 100; }

Json describe(const Layer& layer, Vec2 origin, float parent_scale, const std::string& focused,
              const Animator& animator) {
  const Rect f = layer.frame();
  const float scale = parent_scale * layer.scale();
  const Vec2 at{origin.x + f.x * parent_scale + f.width * (parent_scale - scale) / 2,
                origin.y + f.y * parent_scale + f.height * (parent_scale - scale) / 2};
  Json j{{"bounds", {rounded(at.x), rounded(at.y), rounded(f.width * scale), rounded(f.height * scale)}},
         {"opacity", rounded(layer.opacity())}};
  if (!layer.name().empty()) j["id"] = layer.name();
  if (layer.fill().a > 0) j["fill"] = hex(layer.fill());
  if (layer.radius() > 0) j["radius"] = rounded(layer.radius());
  if (layer.scale() != 1) j["scale"] = rounded(layer.scale());
  if (!layer.text().empty()) j["text"] = layer.text();
  if (layer.image()) j["image"] = true;
  if (!focused.empty() && layer.name() == focused) j["focused"] = true;
  if (animator.moving(layer)) j["animating"] = true;
  Json children = Json::array();
  for (const auto& child : layer.children())
    children.push_back(describe(*child, at, scale, focused, animator));
  j["children"] = std::move(children);
  return j;
}

}  // namespace

Json describe_layers(const Layer& root, const std::string& focused, const Animator& animator) {
  return describe(root, {0, 0}, 1, focused, animator);
}

struct Session::Parts {
  Scene scene;
  Vec2 design;
  float density = 1;
  Fonts fonts{assets_dir()};
  Images images{256u << 20};
  Background background;
  Animator animator;
  Icons icons{assets_dir() / "icons"};
  Layer root{"root"};
  Layer* content = nullptr;
  std::unique_ptr<ScreenHost> host;
  // The app, for a whole-TV session.
  std::unique_ptr<FakeDaemon> daemon;
  std::unique_ptr<ScreenHost> notices;
  std::unique_ptr<ContentApp> content_app;
  std::unique_ptr<App> app;
  Animator::Clock::time_point now{};
  int elapsed_ms = 0;

  Parts(Size size, bool reduced_motion) {
    scene.size = size;
    scene.reduced_motion = reduced_motion;
    density = static_cast<float>(size.height) / Compositor::design_height;
    design = {static_cast<float>(size.width) / density, Compositor::design_height};
    animator.set_reduced_motion(reduced_motion);
    kit::set_reduced_motion(reduced_motion);
    root.set_frame({0, 0, design.x, design.y});
    root.set_content([this](Painter& painter, Vec2) { background.draw(painter.pixels()); });
    content = &root.add();
    content->set_frame({0, 0, design.x, design.y});
  }

  // Pictures decode on their own threads: wait for them, so a render shows
  // what the panel would once they are in.
  void settle_images() {
    for (auto waited = std::chrono::milliseconds(0); images.busy() && waited < std::chrono::seconds(10);
         waited += std::chrono::milliseconds(5)) {
      images.upload(64u << 20);
      update_hosts();
      std::this_thread::sleep_for(std::chrono::milliseconds(5));
    }
  }

  void update_hosts() {
    host->update();
    if (notices) notices->update();
  }
};

Session::Session(const Scene& scene) {
  const Screen* screen = screens().find(scene.screen);
  if (!screen) throw std::invalid_argument("no screen called " + scene.screen);
  Json state;
  if (scene.state) {
    state = *scene.state;
  } else if (const auto it = screen->fixtures.find(scene.fixture); it != screen->fixtures.end()) {
    state = it->second;
  } else {
    throw std::invalid_argument("screen " + scene.screen + " has no fixture " + scene.fixture);
  }
  parts_ = std::make_unique<Parts>(scene.size, scene.reduced_motion);
  Parts& p = *parts_;
  p.scene = scene;
  // The same host as on a TV: focus starts where it would, or on the scene's.
  p.host = std::make_unique<ScreenHost>(*p.content, p.fonts, p.images, p.icons, p.animator);
  p.host->resize(p.design, p.density);
  if (!scene.focus.empty()) state["initial_focus"] = scene.focus;
  p.host->show(*screen, state);
  p.host->update();
  p.settle_images();
}

Session::Session(const Json& daemon_state, Size size, bool reduced_motion)
    : parts_(std::make_unique<Parts>(size, reduced_motion)) {
  Parts& p = *parts_;
  p.daemon = std::make_unique<FakeDaemon>(daemon_state);
  Layer& pages = p.content->add("pages");
  Layer& system = p.root.add("system");
  Layer& notices = p.root.add("notices");
  for (Layer* l : {&pages, &system, &notices}) l->set_frame({0, 0, p.design.x, p.design.y});
  p.host = std::make_unique<ScreenHost>(system, p.fonts, p.images, p.icons, p.animator);
  p.notices = std::make_unique<ScreenHost>(notices, p.fonts, p.images, p.icons, p.animator);
  for (ScreenHost* h : {p.host.get(), p.notices.get()}) h->resize(p.design, p.density);
  p.app = std::make_unique<App>(*p.host, *p.notices, *p.daemon);
  p.content_app = std::make_unique<ContentApp>(pages, p.fonts, p.images, p.icons, p.animator, p.daemon.get());
  p.content_app->resize(p.design, p.density);
  frame();
  p.settle_images();
}

Session::~Session() = default;

void Session::frame() {
  Parts& p = *parts_;
  p.now += std::chrono::microseconds(16667);
  p.animator.tick(p.now);
  if (p.app) {
    const DaemonNews news = p.daemon->take();
    p.app->news(news, p.now);
    p.content_app->news(news, p.now);
    p.app->tick(p.now);
    p.content_app->update(p.now);
  }
  p.images.upload(64u << 20);
  p.update_hosts();
}

void Session::press(Key key) {
  Parts& p = *parts_;
  if (!p.app) {
    p.host->press(key);
    return;
  }
  const bool for_content = p.app->mode() == App::Mode::content && p.app->over() == App::Over::none &&
                           key != Key::home && key != Key::menu;
  if (for_content) {
    p.content_app->press(key);
  } else {
    p.app->press(key, p.now);
  }
  // The fake nexiqd answers what was asked within the same frame.
  frame();
}

void Session::advance(int ms) {
  for (int t = 0; t <= ms; t += 16) frame();
  parts_->elapsed_ms += ms;
}

Rendered Session::render() {
  Parts& p = *parts_;
  p.settle_images();
  const Size px = p.scene.size;
  Rendered out;
  {
    Compositor compositor;
    Target target;
    target.begin(px);
    compositor.draw(p.root, px, target.framebuffer());
    std::vector<uint8_t> bottom_up(static_cast<size_t>(px.width) * px.height * 4);
    glPixelStorei(GL_PACK_ALIGNMENT, 1);
    glReadPixels(0, 0, px.width, px.height, GL_RGBA, GL_UNSIGNED_BYTE, bottom_up.data());
    glBindFramebuffer(GL_FRAMEBUFFER, 0);
    std::vector<uint8_t> top_down(bottom_up.size());
    const size_t row = static_cast<size_t>(px.width) * 4;
    for (int y = 0; y < px.height; ++y) {
      std::copy_n(&bottom_up[row * static_cast<size_t>(px.height - 1 - y)], row,
                  &top_down[row * static_cast<size_t>(y)]);
    }
    out.png = encode_png(px, top_down);
  }
  Scene scene = p.scene;
  if (p.app) {
    // What is on screen, as a scene that renders it on its own.
    const Page& page = shown_page();
    scene.screen = page.screen.empty() ? "boot" : page.screen;
    scene.state = page.state.is_object() ? page.state : Json::object();
  }
  scene.focus = focused();
  scene.time_ms = p.elapsed_ms;
  out.tree = {{"scene", to_json(scene)},
              {"size", {{"width", px.width}, {"height", px.height}}},
              {"root", describe_layers(p.root, focused(), p.animator)}};
  return out;
}

// The system's page, or content's when nothing is over it.
const Page& Session::shown_page() const {
  const Parts& p = *parts_;
  if (!p.app->shown().screen.empty() || !p.content_app) return p.app->shown();
  return p.content_app->shown();
}

std::string Session::screen() const {
  if (parts_->app) return shown_page().screen;
  return parts_->host->screen();
}

std::string Session::focused() const { return parts_->host->focused(); }

Json Session::daemon_state() const { return parts_->daemon ? parts_->daemon->state() : Json(); }

}  // namespace nexiq
