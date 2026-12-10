#pragma once

#include <cstdint>
#include <optional>
#include <span>
#include <vector>

#include "platform/display.h"

namespace nexiq {

// How a picture fills the box it is decoded for: cover crops to fill it,
// contain fits inside it.
enum class Fit : uint8_t { cover, contain };

// Decoded pixels: sRGB, premultiplied RGBA, top row first.
struct Picture {
  Size size;
  std::vector<uint8_t> rgba;
};

// Decodes a JPEG, PNG or WebP straight to the size it will be shown at:
// JPEGs scale in the DCT, then one gamma-correct area filter finishes the job.
// EXIF orientation and embedded colour profiles are applied. A picture smaller
// than the box keeps its own size (the GPU scales it up), so detail is never
// invented twice.
std::optional<Picture> decode_picture(std::span<const uint8_t> bytes, Size box, Fit fit);

}  // namespace nexiq
