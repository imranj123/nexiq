#include "ui/layer.h"

#include <algorithm>

namespace nexiq {

thread_local LayerAnimations* Layer::capturing_ = nullptr;

Layer::Layer(std::string name) : name_(std::move(name)) {
  values_[static_cast<size_t>(Property::opacity)] = 1;
  values_[static_cast<size_t>(Property::scale)] = 1;
}

Layer::~Layer() {
  if (animations_) animations_->forget(*this);
}

Layer& Layer::add(std::string name) { return add(std::make_unique<Layer>(std::move(name))); }

Layer& Layer::add(std::unique_ptr<Layer> child) {
  child->parent_ = this;
  children_.push_back(std::move(child));
  changed(clips_);
  return *children_.back();
}

std::unique_ptr<Layer> Layer::remove() {
  if (!parent_) return nullptr;
  Layer* parent = parent_;
  auto& siblings = parent->children_;
  const auto it = std::ranges::find_if(siblings, [this](const auto& c) { return c.get() == this; });
  std::unique_ptr<Layer> self = std::move(*it);
  siblings.erase(it);
  parent_ = nullptr;
  parent->changed(parent->clips_);
  frame_pending_ = true;
  return self;
}

void Layer::raise() {
  if (!parent_) return;
  auto& siblings = parent_->children_;
  const auto it = std::ranges::find_if(siblings, [this](const auto& c) { return c.get() == this; });
  std::rotate(it, it + 1, siblings.end());
  parent_->changed(parent_->clips_);
}

void Layer::order_children(const std::vector<Layer*>& order) {
  bool same = order.size() == children_.size();
  for (size_t i = 0; same && i < order.size(); ++i) same = children_[i].get() == order[i];
  if (same) return;
  std::ranges::stable_sort(children_, {},
                           [&](const auto& c) { return std::ranges::find(order, c.get()) - order.begin(); });
  changed(clips_);
}

Layer* Layer::find(std::string_view name) {
  if (name_ == name) return this;
  for (const auto& child : children_) {
    if (Layer* found = child->find(name)) return found;
  }
  return nullptr;
}

Layer& Layer::set(Property property, float value) {
  if (capturing_ && capturing_->capture(*this, property, value)) return *this;
  float& slot = values_[static_cast<size_t>(property)];
  if (slot == value) return *this;
  slot = value;
  changed(cached() && (property == Property::width || property == Property::height));
  return *this;
}

Layer& Layer::set_flow_stroke(std::optional<FlowStroke> stroke) {
  if (stroke == flow_stroke_) return *this;
  flow_stroke_ = stroke;
  changed(false);
  return *this;
}

Rect Layer::frame() const {
  return {get(Property::x), get(Property::y), get(Property::width), get(Property::height)};
}

Layer& Layer::set_frame(Rect frame) {
  set_position({frame.x, frame.y});
  return set_size({frame.width, frame.height});
}

Layer& Layer::set_position(Vec2 position) {
  set(Property::x, position.x);
  return set(Property::y, position.y);
}

Layer& Layer::set_size(Vec2 size) {
  set(Property::width, size.x);
  return set(Property::height, size.y);
}

Layer& Layer::set_tilt(float x_degrees, float y_degrees) {
  set(Property::rotate_x, x_degrees);
  return set(Property::rotate_y, y_degrees);
}

Color Layer::fill() const {
  return {get(Property::fill_r), get(Property::fill_g), get(Property::fill_b), get(Property::fill_a)};
}

Layer& Layer::set_fill(Color fill) {
  set(Property::fill_r, fill.r);
  set(Property::fill_g, fill.g);
  set(Property::fill_b, fill.b);
  return set(Property::fill_a, fill.a);
}

Shadow Layer::shadow() const {
  return {get(Property::shadow_opacity), get(Property::shadow_blur), get(Property::shadow_y), light_shadow_};
}

Layer& Layer::set_shadow(Shadow shadow) {
  if (light_shadow_ != shadow.light) {
    light_shadow_ = shadow.light;
    changed(false);
  }
  set(Property::shadow_opacity, shadow.opacity);
  set(Property::shadow_blur, shadow.blur);
  return set(Property::shadow_y, shadow.y);
}

Layer& Layer::set_image(std::shared_ptr<const Texture> image) {
  if (image_ == image) return *this;
  image_ = std::move(image);
  changed(false);
  return *this;
}

Layer& Layer::set_border(float width, float alpha, Color color) {
  if (color.r != border_color_.r || color.g != border_color_.g || color.b != border_color_.b) {
    border_color_ = color;
    changed(false);
  }
  set(Property::border_width, width);
  return set(Property::border_alpha, alpha);
}

Layer& Layer::set_gradient(Color to, float degrees) {
  set(Property::fill_to_r, to.r);
  set(Property::fill_to_g, to.g);
  set(Property::fill_to_b, to.b);
  set(Property::fill_to_a, to.a);
  if (!gradient_ || gradient_angle_ != degrees) {
    gradient_ = true;
    gradient_angle_ = degrees;
    changed(false);
  }
  return *this;
}

Layer& Layer::clear_gradient() {
  if (gradient_) {
    gradient_ = false;
    changed(false);
  }
  return *this;
}

Color Layer::fill_to() const {
  return {get(Property::fill_to_r), get(Property::fill_to_g), get(Property::fill_to_b),
          get(Property::fill_to_a)};
}

Layer& Layer::set_backdrop(float blur, float saturation) {
  if (backdrop_blur_ != blur || backdrop_saturation_ != saturation) {
    backdrop_blur_ = blur;
    backdrop_saturation_ = saturation;
    changed(false);
  }
  return *this;
}

Layer& Layer::set_image_crop(Rect crop) {
  if (crop.x == image_crop_.x && crop.y == image_crop_.y && crop.width == image_crop_.width &&
      crop.height == image_crop_.height) {
    return *this;
  }
  image_crop_ = crop;
  changed(false);
  return *this;
}

Layer& Layer::set_content(Paint paint) {
  content_ = std::move(paint);
  changed(true);
  return *this;
}

void Layer::invalidate() { changed(true); }

Layer& Layer::set_clips(bool clips) {
  if (clips_ == clips) return *this;
  clips_ = clips;
  changed(true);
  return *this;
}

Layer& Layer::set_raster_scale(float scale) {
  if (raster_scale_ == scale) return *this;
  raster_scale_ = scale;
  changed(true);
  return *this;
}

void Layer::changed(bool redraw) {
  if (redraw) cache_dirty_ = true;
  Layer* root = this;
  for (Layer* up = parent_; up; up = up->parent_) {
    if (up->clips_) up->cache_dirty_ = true;
    root = up;
  }
  root->frame_pending_ = true;
}

}  // namespace nexiq
