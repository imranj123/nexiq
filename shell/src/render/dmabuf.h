#pragma once

#include <cstdint>
#include <memory>

#include "render/texture.h"

namespace nexiq {

// A dmabuf (a video frame, a buffer from nexiq-content) as a GL texture,
// without a copy: an EGLImage bound to the texture, freed with it. Null where
// the EGL display can't import (no EGL, a desktop GL window).
std::shared_ptr<Texture> import_dmabuf(int fd, Size size, uint32_t fourcc, uint32_t stride, uint32_t offset,
                                       uint64_t modifier);

constexpr uint32_t fourcc(char a, char b, char c, char d) {
  return static_cast<uint32_t>(a) | static_cast<uint32_t>(b) << 8 | static_cast<uint32_t>(c) << 16 |
         static_cast<uint32_t>(d) << 24;
}

}  // namespace nexiq
