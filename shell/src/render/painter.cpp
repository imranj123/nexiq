#include "render/painter.h"

#include <algorithm>

namespace nexiq {
namespace {

constexpr const char* vertex = R"(
attribute vec2 a_corner;
uniform mat4 u_matrix;
uniform vec4 u_bounds;
varying vec2 v_local;
void main() {
  v_local = u_bounds.xy + a_corner * u_bounds.zw;
  gl_Position = u_matrix * vec4(v_local, 0.0, 1.0);
}
)";

constexpr const char* box = R"(
uniform HIGHP vec2 u_half;
uniform HIGHP float u_radius;
uniform HIGHP float u_soft;
uniform HIGHP float u_border;
varying HIGHP vec2 v_local;

HIGHP float distance_to_edge() {
  HIGHP vec2 q = abs(v_local) - u_half + u_radius;
  return length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - u_radius;
}

// The shape, or with a border width only the band that wide inside its edge.
float coverage() {
  HIGHP float d = distance_to_edge();
  float inside = 1.0 - smoothstep(-u_soft, u_soft, d);
  if (u_border <= 0.0) return inside;
  return inside - (1.0 - smoothstep(-u_soft, u_soft, d + u_border));
}
)";

constexpr const char* fill_body = R"(
uniform vec4 u_color;
uniform vec4 u_color2;
uniform HIGHP vec2 u_direction;
void main() {
  // Across the shape along the direction, from 0 to 1 (a CSS linear gradient).
  HIGHP float reach = abs(u_direction.x) * u_half.x + abs(u_direction.y) * u_half.y;
  float t = clamp(0.5 + dot(v_local, u_direction) / (2.0 * max(reach, 0.001)), 0.0, 1.0);
  gl_FragColor = mix(u_color, u_color2, t) * coverage();
}
)";

constexpr const char* panel_body = R"(
uniform vec4 u_color;
uniform vec4 u_color2;
void main() {
  HIGHP float d = distance_to_edge();
  float outside = smoothstep(-u_soft, u_soft, d);
  float border = smoothstep(-u_soft, u_soft, d + u_border) - outside;
  vec4 fill = u_color * (1.0 - outside);
  vec4 ink = u_color2 * border;
  gl_FragColor = ink + fill * (1.0 - ink.a);
}
)";

constexpr const char* rectangular_image_body = R"(
uniform sampler2D u_texture;
uniform float u_opacity;
uniform HIGHP vec2 u_uv_scale;
uniform HIGHP vec4 u_uv;
void main() {
  HIGHP vec2 edge = abs(v_local) - u_half;
  float inside = 1.0 - smoothstep(-u_soft, u_soft, max(edge.x, edge.y));
  HIGHP vec2 uv = 0.5 + v_local * u_uv_scale;
  gl_FragColor = texture2D(u_texture, u_uv.xy + uv * u_uv.zw) * (u_opacity * inside);
}
)";

constexpr const char* image_body = R"(
uniform sampler2D u_texture;
uniform float u_opacity;
uniform float u_flip;
uniform HIGHP vec4 u_uv;
uniform float u_saturation;
void main() {
  HIGHP vec2 uv = vec2(0.5 + v_local.x / (2.0 * u_half.x), 0.5 - u_flip * v_local.y / (2.0 * u_half.y));
  vec4 c = texture2D(u_texture, u_uv.xy + uv * u_uv.zw);
  float luma = dot(c.rgb, vec3(0.2126, 0.7152, 0.0722));
  c.rgb = clamp(mix(vec3(luma), c.rgb, u_saturation), 0.0, c.a);
  gl_FragColor = c * (u_opacity * coverage());
}
)";

constexpr const char* glyph_vertex = R"(
attribute vec2 a_position;
attribute vec2 a_uv;
uniform mat4 u_matrix;
varying vec2 v_uv;
void main() {
  v_uv = a_uv;
  gl_Position = u_matrix * vec4(a_position, 0.0, 1.0);
}
)";

constexpr const char* glyph_fragment = R"(
uniform sampler2D u_atlas;
uniform vec4 u_color;
varying HIGHP vec2 v_uv;
void main() { gl_FragColor = u_color * texture2D(u_atlas, v_uv).a; }
)";

