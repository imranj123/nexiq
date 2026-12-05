#include "ui/host.h"

#include <algorithm>

#include "ui/kit.h"

namespace nexiq {

struct ScreenHost::Page {
  const Screen* screen = nullptr;
  Json state;
  Layer* layer = nullptr;
  Layer* canvas = nullptr;
  Layer* material = nullptr;
  Vec2 layout;
  bool opaque = false;
  std::unique_ptr<Tree> backdrop;
  std::unique_ptr<Tree> tree;
  Focus focus;
};

ScreenHost::ScreenHost(Layer& stage, Fonts& fonts, Images& images, Icons& icons, Animator& animator)
    : stage_(stage), fonts_(fonts), images_(images), icons_(icons), animator_(animator) {}

ScreenHost::~ScreenHost() {
  for (auto* p : {page_.get()}) {
    if (p) {
      p->tree.reset();
      p->backdrop.reset();
      p->layer->remove();
    }
  }
  for (auto& p : leaving_) {
    p->tree.reset();
    p->backdrop.reset();
    p->layer->remove();
  }
}

void ScreenHost::resize(Vec2 design, float density) {
  if (design.x == design_.x && design.y == design_.y && density == density_) return;
  design_ = design;
  density_ = density;
  if (page_) {
    position(*page_);
    render(*page_, false);
  }
  for (auto& old : leaving_) {
    position(*old);
    render(*old, false);
  }
}

void ScreenHost::position(Page& page) {
  const bool full_bleed = page.screen->full_bleed || page.screen->id == "boot" || page.screen->id == "sleep";
  page.layout = {full_bleed ? design_.x : std::max(1280.0f, design_.x), design_.y};
  // The TV can crop the outer few percent. Preserve the design's proportions
  // on narrow modes as well, while leaving the scanout at the detected mode.
  const float scale = full_bleed ? 1 : .94f * design_.x / page.layout.x;
  page.layer->set_size(design_);
  if (page.material) page.material->set_size(design_);
  page.canvas
      ->set_frame(
          {(design_.x - page.layout.x) / 2, (design_.y - page.layout.y) / 2, page.layout.x, page.layout.y})
      .set_scale(scale);
  page.tree->set_density(density_ * scale);
  if (page.backdrop) {
    page.backdrop->set_density(density_);
    page.backdrop->show({.image = page.screen->backdrop}, design_);
  }
}

void ScreenHost::render(Page& page, bool animate) {
  Json state = page.state;
  state["viewport_width"] = page.layout.x;
  const auto draw = [&] {
    View view = page.screen->view(state);
    // The solid backing can still extend to the panel edge.
    Layer& backing = page.material ? *page.material : *page.layer;
    backing.set_fill({});
    page.opaque = false;
    if (!view.fill_to && view.radius == 0 && view.opacity == 1) {
      backing.set_fill(view.fill);
      page.opaque = view.fill.a >= 1;
      view.fill = {};
    }
    page.tree->show(view, page.layout, animate ? &animator_ : nullptr);
  };
  if (!page.focus.current().empty()) state["focus"] = page.focus.current();
  draw();
  const auto before = page.focus.current();
  page.focus.update(page.tree->focusables());
  if (page.focus.current() != before) {
    state["focus"] = page.focus.current();
    draw();
  }
}

void ScreenHost::show(const Screen& screen, Json state, const std::string& key) {
  const std::string page_key = key.empty() ? screen.id : key;
  if (page_ && key_ == page_key) {
    page_->state = std::move(state);
    render(*page_, true);
    return;
  }
  const bool switching = page_ != nullptr;
  auto page = std::make_unique<Page>();
  page->screen = &screen;
  page->state = std::move(state);
  page->layer = &stage_.add("page:" + screen.id);
  if (!screen.backdrop.empty()) {
    page->backdrop = std::make_unique<Tree>(page->layer->add(), fonts_, images_, icons_);
    page->material = &page->layer->add();
  }
  page->canvas = &page->layer->add();
  page->tree = std::make_unique<Tree>(*page->canvas, fonts_, images_, icons_);
  position(*page);
  page->tree->set_animator(&animator_);
  render(*page, false);
  // A page can open on its current choice rather than the first item.
  if (const auto it = page->state.find("initial_focus"); it != page->state.end() && it->is_string()) {
    page->focus.set(it->get<std::string>(), page->tree->focusables());
    render(*page, false);
  }

  if (switching) {
    const bool setup_handoff = screen.id.starts_with("setup.") && page_->screen->id.starts_with("setup.") &&
                               page->opaque && page_->opaque;
    // Keep an opaque old page behind an opaque arrival so video cannot flash
    // between setup and Settings pages. Transparent overlays crossfade together.
    const auto delay = page->opaque && page_->opaque ? tv_motion::fade.duration : Millis(0);
    if (delay.count() && page_->layer->opacity() < 1) {
      animator_.stop(*page_->layer, Property::opacity);
      page_->layer->set_opacity(1);
    }
    leave(std::move(page_), setup_handoff ? Millis(1) : delay);
    Layer* arriving = page->layer;
    if (!setup_handoff) {
      animator_.immediately([&] { arriving->set_opacity(0); });
      animator_.animate(tv_motion::fade, [&] { arriving->set_opacity(1); });
    }
  }
  if (!kit::reduced_motion() && !screen.id.starts_with("setup.") &&
      (switching || screen.id.starts_with("settings.") || screen.id == "home" || screen.id == "strip")) {
    Layer& canvas = *page->canvas;
    const auto frame = canvas.frame();
    const auto scale = canvas.scale();
    animator_.immediately(
        [&] { canvas.set_position({frame.x, frame.y + tv_motion::push_dx / 2}).set_scale(scale * .975f); });
    animator_.animate(tv_motion::page, [&] { canvas.set_position({frame.x, frame.y}).set_scale(scale); });
  }
  page_ = std::move(page);
  key_ = page_key;
}

void ScreenHost::leave(std::unique_ptr<Page> page, Millis delay) {
  Layer* old = page->layer;
  leaving_.push_back(std::move(page));
  animator_.animate(
      Tween{delay.count() ? Millis(1) : tv_motion::push.duration, curves::ease_out, delay},
      [&] { old->set_opacity(0); },
      [this, alive = std::weak_ptr<bool>(alive_), old] {
        if (alive.expired()) return;
        std::erase_if(leaving_, [old](auto& p) {
          if (p->layer != old) return false;
          p->tree.reset();
          p->backdrop.reset();
          p->layer->remove();
          return true;
        });
      });
}

void ScreenHost::clear() {
  if (page_) leave(std::move(page_));
  key_.clear();
}

bool ScreenHost::press(Key key) {
  if (!page_) return false;
  if (key != Key::up && key != Key::down && key != Key::left && key != Key::right) return false;
  if (!page_->focus.move(key, page_->tree->focusables())) return false;
  render(*page_, true);
  Layer* item = page_->tree->find(page_->focus.current());
  if (!item || kit::reduced_motion()) return true;
  const auto in_tiles = std::ranges::any_of(page_->tree->focusables(), [&](const Focusable& f) {
    return f.id == page_->focus.current() && f.group == "tiles";
  });
  if (in_tiles) {
    const float x = key == Key::up ? -5.0f : key == Key::down ? 5.0f : 0;
    const float y = key == Key::left ? -6.0f : key == Key::right ? 6.0f : 0;
    animator_.animate(
        tv_motion::focus, [&] { item->set_tilt(x, y); },
        [this, alive = std::weak_ptr<bool>(alive_), page = page_.get(), id = page_->focus.current()] {
          if (alive.expired()) return;
          if (Layer* still = item_on(page, id)) {
            animator_.animate(Spring{0.6f, 0.9f}, [&] { still->set_tilt(0, 0); });
          }
        });
  }
  return true;
}

// The item with this id, if its page is still the one on screen.
Layer* ScreenHost::item_on(const Page* page, const std::string& id) const {
  return page_.get() == page && page ? page->tree->find(id) : nullptr;
}

const std::string& ScreenHost::focused() const {
  static const std::string none;
  return page_ ? page_->focus.current() : none;
}

const std::string& ScreenHost::screen() const {
  static const std::string none;
  return page_ ? page_->screen->id : none;
}

void ScreenHost::update() {
  if (page_) {
    page_->tree->update();
    if (page_->backdrop) page_->backdrop->update();
  }
  for (auto& p : leaving_) {
    p->tree->update();
    if (p->backdrop) p->backdrop->update();
  }
}

bool ScreenHost::complete() const {
  return !page_ || (page_->tree->complete() && (!page_->backdrop || page_->backdrop->complete()));
}

const std::vector<Focusable>& ScreenHost::focusables() const {
  static const std::vector<Focusable> none;
  return page_ ? page_->tree->focusables() : none;
}

}  // namespace nexiq
