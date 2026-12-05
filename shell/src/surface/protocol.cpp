#include "surface/protocol.h"

#include <cstring>

namespace nexiq::surface {
namespace {

enum class Type : uint16_t { buffers = 1, present = 2, release = 3, configure = 4, press = 5 };

class Writer {
 public:
  template <class T>
  void put(T value) {
    uint8_t b[sizeof(T)];
    std::memcpy(b, &value, sizeof(T));
    bytes.insert(bytes.end(), b, b + sizeof(T));
  }
  std::vector<uint8_t> bytes;
};

class Reader {
 public:
  explicit Reader(std::span<const uint8_t> b) : bytes_(b) {}
  template <class T>
  bool get(T& value) {
    if (at_ + sizeof(T) > bytes_.size()) return false;
    std::memcpy(&value, bytes_.data() + at_, sizeof(T));
    at_ += sizeof(T);
    return true;
  }
  bool done() const { return at_ == bytes_.size(); }

 private:
  std::span<const uint8_t> bytes_;
  size_t at_ = 0;
};

}  // namespace

std::vector<uint8_t> encode(const Message& message) {
  Writer w;
  std::visit(
      [&](const auto& m) {
        using M = std::decay_t<decltype(m)>;
        if constexpr (std::is_same_v<M, Buffers>) {
          w.put(Type::buffers);
          w.put(version);
          w.put(m.memory);
          w.put(m.width);
          w.put(m.height);
          w.put(m.fourcc);
          w.put(m.modifier);
          w.put(m.count);
          for (uint32_t i = 0; i < m.count && i < max_buffers; ++i) {
            w.put(m.stride[i]);
            w.put(m.offset[i]);
          }
        } else if constexpr (std::is_same_v<M, Present>) {
          w.put(Type::present);
          w.put(version);
          w.put(m.index);
          w.put(m.frame);
        } else if constexpr (std::is_same_v<M, Release>) {
          w.put(Type::release);
          w.put(version);
          w.put(m.index);
        } else if constexpr (std::is_same_v<M, Configure>) {
          w.put(Type::configure);
          w.put(version);
          w.put(m.width);
          w.put(m.height);
          w.put(static_cast<uint8_t>(m.visible));
        } else if constexpr (std::is_same_v<M, Press>) {
          w.put(Type::press);
          w.put(version);
          w.put(m.key);
        }
      },
      message);
  return std::move(w.bytes);
}

std::optional<Message> decode(std::span<const uint8_t> bytes) {
  Reader r(bytes);
  Type type{};
  uint16_t v = 0;
  if (!r.get(type) || !r.get(v) || v != version) return std::nullopt;
  switch (type) {
    case Type::buffers: {
      Buffers b;
      if (!r.get(b.memory) || !r.get(b.width) || !r.get(b.height) || !r.get(b.fourcc) || !r.get(b.modifier) ||
          !r.get(b.count)) {
        return std::nullopt;
      }
      if (b.memory != Memory::dmabuf && b.memory != Memory::shm) return std::nullopt;
      if (b.count == 0 || b.count > max_buffers || b.width == 0 || b.height == 0 || b.width > 8192 ||
          b.height > 8192) {
        return std::nullopt;
      }
      for (uint32_t i = 0; i < b.count; ++i) {
        if (!r.get(b.stride[i]) || !r.get(b.offset[i]) || b.stride[i] < b.width * 4) return std::nullopt;
      }
      if (!r.done()) return std::nullopt;
      return b;
    }
    case Type::present: {
      Present p;
      if (!r.get(p.index) || !r.get(p.frame) || !r.done() || p.index >= max_buffers) return std::nullopt;
      return p;
    }
    case Type::release: {
      Release p;
      if (!r.get(p.index) || !r.done() || p.index >= max_buffers) return std::nullopt;
      return p;
    }
    case Type::configure: {
      Configure c;
      uint8_t visible = 0;
      if (!r.get(c.width) || !r.get(c.height) || !r.get(visible) || !r.done() || visible > 1)
        return std::nullopt;
      if (c.width == 0 || c.height == 0 || c.width > 8192 || c.height > 8192) return std::nullopt;
      c.visible = visible == 1;
      return c;
    }
    case Type::press: {
      Press p;
      if (!r.get(p.key) || !r.done() || static_cast<uint8_t>(p.key) > static_cast<uint8_t>(Key::play_pause)) {
        return std::nullopt;
      }
      return p;
    }
  }
  return std::nullopt;
}

}  // namespace nexiq::surface
