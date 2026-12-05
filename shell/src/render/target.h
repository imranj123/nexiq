#pragma once

#include "platform/display.h"
#include "render/gl.h"

namespace nexiq {

// An offscreen RGBA texture to draw into: a layer's cache.
class Target {
 public:
  Target() = default;
  ~Target();
  Target(const Target&) = delete;
  Target& operator=(const Target&) = delete;

  // Binds the framebuffer, resizing it first if needed, and clears it.
  void begin(Size size);
  // Sized, without binding or clearing (somewhere to copy pixels into).
  void reserve(Size size);
  GLuint texture() const { return texture_; }
  GLuint framebuffer() const { return framebuffer_; }
  Size size() const { return size_; }

 private:
  GLuint framebuffer_ = 0;
  GLuint texture_ = 0;
  Size size_;
};

}  // namespace nexiq