constexpr const char* arc_fragment = R"(
uniform HIGHP float u_radius;
uniform HIGHP float u_thickness;
uniform HIGHP float u_start;
uniform HIGHP float u_sweep;
uniform HIGHP float u_soft;
uniform vec4 u_color;
varying HIGHP vec2 v_local;

HIGHP vec2 at(HIGHP float turns) {
  HIGHP float a = turns * 6.2831853;
  return vec2(cos(a), sin(a)) * u_radius;
}

void main() {
  HIGHP float turns = fract(atan(v_local.y, v_local.x) / 6.2831853 - u_start + 1.0);
  HIGHP float d;
  if (turns <= u_sweep) {
    d = abs(length(v_local) - u_radius);
  } else {
    d = min(length(v_local - at(u_start)), length(v_local - at(u_start + u_sweep)));
  }
  HIGHP float edge = d - u_thickness * 0.5;
  gl_FragColor = u_color * (1.0 - smoothstep(-u_soft, u_soft, edge));
}
)";

constexpr const char* flow_vertex = R"(
attribute vec2 a_strip;
uniform mat4 u_matrix;
uniform vec4 u_shape;
uniform vec2 u_motion;
uniform float u_soft;
varying highp float v_edge;
varying highp float v_half;
varying float v_tip;
void main() {
  float t = a_strip.x;
  float theta = 6.2831853 * (u_shape.z * t - u_motion.x + u_motion.y);
  float second = 6.2831853 * (2.15 * t - u_motion.x * 0.72 + u_motion.y * 1.4);
  float y = u_shape.y * (sin(theta) + 0.22 * sin(second));
  float slope = u_shape.y * 6.2831853 / u_shape.x *
                (u_shape.z * cos(theta) + 0.473 * cos(second));
  vec2 normal = normalize(vec2(-slope, 1.0));
  float taper = 0.72 + 0.28 * sin(3.1415927 * t);
  v_half = u_shape.w * 0.5 * taper;
  v_edge = a_strip.y * (v_half + u_soft);
  v_tip = smoothstep(0.0, 0.008, t) * (1.0 - smoothstep(0.992, 1.0, t));
  vec2 point = vec2((t - 0.5) * u_shape.x, y) + normal * v_edge;
  gl_Position = u_matrix * vec4(point, 0.0, 1.0);
}
)";

constexpr const char* flow_fragment = R"(
uniform vec4 u_color;
uniform HIGHP float u_soft;
varying HIGHP float v_edge;
varying HIGHP float v_half;
varying float v_tip;
void main() {
  float coverage = 1.0 - smoothstep(v_half - u_soft, v_half + u_soft, abs(v_edge));
  gl_FragColor = u_color * (coverage * v_tip);
}
)";

constexpr const char* pass_vertex = R"(
attribute vec2 a_corner;
varying vec2 v_uv;
void main() {
  v_uv = a_corner;
  gl_Position = vec4(a_corner * 2.0 - 1.0, 0.0, 1.0);
}
)";

// One direction of a 9-tap Gaussian, in five fetches between texels.
constexpr const char* blur_fragment = R"(
uniform sampler2D u_texture;
uniform HIGHP vec2 u_step;
varying HIGHP vec2 v_uv;
void main() {
  vec4 c = texture2D(u_texture, v_uv) * 0.2270270270;
  c += texture2D(u_texture, v_uv + u_step * 1.3846153846) * 0.3162162162;
  c += texture2D(u_texture, v_uv - u_step * 1.3846153846) * 0.3162162162;
  c += texture2D(u_texture, v_uv + u_step * 3.2307692308) * 0.0702702703;
  c += texture2D(u_texture, v_uv - u_step * 3.2307692308) * 0.0702702703;
  gl_FragColor = c;
}
)";

std::string fragment(const char* body) { return std::string(box) + body; }

void premultiplied(GLint location, Color c) { glUniform4f(location, c.r * c.a, c.g * c.a, c.b * c.a, c.a); }

}  // namespace

struct Painter::Flow {
  static constexpr int samples = 192;
  Program program{flow_vertex, flow_fragment};
  GLint strip = program.attribute("a_strip");
  GLint matrix = program.uniform("u_matrix");
  GLint shape = program.uniform("u_shape");
  GLint motion = program.uniform("u_motion");
  GLint soft = program.uniform("u_soft");
  GLint color = program.uniform("u_color");
  GLuint buffer = 0;

