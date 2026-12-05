#include "ui/view.h"

#include <algorithm>
#include <cmath>
#include <unordered_map>

#include "media/images.h"
#include "motion/animator.h"
#include "render/painter.h"
#include "ui/kit.h"

namespace nexiq {
namespace {

bool along_x(Axis axis) { return axis == Axis::row; }

Vec2 measure(const View& v, Vec2 room, const Fonts& fonts);

Vec2 content_size(const View& v, Vec2 room, const Fonts& fonts) {
  if (!v.text.empty() && v.style.shrink) {
    const Vec2 natural = fonts.layout(v.text, v.style).bounds;
    return {std::min(natural.x, room.x), std::min(natural.y, room.y)};
  }
  if (!v.text.empty()) {
    // The same half pixel of slack as placing it: text measured in a box
    // made from its own width must not wrap.
    const float wrap = (v.width >= 0 ? v.width : room.x) + 0.5f;
    return fonts.layout(v.text, v.style, std::isfinite(wrap) && wrap >= 0 ? wrap : unbounded).bounds;
  }
  const Vec2 inner{room.x - v.padding.left - v.padding.right, room.y - v.padding.top - v.padding.bottom};
  Vec2 size;
  for (size_t i = 0; i < v.children.size(); ++i) {
    const Vec2 c = measure(v.children[i], inner, fonts);
    const float gap = i ? v.gap : 0;
    if (v.axis == Axis::column) {
      size = {std::max(size.x, c.x), size.y + gap + c.y};
    } else if (v.axis == Axis::row) {
      size = {size.x + gap + c.x, std::max(size.y, c.y)};
    } else {
      size = {std::max(size.x, c.x), std::max(size.y, c.y)};
    }
  }
  return {size.x + v.padding.left + v.padding.right, size.y + v.padding.top + v.padding.bottom};
}

float resolve(float wanted, float content, float room) {
  if (wanted >= 0) return wanted;
  if (wanted == fill) return std::isfinite(room) ? room : content;
  return std::min(content, room);
}

Vec2 measure(const View& v, Vec2 room, const Fonts& fonts) {
  const bool needs_content = v.width < 0 || v.height < 0;
  const Vec2 content = needs_content ? content_size(v, room, fonts) : Vec2{};
  return {resolve(v.width, content.x, room.x), resolve(v.height, content.y, room.y)};
}

float offset(Place place, float slack) {
  return place == Place::centre ? slack / 2 : place == Place::end ? slack : 0;
}

void place(const View& v, Vec2 size, const Fonts& fonts, Placed& out) {
  if (!v.text.empty() && v.style.shrink) {
    TextStyle style = v.style;
    const Vec2 natural = fonts.layout(v.text, style).bounds;
    float s = 1;
    if (natural.x > size.x && natural.x > 0) s = std::min(s, size.x / natural.x);
    if (natural.y > size.y && natural.y > 0) s = std::min(s, size.y / natural.y);
    style.size *= s;
    out.text = fonts.layout(v.text, style);
    return;
  }
  if (!v.text.empty()) {
    // Half a pixel of slack: a label laid out at exactly its measured width
    // can otherwise wrap its last letter on rounding.
    out.text = fonts.layout(v.text, v.style, size.x + 0.5f);
    return;
  }
  const Rect inner{v.padding.left, v.padding.top, size.x - v.padding.left - v.padding.right,
                   size.y - v.padding.top - v.padding.bottom};
  out.children.resize(v.children.size());
  if (v.axis == Axis::overlay) {
    for (size_t i = 0; i < v.children.size(); ++i) {
      const View& c = v.children[i];
      Vec2 room{inner.width, inner.height};
      if (c.left && c.right) room.x = inner.width - *c.left - *c.right;
      if (c.top && c.bottom) room.y = inner.height - *c.top - *c.bottom;
      Vec2 s = measure(c, room, fonts);
      if (c.left && c.right && c.width == fit) s.x = room.x;
      if (c.top && c.bottom && c.height == fit) s.y = room.y;
      const float x = c.left    ? inner.x + *c.left
                      : c.right ? inner.x + inner.width - *c.right - s.x
                                : inner.x + offset(v.justify, inner.width - s.x);
      const float y = c.top      ? inner.y + *c.top
                      : c.bottom ? inner.y + inner.height - *c.bottom - s.y
                                 : inner.y + offset(v.align, inner.height - s.y);
      out.children[i].frame = {x, y, s.x, s.y};
      place(c, s, fonts, out.children[i]);
    }
    return;
  }

  const bool x = along_x(v.axis);
  const float main_room = x ? inner.width : inner.height;
  const float cross_room = x ? inner.height : inner.width;
  std::vector<Vec2> sizes(v.children.size());
  float used = v.children.empty() ? 0 : v.gap * static_cast<float>(v.children.size() - 1);
  int fills = 0;
  for (size_t i = 0; i < v.children.size(); ++i) {
    const View& c = v.children[i];
    if ((x ? c.width : c.height) == fill) {
      ++fills;
      continue;
    }
    sizes[i] = measure(c, {inner.width, inner.height}, fonts);
    used += x ? sizes[i].x : sizes[i].y;
  }
  const float share = fills ? std::max(0.0f, main_room - used) / static_cast<float>(fills) : 0;
  for (size_t i = 0; i < v.children.size(); ++i) {
    const View& c = v.children[i];
    if ((x ? c.width : c.height) != fill) continue;
    const Vec2 room = x ? Vec2{share, inner.height} : Vec2{inner.width, share};
    sizes[i] = measure(c, room, fonts);
    (x ? sizes[i].x : sizes[i].y) = share;
    used += share;
  }

  float along = (x ? inner.x : inner.y) + (fills ? 0 : offset(v.justify, main_room - used));
  for (size_t i = 0; i < v.children.size(); ++i) {
    const Vec2 s = sizes[i];
    const float cross = offset(v.align, cross_room - (x ? s.y : s.x));
    out.children[i].frame =
        x ? Rect{along, inner.y + cross, s.x, s.y} : Rect{inner.x + cross, along, s.x, s.y};
    along += (x ? s.x : s.y) + v.gap;
    place(v.children[i], s, fonts, out.children[i]);
  }
}

enum class Kind : uint8_t { box, text, image, paint, icon };

Kind kind_of(const View& v) {
  if (!v.text.empty()) return Kind::text;
  if (!v.icon.empty()) return Kind::icon;
  if (!v.image.empty()) return Kind::image;
  if (v.paint || v.host_paint) return Kind::paint;
  return Kind::box;
}

bool kit_reduced_motion() { return kit::reduced_motion(); }

std::string key_of(const View& v, size_t index) { return v.id.empty() ? "#" + std::to_string(index) : v.id; }

}  // namespace

Placed lay_out(const View& view, Vec2 size, const Fonts& fonts) {
  Placed root;
  root.frame = {0, 0, size.x, size.y};
  place(view, size, fonts, root);
  return root;
}

struct Tree::Node {
  Layer* layer = nullptr;
  Kind kind = Kind::box;
  std::string key;
  std::string text;
  float text_width = -1;
  float text_size = 0;
  Color text_color;
  std::filesystem::path image;
  Size image_box;
  Fit image_fit = Fit::cover;
  bool image_pending = false;
  float spin = 0;
  float pulse = 0;
  float wave = 0;
  std::optional<Travel> travel;
  float breathe = 0;
  std::vector<Node> children;
};

Tree::Tree(Layer& host, Fonts& fonts, Images& images, Icons& icons)
    : host_(host), fonts_(fonts), images_(images), icons_(icons) {}

Tree::~Tree() {
  if (root_) root_->layer->remove();
}

Tree::Node Tree::make(Layer& parent, const View& view) {
  Node node;
  node.layer = &parent.add(view.id);
  node.kind = kind_of(view);
  return node;
}

void Tree::show(const View& view, Vec2 size, Animator* animator) {
  const Placed placed = lay_out(view, size, fonts_);
  const bool fresh = !root_ || root_->kind != kind_of(view);
  if (fresh) {
    if (root_) root_->layer->remove();
    root_ = std::make_unique<Node>(make(host_, view));
  }
  animator_ = animator;
  if (animator) {
    focusables_.clear();
    animator->animate(tv_motion::focus, [&] { mount(*root_, view, placed, fresh, {0, 0}); });
  } else {
    focusables_.clear();
    mount(*root_, view, placed, fresh, {0, 0});
  }
  animator_ = nullptr;
}

void Tree::mount(Node& node, const View& v, const Placed& p, bool fresh, Vec2 origin) {
  Layer& layer = *node.layer;
  Animator* motion = spinner_ ? spinner_ : animator_;
  if (motion && kit_reduced_motion())
    for (const auto& track : v.arrival) motion->stop(layer, track.property);
  const auto set_arrival = [&](Property property, float value) {
    if (!fresh && motion && !kit_reduced_motion() &&
        std::ranges::any_of(v.arrival, [&](const ArrivalTrack& track) { return track.property == property; }))
      return;
    if (!fresh && v.enter && motion && motion->target(layer, property) == value &&
        layer.get(property) != value)
      return;
    layer.set(property, value);
  };
  const Vec2 at{origin.x + p.frame.x, origin.y + p.frame.y};
  if (v.focusable && !v.id.empty())
    focusables_.push_back({v.id, {at.x, at.y, p.frame.width, p.frame.height}, v.group});
  const auto set_look = [&] {
    layer.set_size({p.frame.width, p.frame.height});
    set_arrival(Property::y, p.frame.y);
    if (fresh || !v.travel) set_arrival(Property::x, p.frame.x);
    layer.set_fill(v.fill).set_radius(v.radius).set_shadow(v.shadow);
    layer.set_border(v.border.width, v.border.alpha, v.border.color);
    if (v.spin == 0) set_arrival(Property::rotate_z, v.rotate);
    if (v.fill_to) {
      layer.set_gradient(*v.fill_to, v.gradient);
    } else {
      layer.clear_gradient();
    }
    layer.set_backdrop(v.backdrop, v.saturation).set_clips(v.clips).set_raster_scale(v.raster_scale);
    if (fresh || (v.wave <= 0 && (!v.travel || v.travel->alternate)))
      set_arrival(Property::opacity, v.opacity);
    set_arrival(Property::scale, v.scale);
    layer.set_flow_stroke(v.flow_stroke);
    if (v.flow_stroke) set_arrival(Property::stroke_phase, 0);
  };
  if (fresh && animator_) {
    animator_->immediately(set_look);
  } else {
    set_look();
  }
  if (Animator* a = spinner_ ? spinner_ : animator_; fresh && v.enter && a) {
    const Enter e = *v.enter;
    const Vec2 home{p.frame.x, p.frame.y};
    const bool reduced = kit_reduced_motion();
    a->immediately([&] {
      layer.set_opacity(0)
          .set_position(reduced ? home : Vec2{home.x + e.from_offset.x, home.y + e.from_offset.y})
          .set_scale(reduced ? v.scale : e.from_scale);
    });
    const Tween fade = reduced ? tv_motion::fade : Tween{e.duration, e.curve, e.delay};
    a->animate(fade, [&] { layer.set_opacity(v.opacity); });
    if (!reduced) {
      Motion movement = fade;
      if (e.spring) {
        auto spring = *e.spring;
        spring.delay = e.delay;
        movement = spring;
      }
      a->animate(movement, [&] { layer.set_position(home).set_scale(v.scale); });
    }
  }

  if (fresh && motion && !kit_reduced_motion()) {
    for (const auto& track : v.arrival) {
      if (track.frames.empty()) continue;
      auto frames = track.frames;
      const float offset = track.property == Property::x   ? p.frame.x
                           : track.property == Property::y ? p.frame.y
                                                           : 0;
      for (auto& frame : frames) frame.value += offset;
      motion->stop(layer, track.property);
      motion->immediately([&] { layer.set(track.property, frames.front().value); });
      motion->keyframes(layer, track.property, std::span<const Keyframe>(frames), track.timing);
    }
  }

  if (node.kind == Kind::text) {
    const Color color = v.style.color;
    const bool same = node.text == v.text && node.text_width == p.frame.width &&
                      node.text_size == p.text.size && node.text_color.r == color.r &&
                      node.text_color.g == color.g && node.text_color.b == color.b &&
                      node.text_color.a == color.a;
    if (!same) {
      node.text = v.text;
      node.text_width = p.frame.width;
      node.text_size = p.text.size;
      node.text_color = color;
      layer.set_text(v.text);
      layer.set_content([fonts = &fonts_, laid = p.text, color](Painter& painter, Vec2) {
        fonts->draw(painter, laid, {0, 0}, color);
      });
    }
  }

  if (node.kind == Kind::paint) {
    if (v.host_paint) {
      layer.set_content([draw = v.host_paint, fonts = &fonts_, icons = &icons_](Painter& painter, Vec2 size) {
        draw(painter, size, *fonts, *icons);
      });
    } else
      layer.set_content(v.paint);
  }
  if (!v.semantic_text.empty()) layer.set_text(v.semantic_text);
  if (node.kind == Kind::icon) {
    const Color color = v.style.color;
    const bool same = node.text == v.icon && node.text_color.r == color.r && node.text_color.g == color.g &&
                      node.text_color.b == color.b && node.text_color.a == color.a &&
                      node.text_size == v.icon_stroke;
    if (!same) {
      node.text = v.icon;
      node.text_color = color;
      node.text_size = v.icon_stroke;
      layer.set_content(
          [icons = &icons_, name = v.icon, color, stroke = v.icon_stroke](Painter& painter, Vec2 size) {
            icons->draw(painter, name, {0, 0, size.x, size.y}, color, stroke);
          });
    }
  }
  if (node.travel != v.travel) {
    node.travel = v.travel;
    if (Animator* a = spinner_ ? spinner_ : animator_) {
      if (v.travel && !kit_reduced_motion()) {
        const auto travel = *v.travel;
        const float x = p.frame.x;
        if (travel.alternate) {
          a->repeat(layer, Property::x, {{0, x}, {.5f, x + travel.distance}, {1, x}},
                    Tween{travel.duration * 2, curves::ease_in_out, travel.delay});
        } else {
          a->repeat(layer, Property::x, {{0, x}, {1, x + travel.distance}},
                    Tween{travel.duration, curves::linear, travel.delay});
          a->repeat(layer, Property::opacity, {{0, 0}, {.15f, 1}, {.85f, 1}, {1, 0}},
                    Tween{travel.duration, curves::linear, travel.delay});
        }
      } else {
        a->stop(layer, Property::x);
      }
    }
  }
  if (node.spin != v.spin) {
    node.spin = v.spin;
    Animator* turner = spinner_ ? spinner_ : animator_;
    if (turner && v.spin > 0 && !kit_reduced_motion()) {
      turner->repeat(layer, Property::rotate_z, {{0, 0}, {1, 360}},
                     Tween{Millis(static_cast<long>(v.spin * 1000)), curves::linear});
    } else if (turner) {
      turner->stop(layer, Property::rotate_z);
    }
  }

  if (node.pulse != v.pulse) {
    node.pulse = v.pulse;
    Animator* turner = spinner_ ? spinner_ : animator_;
    if (turner && v.pulse > 0 && !kit_reduced_motion()) {
      const Tween timing{Millis(static_cast<long>(v.pulse * 1000)), curves::ease_out,
                         Millis(static_cast<long>(v.pulse_delay * 1000))};
      turner->repeat(layer, Property::scale, {{0, 0.62f}, {1, 1.3f}}, timing);
      turner->repeat(layer, Property::opacity, {{0, 0.9f}, {0.7f, 0.35f}, {1, 0}}, timing);
    } else if (turner) {
      turner->stop(layer, Property::scale);
      turner->stop(layer, Property::opacity);
    }
  }

  if (node.wave != v.wave) {
    node.wave = v.wave;
    if (Animator* animator = spinner_ ? spinner_ : animator_;
        animator && v.wave > 0 && !kit_reduced_motion()) {
      animator->repeat(layer, Property::opacity, {{0, .18f}, {.4f, 1}, {1, .18f}},
                       Tween{Millis(static_cast<long>(v.wave * 1000)), curves::ease_in_out,
                             Millis(static_cast<long>(v.wave_delay * 1000))});
    } else if (animator) {
      animator->stop(layer, Property::opacity);
    }
  }

  if (node.breathe != v.breathe) {
    node.breathe = v.breathe;
    Animator* turner = spinner_ ? spinner_ : animator_;
    if (turner && v.breathe > 0 && !kit_reduced_motion()) {
      turner->repeat(layer, Property::scale, {{0, 1}, {0.25f, 1.04f}, {0.5f, 1}, {0.75f, 0.96f}, {1, 1}},
                     Tween{Millis(static_cast<long>(v.breathe * 1000)), curves::linear});
    } else if (turner) {
      turner->stop(layer, Property::scale);
    }
  }

  if (node.kind == Kind::image) {
    const Size box{static_cast<int>(std::lround(p.frame.width * density_)),
                   static_cast<int>(std::lround(p.frame.height * density_))};
    if (node.image != v.image || node.image_box.width != box.width || node.image_box.height != box.height) {
      node.image = v.image;
      node.image_fit = v.image_fit;
      node.image_box = box;
      node.image_pending = true;
    }
  }

  std::unordered_map<std::string, Node> old;
  for (Node& child : node.children) {
    const std::string key = child.key;
    if (!old.try_emplace(key, std::move(child)).second) child.layer->remove();
  }
  std::vector<Node> next;
  std::vector<Layer*> order;
  next.reserve(v.children.size());
  for (size_t i = 0; i < v.children.size(); ++i) {
    const View& cv = v.children[i];
    const std::string key = key_of(cv, i);
    const auto found = old.find(key);
    bool child_fresh = true;
    Node child;
    if (found != old.end() && found->second.kind == kind_of(cv)) {
      child = std::move(found->second);
      old.erase(found);
      child_fresh = false;
    } else {
      child = make(layer, cv);
    }
    child.key = key;
    mount(child, cv, p.children[i], child_fresh || fresh, at);
    order.push_back(child.layer);
    next.push_back(std::move(child));
  }
  for (auto& [key, gone] : old) gone.layer->remove();
  layer.order_children(order);
  node.children = std::move(next);
}

void Tree::update() {
  if (!root_) return;
  std::vector<Node*> stack{root_.get()};
  while (!stack.empty()) {
    Node* n = stack.back();
    stack.pop_back();
    if (n->image_pending) {
      const ImageRequest request{n->image, n->image_box, n->image_fit};
      if (auto texture = images_.get(request)) {
        if (n->image_fit == Fit::contain) {
          // The whole picture, its own shape, centred in the box.
          const Rect box = n->layer->frame();
          const float w = static_cast<float>(texture->size().width);
          const float h = static_cast<float>(texture->size().height);
          const float s = std::min(box.width / w, box.height / h);
          Layer* inner = n->layer->find("contained");
          if (!inner) inner = &n->layer->add("contained");
          inner->set_frame({(box.width - w * s) / 2, (box.height - h * s) / 2, w * s, h * s})
              .set_image(texture);
        } else {
          n->layer->set_image(texture);
        }
        n->image_pending = false;
      } else if (images_.failed(request)) {
        n->image_pending = false;
      }
    }
    for (Node& c : n->children) stack.push_back(&c);
  }
}

bool Tree::complete() const {
  if (!root_) return true;
  std::vector<const Node*> stack{root_.get()};
  while (!stack.empty()) {
    const Node* n = stack.back();
    stack.pop_back();
    if (n->image_pending) return false;
    for (const Node& c : n->children) stack.push_back(&c);
  }
  return true;
}

Layer* Tree::find(std::string_view id) const { return root_ ? root_->layer->find(id) : nullptr; }

}  // namespace nexiq
