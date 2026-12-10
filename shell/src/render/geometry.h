#pragma once

#include <array>
#include <cmath>

namespace nexiq {

struct Vec2 {
  float x = 0, y = 0;
};

struct Rect {
  float x = 0, y = 0, width = 0, height = 0;
};

// A thin deforming stroke. The phase is supplied by the compositor's animator.
struct FlowStroke {
  float width = 1.8f;
  float amplitude = 48;
  float cycles = 1.3f;
  float offset = 0;
  bool operator==(const FlowStroke&) const = default;
};

// Straight (not premultiplied) RGBA, 0 to 1.
struct Color {
  float r = 0, g = 0, b = 0, a = 0;

  static constexpr Color hex(unsigned rgb, float alpha = 1) {
    return {static_cast<float>((rgb >> 16) & 0xff) / 255.0f, static_cast<float>((rgb >> 8) & 0xff) / 255.0f,
            static_cast<float>(rgb & 0xff) / 255.0f, alpha};
  }
  static constexpr Color white(float alpha) { return {1, 1, 1, alpha}; }
  static constexpr Color black(float alpha) { return {0, 0, 0, alpha}; }
};

// Column-major 4x4, as GL takes it.
struct Mat4 {
  std::array<float, 16> m{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1};

  float& at(int row, int column) { return m[static_cast<size_t>(column * 4 + row)]; }
  float at(int row, int column) const { return m[static_cast<size_t>(column * 4 + row)]; }

  friend Mat4 operator*(const Mat4& a, const Mat4& b) {
    Mat4 out;
    for (int r = 0; r < 4; ++r) {
      for (int c = 0; c < 4; ++c) {
        float sum = 0;
        for (int k = 0; k < 4; ++k) sum += a.at(r, k) * b.at(k, c);
        out.at(r, c) = sum;
      }
    }
    return out;
  }

  // Where a point in this space lands, after the perspective divide.
  Vec2 apply(Vec2 p) const {
    const float w = at(3, 0) * p.x + at(3, 1) * p.y + at(3, 3);
    return {(at(0, 0) * p.x + at(0, 1) * p.y + at(0, 3)) / w,
            (at(1, 0) * p.x + at(1, 1) * p.y + at(1, 3)) / w};
  }

  static Mat4 translate(float x, float y, float z = 0) {
    Mat4 t;
    t.at(0, 3) = x;
    t.at(1, 3) = y;
    t.at(2, 3) = z;
    return t;
  }
  static Mat4 scale(float x, float y, float z = 1) {
    Mat4 s;
    s.at(0, 0) = x;
    s.at(1, 1) = y;
    s.at(2, 2) = z;
    return s;
  }
  static Mat4 rotate_x(float radians) {
    Mat4 r;
    r.at(1, 1) = r.at(2, 2) = std::cos(radians);
    r.at(2, 1) = std::sin(radians);
    r.at(1, 2) = -r.at(2, 1);
    return r;
  }
  static Mat4 rotate_y(float radians) {
    Mat4 r;
    r.at(0, 0) = r.at(2, 2) = std::cos(radians);
    r.at(0, 2) = std::sin(radians);
    r.at(2, 0) = -r.at(0, 2);
    return r;
  }
  static Mat4 rotate_z(float radians) {
    Mat4 r;
    r.at(0, 0) = r.at(1, 1) = std::cos(radians);
    r.at(1, 0) = std::sin(radians);
    r.at(0, 1) = -r.at(1, 0);
    return r;
  }
  // Points further away (positive z, into the screen) get smaller.
  static Mat4 perspective(float distance) {
    Mat4 p;
    p.at(3, 2) = 1 / distance;
    return p;
  }
  // Top-left origin, y down; z kept well inside the clip volume.
  static Mat4 ortho(float width, float height) {
    Mat4 o;
    o.at(0, 0) = 2 / width;
    o.at(1, 1) = -2 / height;
    o.at(2, 2) = -1.0f / 4096;
    o.at(0, 3) = -1;
    o.at(1, 3) = 1;
    return o;
  }
};

}  // namespace nexiq