  Flow() {
    std::array<float, (samples + 1) * 4> vertices{};
    for (int i = 0; i <= samples; ++i) {
      const auto at = static_cast<size_t>(i * 4);
      vertices[at] = vertices[at + 2] = static_cast<float>(i) / samples;
      vertices[at + 1] = -1;
      vertices[at + 3] = 1;
    }
    glGenBuffers(1, &buffer);
    glBindBuffer(GL_ARRAY_BUFFER, buffer);
    glBufferData(GL_ARRAY_BUFFER, sizeof vertices, vertices.data(), GL_STATIC_DRAW);
  }
  ~Flow() { glDeleteBuffers(1, &buffer); }
};

void Painter::flow_stroke(const Mat4& centre, Vec2 size, const FlowStroke& stroke, float phase, Color color) {
  if (size.x <= 0 || size.y <= 0 || stroke.width <= 0 || color.a <= 0) return;
  if (!flow_) flow_ = std::make_unique<Flow>();
  const auto& flow = *flow_;
  const Mat4 clip = projection_ * centre;
  const float soft = .7f / pixels_per_unit(clip);
  const float amplitude =
      std::clamp(stroke.amplitude, 0.f, std::max(0.f, (size.y / 2 - stroke.width - soft) / 1.22f));
  glUseProgram(flow.program.id());
  glUniformMatrix4fv(flow.matrix, 1, GL_FALSE, clip.m.data());
  glUniform4f(flow.shape, size.x, amplitude, stroke.cycles, stroke.width);
  glUniform2f(flow.motion, phase, stroke.offset);
  glUniform1f(flow.soft, soft);
  premultiplied(flow.color, color);
  glBindBuffer(GL_ARRAY_BUFFER, flow.buffer);
  glEnableVertexAttribArray(static_cast<GLuint>(flow.strip));
  glVertexAttribPointer(static_cast<GLuint>(flow.strip), 2, GL_FLOAT, GL_FALSE, 0, nullptr);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, (Flow::samples + 1) * 2);
}

Painter::Shape::Shape(const char* body)
    : program(vertex, fragment(body)),
      corner(program.attribute("a_corner")),
      matrix(program.uniform("u_matrix")),
      bounds(program.uniform("u_bounds")),
      half(program.uniform("u_half")),
      radius(program.uniform("u_radius")),
      soft(program.uniform("u_soft")),
      color(program.uniform("u_color")),
      texture(program.uniform("u_texture")),
      opacity(program.uniform("u_opacity")),
      flip(program.uniform("u_flip")),
      border(program.uniform("u_border")),
      color2(program.uniform("u_color2")),
      direction(program.uniform("u_direction")),
      uv(program.uniform("u_uv")),
      saturation(program.uniform("u_saturation")) {}

Painter::Painter()
    : fill_(fill_body),
      panel_(panel_body),
      image_(image_body),
      rectangular_image_(rectangular_image_body),
      rectangular_image_scale_(rectangular_image_.program.uniform("u_uv_scale")),
      glyph_program_(glyph_vertex, glyph_fragment),
      glyph_position_(glyph_program_.attribute("a_position")),
      glyph_uv_(glyph_program_.attribute("a_uv")),
      glyph_matrix_(glyph_program_.uniform("u_matrix")),
      glyph_color_(glyph_program_.uniform("u_color")),
      glyph_atlas_(glyph_program_.uniform("u_atlas")),
      arc_program_(vertex, arc_fragment),
      arc_corner_(arc_program_.attribute("a_corner")),
      arc_matrix_(arc_program_.uniform("u_matrix")),
      arc_bounds_(arc_program_.uniform("u_bounds")),
      arc_radius_(arc_program_.uniform("u_radius")),
      arc_thickness_(arc_program_.uniform("u_thickness")),
      arc_start_(arc_program_.uniform("u_start")),
      arc_sweep_(arc_program_.uniform("u_sweep")),
      arc_soft_(arc_program_.uniform("u_soft")),
      arc_color_(arc_program_.uniform("u_color")),
      blur_program_(pass_vertex, blur_fragment),
      blur_corner_(blur_program_.attribute("a_corner")),
      blur_texture_(blur_program_.uniform("u_texture")),
      blur_step_(blur_program_.uniform("u_step")) {
  glGenBuffers(1, &glyph_buffer_);
  constexpr GLfloat corners[] = {0, 0, 1, 0, 0, 1, 1, 1};
  glGenBuffers(1, &quad_);
  glBindBuffer(GL_ARRAY_BUFFER, quad_);
  glBufferData(GL_ARRAY_BUFFER, sizeof corners, corners, GL_STATIC_DRAW);
}

