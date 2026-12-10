#include "ui/compositor.h"

#include <algorithm>
#include <cmath>
#include <numbers>

namespace nexiq {
namespace {

constexpr float perspective_distance = 1000;

float radians(float degrees) { return degrees * std::numbers::pi_v<float> / 180; }

Mat4 centre_of(const Layer& layer, const Mat4& origin) {
  const Rect f = layer.frame();
  Mat4 m = origin * Mat4::translate(f.x + f.width / 2, f.y + f.height / 2);
  const float rx = layer.get(Property::rotate_x);
  const float ry = layer.get(Property::rotate_y);
  const float rz = layer.get(Property::rotate_z);
  if (rx != 0 || ry != 0) {
    m = m * Mat4::perspective(perspective_distance) * Mat4::rotate_x(radians(rx)) *
        Mat4::rotate_y(radians(ry));
  }
  if (rz != 0) m = m * Mat4::rotate_z(radians(rz));
  if (layer.scale() != 1) m = m * Mat4::scale(layer.scale(), layer.scale());
  return m;
}

int pixels_for(float units, float scale) { return std::max(1, static_cast<int>(std::ceil(units * scale))); }

}  // namespace

CompositeStats Compositor::draw(Layer& root, Size pixels, GLuint framebuffer) {
  stats_ = {};
  const float scale = static_cast<float>(pixels.height) / design_height;
  redraw_caches(root, scale);

  begin(framebuffer, pixels, {static_cast<float>(pixels.width) / scale, design_height});
  glClearColor(0, 0, 0, 1);
  glClear(GL_COLOR_BUFFER_BIT);
  composite(root, Mat4{}, 1);
  root.frame_pending_ = false;
  return stats_;
}

void Compositor::redraw_caches(Layer& layer, float scale) {
  for (const auto& child : layer.children_) redraw_caches(*child, scale);
  if (!layer.cached()) {
    layer.cache_.reset();
    return;
  }
  const float s = scale * layer.raster_scale_;
  const Size pixels{pixels_for(layer.get(Property::width), s), pixels_for(layer.get(Property::height), s)};
  const bool same_size = layer.cache_ && layer.cache_->size().width == pixels.width &&
                         layer.cache_->size().height == pixels.height;
  if (layer.cache_dirty_ || !same_size) redraw(layer, pixels);
}

void Compositor::redraw(Layer& layer, Size pixels) {
  if (!layer.cache_) layer.cache_ = std::make_unique<Target>();
  layer.cache_->begin(pixels);
  const Vec2 size{layer.get(Property::width), layer.get(Property::height)};
  const GLuint outer_framebuffer = framebuffer_;
  const Size outer_pixels = pixels_;
  const Vec2 outer_units = units_;
  begin(layer.cache_->framebuffer(), pixels, size);
  if (layer.content_) layer.content_(painter_, size);
  if (layer.clips_) {
    for (const auto& child : layer.children_) composite(*child, Mat4{}, 1);
  }
  layer.cache_dirty_ = false;
  ++stats_.redrawn;
  framebuffer_ = outer_framebuffer;
  pixels_ = outer_pixels;
  units_ = outer_units;
}

void Compositor::begin(GLuint framebuffer, Size pixels, Vec2 units) {
  framebuffer_ = framebuffer;
  pixels_ = pixels;
  units_ = units;
  glBindFramebuffer(GL_FRAMEBUFFER, framebuffer);
  painter_.begin(pixels, units);
}

// Copies what is already drawn behind the layer (with a margin, so the blur
// has something to pull in at its edges), blurs it at a quarter of the size,
// and draws it back inside the layer's shape.
void Compositor::backdrop(const Layer& layer, const Mat4& centre, Vec2 size, float alpha) {
  const Mat4 clip = painter_.projection() * centre;
  float x0 = 1e9f, y0 = 1e9f, x1 = -1e9f, y1 = -1e9f;
  for (const Vec2 corner : {Vec2{-size.x / 2, -size.y / 2}, Vec2{size.x / 2, -size.y / 2},
                            Vec2{-size.x / 2, size.y / 2}, Vec2{size.x / 2, size.y / 2}}) {
    const Vec2 ndc = clip.apply(corner);
    const float px = (ndc.x + 1) / 2 * static_cast<float>(pixels_.width);
    const float py = (ndc.y + 1) / 2 * static_cast<float>(pixels_.height);
    x0 = std::min(x0, px), x1 = std::max(x1, px), y0 = std::min(y0, py), y1 = std::max(y1, py);
  }
  const float per_unit = static_cast<float>(pixels_.width) / units_.x;
  const float margin = layer.backdrop_blur() * per_unit;
  const int rx = std::max(0, static_cast<int>(std::floor(x0 - margin)));
  const int ry = std::max(0, static_cast<int>(std::floor(y0 - margin)));
  const int rw = std::min(pixels_.width, static_cast<int>(std::ceil(x1 + margin))) - rx;
  const int rh = std::min(pixels_.height, static_cast<int>(std::ceil(y1 + margin))) - ry;
  if (rw < 4 || rh < 4 || x1 <= x0 || y1 <= y0) return;

  // RGB: a panel's framebuffer has no alpha, and GLES copies only into fewer channels.
  if (!copy_ || copy_->size().width < rw || copy_->size().height < rh) {
    copy_ = std::make_unique<Texture>(Size{std::max(rw, pixels_.width), std::max(rh, pixels_.height)},
                                      Texture::storage::none);
    glBindTexture(GL_TEXTURE_2D, copy_->id());
    glTexImage2D(GL_TEXTURE_2D, 0, GL_RGB, copy_->size().width, copy_->size().height, 0, GL_RGB,
                 GL_UNSIGNED_BYTE, nullptr);
  }
  glBindTexture(GL_TEXTURE_2D, copy_->id());
  glCopyTexSubImage2D(GL_TEXTURE_2D, 0, 0, 0, rx, ry, rw, rh);

  const Size small{std::max(1, rw / 4), std::max(1, rh / 4)};
  const float fx = static_cast<float>(rw) / static_cast<float>(copy_->size().width);
  const float fy = static_cast<float>(rh) / static_cast<float>(copy_->size().height);
  small_a_.begin(small);
  painter_.begin(small, {1, 1});
  painter_.image(Mat4::translate(0.5f, 0.5f), {1, 1}, 0, copy_->id(), 1, Painter::rows::bottom_first,
                 {0, 0, fx, fy}, 1);
  const float spread = std::max(1.0f, layer.backdrop_blur() * per_unit / 4 / 4);
  for (int pass = 0; pass < 2; ++pass) {
    small_b_.begin(small);
    painter_.blur_pass(small_a_.texture(), small, {1, 0}, spread);
    small_a_.begin(small);
    painter_.blur_pass(small_b_.texture(), small, {0, 1}, spread);
  }
  begin(framebuffer_, pixels_, units_);

  const Rect uv{(x0 - static_cast<float>(rx)) / static_cast<float>(rw),
                (y0 - static_cast<float>(ry)) / static_cast<float>(rh), (x1 - x0) / static_cast<float>(rw),
                (y1 - y0) / static_cast<float>(rh)};
  painter_.image(centre, size, layer.radius(), small_a_.texture(), alpha, Painter::rows::bottom_first, uv,
                 layer.backdrop_saturation());
  ++stats_.blurred;
}

void Compositor::composite(Layer& layer, const Mat4& origin, float opacity) {
  const float alpha = opacity * layer.opacity();
  if (alpha <= 0) return;
  ++stats_.composited;
  const Vec2 size{layer.get(Property::width), layer.get(Property::height)};
  const Mat4 centre = centre_of(layer, origin);
  const float radius = layer.radius();

  const bool flat_glass =
      !live_backdrop_ && layer.backdrop_blur() > 0 && !layer.has_gradient() && !layer.image_ && !layer.cache_;
  if (const Shadow s = layer.shadow(); s.opacity > 0 && !flat_glass) {
    const Color tint = s.light ? Color::white(s.opacity * alpha) : Color::black(s.opacity * alpha);
    painter_.shadow(centre * Mat4::translate(0, s.y), size, radius, tint, s.blur);
  }
  if (flat_glass) {
    // A matte panel retains contrast over media in one pass on small GPUs.
    Color fill = layer.fill();
    fill.a *= alpha;
    const float backing = 0.55f * alpha * (1 - fill.a);
    const float combined = fill.a + backing;
    const float tint = fill.a / combined;
    const Color border = layer.border_color_;
    painter_.panel(centre, size, radius, {fill.r * tint, fill.g * tint, fill.b * tint, combined},
                   layer.get(Property::border_width),
                   {border.r, border.g, border.b, layer.get(Property::border_alpha) * alpha});
  } else if (layer.backdrop_blur() > 0) {
    if (live_backdrop_) {
      backdrop(layer, centre, size, alpha);
    } else {
      // A dark translucent backing keeps labels readable over bright media
      // without copying the current framebuffer on every animation frame.
      painter_.fill(centre, size, radius, Color::black(0.55f * alpha));
    }
  }
  if (layer.has_gradient()) {
    Color from = layer.fill();
    Color to = layer.fill_to();
    from.a *= alpha;
    to.a *= alpha;
    if (from.a > 0 || to.a > 0) painter_.fill(centre, size, radius, from, to, layer.gradient_angle());
  } else if (Color fill = layer.fill(); !flat_glass && !layer.flow_stroke_ && fill.a > 0) {
    fill.a *= alpha;
    painter_.fill(centre, size, radius, fill);
  }
  if (layer.flow_stroke_) {
    Color ink = layer.fill();
    ink.a *= alpha;
    painter_.flow_stroke(centre, size, *layer.flow_stroke_, layer.get(Property::stroke_phase), ink);
  }
  if (layer.image_) {
    painter_.image(centre, size, radius, layer.image_->id(), alpha,
                   layer.image_->bottom_first() ? Painter::rows::bottom_first : Painter::rows::top_first,
                   layer.image_crop_, 1);
  }
  if (layer.cache_) painter_.image(centre, size, radius, layer.cache_->texture(), alpha);
  if (const float width = layer.get(Property::border_width);
      !flat_glass && width > 0 && layer.get(Property::border_alpha) > 0) {
    const Color tint = layer.border_color_;
    painter_.border(centre, size, radius, width,
                    {tint.r, tint.g, tint.b, tint.a * layer.get(Property::border_alpha) * alpha});
  }
  if (layer.clips_) return;

  const Mat4 children_origin = centre * Mat4::translate(-size.x / 2, -size.y / 2);
  for (const auto& child : layer.children_) composite(*child, children_origin, alpha);
}

}  // namespace nexiq
