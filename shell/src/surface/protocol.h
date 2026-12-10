#pragma once

#include <cstdint>
#include <optional>
#include <span>
#include <variant>
#include <vector>

#include "input/keys.h"

// The private protocol between the shell and nexiq-content (ADR 0025): one
// Unix seqpacket socket, one message per packet, little-endian, file
// descriptors (buffers) passed beside the bytes. Every packet starts with a
// type and the protocol version; anything malformed is dropped whole.
namespace nexiq::surface {

inline constexpr uint16_t version = 1;
inline constexpr uint32_t max_buffers = 4;

// How a buffer reaches the shell: a GPU buffer (dmabuf, imported without a
// copy) or shared memory (tests, and boards without a render node).
enum class Memory : uint8_t { dmabuf = 1, shm = 2 };

// content → shell: the buffers it will draw into, all one size. The file
// descriptors travel in the same packet, one per buffer, in order.
struct Buffers {
  Memory memory = Memory::shm;
  uint32_t width = 0, height = 0;
  uint32_t fourcc = 0;  // DRM format, e.g. AB24 for RGBA bytes
  uint64_t modifier = 0;
  uint32_t count = 0;
  uint32_t stride[max_buffers] = {};
  uint32_t offset[max_buffers] = {};
};

// content → shell: buffer `index` holds frame `frame`, ready to show.
struct Present {
  uint32_t index = 0;
  uint64_t frame = 0;
};

// shell → content: the shell is done with buffer `index`.
struct Release {
  uint32_t index = 0;
};

// shell → content: the size to draw at, and whether anyone can see it.
struct Configure {
  uint32_t width = 0, height = 0;
  bool visible = true;
};

// shell → content: a key the content may use (the shell keeps Home and Menu).
struct Press {
  Key key = Key::select;
};

using Message = std::variant<Buffers, Present, Release, Configure, Press>;

std::vector<uint8_t> encode(const Message& message);
std::optional<Message> decode(std::span<const uint8_t> bytes);

}  // namespace nexiq::surface