Painter::~Painter() {
  glDeleteBuffers(1, &quad_);
  glDeleteBuffers(1, &glyph_buffer_);
}

void Painter::begin(Size pixels, Vec2 units) {
  pixels_ = pixels;
  units_ = units;
  projection_ = Mat4::ortho(units.x, units.y);
  glViewport(0, 0, pixels.width, pixels.height);
  glEnable(GL_BLEND);
  glBlendFunc(GL_ONE, GL_ONE_MINUS_SRC_ALPHA);
}

float Painter::pixels_per_unit(const Mat4& clip) const {
  const float x = clip.at(0, 0) * static_cast<float>(pixels_.width) / 2;
  const float y = clip.at(1, 0) * static_cast<float>(pixels_.height) / 2;
  return std::max(std::sqrt(x * x + y * y), 1e-3f);
}

void Painter::draw(const Shape& shape, const Mat4& centre, Vec2 size, float radius, float soft,
                   float margin) {
  const Mat4 clip = projection_ * centre;
  const float aa = 0.5f / pixels_per_unit(clip);
  soft = std::max(soft, aa);
  margin += aa * 2;
  const float half_x = size.x / 2;
  const float half_y = size.y / 2;

  glUseProgram(shape.program.id());
  glUniformMatrix4fv(shape.matrix, 1, GL_FALSE, clip.m.data());
  glUniform4f(shape.bounds, -half_x - margin, -half_y - margin, size.x + 2 * margin, size.y + 2 * margin);
  glUniform2f(shape.half, half_x, half_y);
  glUniform1f(shape.radius, std::clamp(radius, 0.0f, std::min(half_x, half_y)));
  glUniform1f(shape.soft, soft);
  glBindBuffer(GL_ARRAY_BUFFER, quad_);
  glEnableVertexAttribArray(static_cast<GLuint>(shape.corner));
  glVertexAttribPointer(static_cast<GLuint>(shape.corner), 2, GL_FLOAT, GL_FALSE, 0, nullptr);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);
}

void Painter::fill(const Mat4& centre, Vec2 size, float radius, Color color) {
  fill(centre, size, radius, color, color, 0);
}

void Painter::fill(const Mat4& centre, Vec2 size, float radius, Color from, Color to, float degrees) {
  glUseProgram(fill_.program.id());
  premultiplied(fill_.color, from);
  premultiplied(fill_.color2, to);
  // CSS angles: 0 points up, 90 right, 180 down.
  const float a = degrees * 3.14159265f / 180;
  glUniform2f(fill_.direction, std::sin(a), -std::cos(a));
  glUniform1f(fill_.border, 0);
  draw(fill_, centre, size, radius, 0, 0);
}

void Painter::border(const Mat4& centre, Vec2 size, float radius, float width, Color color) {
  glUseProgram(fill_.program.id());
  premultiplied(fill_.color, color);
  premultiplied(fill_.color2, color);
  glUniform1f(fill_.border, width);
  draw(fill_, centre, size, radius, 0, 0);
}

void Painter::panel(const Mat4& centre, Vec2 size, float radius, Color fill, float width, Color border) {
  glUseProgram(panel_.program.id());
  premultiplied(panel_.color, fill);
  premultiplied(panel_.color2, border);
  glUniform1f(panel_.border, width);
  draw(panel_, centre, size, radius, 0, 0);
}

void Painter::shadow(const Mat4& centre, Vec2 size, float radius, Color color, float blur) {
  glUseProgram(fill_.program.id());
  premultiplied(fill_.color, color);
  premultiplied(fill_.color2, color);
  glUniform1f(fill_.border, 0);
  draw(fill_, centre, size, radius + blur / 2, blur, blur);
}

void Painter::image(const Mat4& centre, Vec2 size, float radius, GLuint texture, float opacity, rows order) {
  image(centre, size, radius, texture, opacity, order, {0, 0, 1, 1}, 1);
}

