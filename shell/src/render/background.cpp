#include "render/background.h"

#include <algorithm>
#include <cmath>

namespace nexiq {
namespace {

constexpr Rgb hex(unsigned v) {
  return {static_cast<float>((v >> 16) & 0xff) / 255.0f, static_cast<float>((v >> 8) & 0xff) / 255.0f,
          static_cast<float>(v & 0xff) / 255.0f};
}

constexpr Rgb top = hex(0x0B0B0E);
constexpr Rgb bottom = hex(0x050506);
constexpr Rgb light = hex(0x2C2F3A);
constexpr Rgb slate = hex(0x1A1F2B);

Rgb mix(Rgb a, Rgb b, float t) {
  return {a.r + (b.r - a.r) * t, a.g + (b.g - a.g) * t, a.b + (b.b - a.b) * t};
}

float glow(float x, float y, float cx, float cy, float rx, float ry, float reach) {
  const float dx = (x - cx) / rx;
  const float dy = (y - cy) / ry;
  return std::clamp(1.0f - std::sqrt(dx * dx + dy * dy) / reach, 0.0f, 1.0f);
}

constexpr const char* vertex = R"(
attribute vec2 a_position;
varying vec2 v_uv;
void main() {
  v_uv = a_position * 0.5 + 0.5;
  gl_Position = vec4(a_position, 0.0, 1.0);
}
)";

constexpr const char* fragment = R"(
uniform vec2 u_size;
varying vec2 v_uv;

float glow(vec2 p, vec2 c, vec2 r, float reach) {
  return clamp(1.0 - length((p - c) / r) / reach, 0.0, 1.0);
}

void main() {
  vec2 p = vec2(v_uv.x, 1.0 - v_uv.y) * u_size;
  float s = u_size.y / 720.0;
  vec3 c = mix(vec3(11.0, 11.0, 14.0), vec3(5.0, 5.0, 6.0), p.y / u_size.y) / 255.0;
  c = mix(c, vec3(26.0, 31.0, 43.0) / 255.0,
          glow(p, vec2(u_size.x, 1.15 * u_size.y), vec2(900.0, 620.0) * s, 0.65));
  c = mix(c, vec3(44.0, 47.0, 58.0) / 255.0,
          glow(p, vec2(0.5 * u_size.x, -0.18 * u_size.y), vec2(1200.0, 760.0) * s, 0.68));
  // Small inputs: mediump can be 16-bit (Mesa), where large ones overflow.
  vec2 q = mod(gl_FragCoord.xy, 64.0);
  float noise = fract(52.9829189 * fract(dot(q, vec2(0.06711056, 0.00583715))));
  gl_FragColor = vec4(c + (noise - 0.5) / 255.0, 1.0);
}
)";

}  // namespace

Rgb background_at(float x, float y, Size size) {
  const float w = static_cast<float>(size.width);
  const float h = static_cast<float>(size.height);
  const float s = h / 720.0f;
  Rgb c = mix(top, bottom, y / h);
  c = mix(c, slate, glow(x, y, w, 1.15f * h, 900 * s, 620 * s, 0.65f));
  c = mix(c, light, glow(x, y, 0.5f * w, -0.18f * h, 1200 * s, 760 * s, 0.68f));
  return c;
}

Background::Background()
    : program_(vertex, fragment),
      position_(program_.attribute("a_position")),
      size_(program_.uniform("u_size")) {
  constexpr GLfloat quad[] = {-1, -1, 1, -1, -1, 1, 1, 1};
  glGenBuffers(1, &vertices_);
  glBindBuffer(GL_ARRAY_BUFFER, vertices_);
  glBufferData(GL_ARRAY_BUFFER, sizeof quad, quad, GL_STATIC_DRAW);
}

void Background::draw(Size size) {
  glViewport(0, 0, size.width, size.height);
  glUseProgram(program_.id());
  glUniform2f(size_, static_cast<float>(size.width), static_cast<float>(size.height));
  glBindBuffer(GL_ARRAY_BUFFER, vertices_);
  glEnableVertexAttribArray(static_cast<GLuint>(position_));
  glVertexAttribPointer(static_cast<GLuint>(position_), 2, GL_FLOAT, GL_FALSE, 0, nullptr);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);
}

}  // namespace nexiq
