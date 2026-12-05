#pragma once

#include "platform/display.h"
#include "render/gl.h"

namespace nexiq {

// A GL texture that frees itself; shared by the layers that show it.
class Texture {
 public:
  enum class storage { allocate, none };
  explicit Texture(Size size, storage allocation = storage::allocate);
  virtual ~Texture();
  Texture(const Texture&) = delete;
  Texture& operator=(const Texture&) = delete;

  GLuint id() const { return id_; }
  Size size() const { return size_; }
  // Drawn by GL (a cache, nexiq-content's frames): rows are stored bottom first.
  bool bottom_first() const { return bottom_first_; }
  void set_bottom_first(bool b) { bottom_first_ = b; }
  size_t bytes() const { return static_cast<size_t>(size_.width) * static_cast<size_t>(size_.height) * 4; }

 private:
  GLuint id_ = 0;
  Size size_;
  bool bottom_first_ = false;
};

}  // namespace nexiq