void Painter::image(const Mat4& centre, Vec2 size, float radius, GLuint texture, float opacity, rows order,
                    Rect uv, float saturation) {
  if (size.x <= 0 || size.y <= 0) return;
  const float flip = order == rows::bottom_first ? 1.0f : -1.0f;
  const bool rectangular = radius == 0 && saturation == 1;
  const Shape& shape = rectangular ? rectangular_image_ : image_;
  glUseProgram(shape.program.id());
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, texture);
  glUniform1i(shape.texture, 0);
  glUniform1f(shape.opacity, opacity);
  glUniform4f(shape.uv, uv.x, uv.y, uv.width, uv.height);
  if (rectangular) {
    glUniform2f(rectangular_image_scale_, 1 / size.x, -flip / size.y);
  } else {
    glUniform1f(shape.flip, flip);
    glUniform1f(shape.saturation, saturation);
  }
  draw(shape, centre, size, radius, 0, 0);
}

void Painter::glyphs(const std::vector<float>& vertices, GLuint atlas, Color color) {
  if (vertices.empty()) return;
  glUseProgram(glyph_program_.id());
  glUniformMatrix4fv(glyph_matrix_, 1, GL_FALSE, projection_.m.data());
  premultiplied(glyph_color_, color);
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, atlas);
  glUniform1i(glyph_atlas_, 0);
  glBindBuffer(GL_ARRAY_BUFFER, glyph_buffer_);
  glBufferData(GL_ARRAY_BUFFER, static_cast<GLsizeiptr>(vertices.size() * sizeof(float)), vertices.data(),
               GL_STREAM_DRAW);
  const auto stride = static_cast<GLsizei>(4 * sizeof(float));
  glEnableVertexAttribArray(static_cast<GLuint>(glyph_position_));
  glVertexAttribPointer(static_cast<GLuint>(glyph_position_), 2, GL_FLOAT, GL_FALSE, stride, nullptr);
  glEnableVertexAttribArray(static_cast<GLuint>(glyph_uv_));
  glVertexAttribPointer(static_cast<GLuint>(glyph_uv_), 2, GL_FLOAT, GL_FALSE, stride,
                        reinterpret_cast<const void*>(2 * sizeof(float)));
  glDrawArrays(GL_TRIANGLES, 0, static_cast<GLsizei>(vertices.size() / 4));
  glDisableVertexAttribArray(static_cast<GLuint>(glyph_uv_));
}

void Painter::arc(Rect area, float thickness, float start, float sweep, Color color) {
  const Mat4 clip = projection_ * Mat4::translate(area.x + area.width / 2, area.y + area.height / 2);
  const float half = std::min(area.width, area.height) / 2;
  glUseProgram(arc_program_.id());
  glUniformMatrix4fv(arc_matrix_, 1, GL_FALSE, clip.m.data());
  glUniform4f(arc_bounds_, -half, -half, 2 * half, 2 * half);
  glUniform1f(arc_radius_, half - thickness / 2);
  glUniform1f(arc_thickness_, thickness);
  glUniform1f(arc_start_, start);
  glUniform1f(arc_sweep_, sweep);
  glUniform1f(arc_soft_, 0.5f / pixels_per_unit(clip));
  premultiplied(arc_color_, color);
  glBindBuffer(GL_ARRAY_BUFFER, quad_);
  glEnableVertexAttribArray(static_cast<GLuint>(arc_corner_));
  glVertexAttribPointer(static_cast<GLuint>(arc_corner_), 2, GL_FLOAT, GL_FALSE, 0, nullptr);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);
}

void Painter::blur_pass(GLuint texture, Size pixels, Vec2 direction, float spread) {
  glViewport(0, 0, pixels.width, pixels.height);
  glDisable(GL_BLEND);
  glUseProgram(blur_program_.id());
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, texture);
  glUniform1i(blur_texture_, 0);
  glUniform2f(blur_step_, direction.x * spread / static_cast<float>(pixels.width),
              direction.y * spread / static_cast<float>(pixels.height));
  glBindBuffer(GL_ARRAY_BUFFER, quad_);
  glEnableVertexAttribArray(static_cast<GLuint>(blur_corner_));
  glVertexAttribPointer(static_cast<GLuint>(blur_corner_), 2, GL_FLOAT, GL_FALSE, 0, nullptr);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);
  glEnable(GL_BLEND);
}

void Painter::fill(Rect rect, float radius, Color color) {
  fill(Mat4::translate(rect.x + rect.width / 2, rect.y + rect.height / 2), {rect.width, rect.height}, radius,
       color);
}

}  // namespace nexiq
