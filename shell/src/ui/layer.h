#pragma once

#include <array>
#include <cstdint>
#include <functional>
#include <memory>
#include <optional>
#include <string>
#include <string_view>
#include <vector>

#include "render/geometry.h"
#include "render/target.h"
#include "render/texture.h"

namespace nexiq {

class Painter;

// Every value a layer can animate. Rotations are in degrees.
enum class Property : uint8_t {
  x,
  y,
  width,
  height,
  opacity,
  scale,
  rotate_x,
  rotate_y,
  rotate_z,
  radius,
  fill_r,
  fill_g,
  fill_b,
  fill_a,
  shadow_opacity,
  shadow_blur,
  shadow_y,
  border_width,
  border_alpha,
  fill_to_r,
  fill_to_g,
  fill_to_b,
  fill_to_a,
  stroke_phase,
  count,
};

class Layer;

// Keeps layers' animations (the Animator). While it captures, a property set
// on any layer animates there instead of jumping.
class LayerAnimations {
 public:
  virtual bool capture(Layer& layer, Property property, float to) = 0;
  virtual void forget(Layer& layer) = 0;

 protected:
  ~LayerAnimations() = default;
};

struct Shadow {
  float opacity = 0;
  float blur = 0;
  float y = 0;
  bool light = false;  // a white glow instead of a shadow
};

// One rectangle of the interface, like a CALayer: a frame in its parent's
// coordinates (design pixels, 720 to the screen's height), a transform about
// its centre, a fill, a shadow, drawn content and children.
//
// Content is drawn once into the layer's cache and drawn again only after
// invalidate() or a resize. Moving, scaling, fading or tilting a layer only
// composites the cache again. A layer that clips draws its children into its
// cache too, so they are cut to its rounded corners and fade as one.
class Layer {
 public:
  using Paint = std::function<void(Painter&, Vec2 size)>;

  explicit Layer(std::string name = {});
  ~Layer();
  Layer(const Layer&) = delete;
  Layer& operator=(const Layer&) = delete;

  Layer& add(std::string name = {});
  Layer& add(std::unique_ptr<Layer> child);
  std::unique_ptr<Layer> remove();
  // Above its siblings.
  void raise();
  // Puts these children (all of them) in this order, bottom first.
  void order_children(const std::vector<Layer*>& order);
  Layer* parent() const { return parent_; }
  const std::vector<std::unique_ptr<Layer>>& children() const { return children_; }
  const std::string& name() const { return name_; }
  Layer* find(std::string_view name);

  float get(Property property) const { return values_[static_cast<size_t>(property)]; }
  Layer& set(Property property, float value);

  Rect frame() const;
  Layer& set_frame(Rect frame);
  Layer& set_position(Vec2 position);
  Layer& set_size(Vec2 size);
  float opacity() const { return get(Property::opacity); }
  Layer& set_opacity(float opacity) { return set(Property::opacity, opacity); }
  float scale() const { return get(Property::scale); }
  Layer& set_scale(float scale) { return set(Property::scale, scale); }
  Layer& set_tilt(float x_degrees, float y_degrees);
  float radius() const { return get(Property::radius); }
  Layer& set_radius(float radius) { return set(Property::radius, radius); }
  Color fill() const;
  Layer& set_fill(Color fill);
  Layer& set_flow_stroke(std::optional<FlowStroke> stroke);
  const std::optional<FlowStroke>& flow_stroke() const { return flow_stroke_; }
  Shadow shadow() const;
  Layer& set_shadow(Shadow shadow);
  // A light hairline inside the edge (glass): its width and how white it is.
  Layer& set_border(float width, float alpha, Color color = Color::white(1));
  // The fill as a linear gradient, from fill() to `to`, at a CSS angle.
  Layer& set_gradient(Color to, float degrees);
  Layer& clear_gradient();
  bool has_gradient() const { return gradient_; }
  Color fill_to() const;
  float gradient_angle() const { return gradient_angle_; }
  // Frosted glass: what is behind the layer, blurred this much (design
  // pixels) and more saturated, shows through its fill.
  Layer& set_backdrop(float blur, float saturation = 1.6f);
  float backdrop_blur() const { return backdrop_blur_; }
  float backdrop_saturation() const { return backdrop_saturation_; }

  // A picture shown under the content, filling the frame (Images decodes it to size).
  Layer& set_image(std::shared_ptr<const Texture> image);
  // The part of the picture shown (0 to 1 each way): a crop that covers the frame.
  Layer& set_image_crop(Rect crop);
  Rect image_crop() const { return image_crop_; }
  const std::shared_ptr<const Texture>& image() const { return image_; }

  // The words a layer shows, for previews and tests; drawing is the content's.
  const std::string& text() const { return text_; }
  void set_text(std::string text) { text_ = std::move(text); }

  Layer& set_content(Paint paint);
  void invalidate();
  bool clips() const { return clips_; }
  Layer& set_clips(bool clips);
  // Draws the cache this many times larger, so it stays sharp when scaled up
  // (a focused tile is drawn at its focused size and shown smaller).
  Layer& set_raster_scale(float scale);

  // Something changed since the last frame; asked of the root.
  bool needs_frame() const { return frame_pending_; }
  // Its drawn content waits to be painted again (not a move or a fade).
  bool content_dirty() const { return cache_dirty_; }

 private:
  friend class Compositor;
  friend class Animator;

  bool cached() const { return content_ || clips_; }
  void changed(bool redraw);

  std::string name_;
  Layer* parent_ = nullptr;
  std::vector<std::unique_ptr<Layer>> children_;
  std::array<float, static_cast<size_t>(Property::count)> values_{};
  Paint content_;
  std::optional<FlowStroke> flow_stroke_;
  std::shared_ptr<const Texture> image_;
  Rect image_crop_{0, 0, 1, 1};
  Color border_color_ = Color::white(1);
  std::string text_;
  bool gradient_ = false;
  bool light_shadow_ = false;
  float gradient_angle_ = 180;
  float backdrop_blur_ = 0;
  float backdrop_saturation_ = 1;
  bool clips_ = false;
  float raster_scale_ = 1;

  std::unique_ptr<Target> cache_;
  bool cache_dirty_ = false;
  bool frame_pending_ = true;

  LayerAnimations* animations_ = nullptr;
  static thread_local LayerAnimations* capturing_;
};

}  // namespace nexiq
