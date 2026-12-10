#include "media/images.h"

#include <algorithm>
#include <fstream>
#include <iterator>

namespace nexiq {
namespace {

std::vector<uint8_t> read_file(const std::filesystem::path& path) {
  std::ifstream in(path, std::ios::binary);
  return {std::istreambuf_iterator<char>(in), std::istreambuf_iterator<char>()};
}

}  // namespace

Images::Images(size_t budget_bytes) : budget_(budget_bytes), worker_([this] { work(); }) {}

Images::~Images() {
  {
    std::lock_guard lock(mutex_);
    stopping_ = true;
  }
  wake_.notify_all();
  worker_.join();
}

std::string Images::key(const ImageRequest& r) {
  return r.path.string() + '\n' + std::to_string(r.box.width) + 'x' + std::to_string(r.box.height) +
         (r.fit == Fit::cover ? 'c' : 'f');
}

std::shared_ptr<const Texture> Images::get(const ImageRequest& request) {
  const std::string k = key(request);
  std::lock_guard lock(mutex_);
  auto [it, added] = entries_.try_emplace(k);
  Entry& e = it->second;
  e.used = ++clock_;
  if (added) {
    e.request = request;
    queue_.push_back(k);
    wake_.notify_one();
  }
  return e.state == State::ready ? e.texture : nullptr;
}

bool Images::failed(const ImageRequest& request) const {
  std::lock_guard lock(mutex_);
  const auto it = entries_.find(key(request));
  return it != entries_.end() && it->second.state == State::failed;
}

void Images::work() {
  for (;;) {
    std::string k;
    ImageRequest request;
    {
      std::unique_lock lock(mutex_);
      wake_.wait(lock, [&] { return stopping_ || !queue_.empty(); });
      if (stopping_) return;
      k = std::move(queue_.front());
      queue_.pop_front();
      const auto it = entries_.find(k);
      if (it == entries_.end()) continue;
      it->second.state = State::decoding;
      request = it->second.request;
    }
    const auto bytes = read_file(request.path);
    auto picture = bytes.empty() ? std::nullopt : decode_picture(bytes, request.box, request.fit);
    std::lock_guard lock(mutex_);
    const auto it = entries_.find(k);
    if (it == entries_.end()) continue;
    if (picture) {
      it->second.picture = std::move(*picture);
      it->second.state = State::decoded;
    } else {
      it->second.state = State::failed;
    }
  }
}

bool Images::upload(size_t bytes) {
  std::lock_guard lock(mutex_);
  bool became_ready = false;
  for (auto& [k, e] : entries_) {
    if (e.state != State::decoded) continue;
    const Size size = e.picture.size;
    if (!e.texture) e.texture = std::make_shared<Texture>(size);
    const size_t row = static_cast<size_t>(size.width) * 4;
    const int rows = std::clamp(static_cast<int>(bytes / row), 1, size.height - e.rows_uploaded);
    glBindTexture(GL_TEXTURE_2D, e.texture->id());
    glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
    glTexSubImage2D(GL_TEXTURE_2D, 0, 0, e.rows_uploaded, size.width, rows, GL_RGBA, GL_UNSIGNED_BYTE,
                    e.picture.rgba.data() + row * static_cast<size_t>(e.rows_uploaded));
    e.rows_uploaded += rows;
    bytes -= std::min(bytes, row * static_cast<size_t>(rows));
    if (e.rows_uploaded == size.height) {
      e.state = State::ready;
      e.picture = {};
      became_ready = true;
    }
    if (bytes == 0) break;
  }
  if (became_ready) evict();
  return became_ready;
}

void Images::evict() {
  for (;;) {
    size_t resident = 0;
    Entry* oldest = nullptr;
    for (auto& [k, e] : entries_) {
      if (!e.texture) continue;
      resident += e.texture->bytes();
      if (e.state == State::ready && e.texture.use_count() == 1 && (!oldest || e.used < oldest->used))
        oldest = &e;
    }
    if (resident <= budget_ || !oldest) return;
    entries_.erase(key(oldest->request));
  }
}

bool Images::busy() const {
  std::lock_guard lock(mutex_);
  return std::ranges::any_of(entries_, [](const auto& kv) {
    return kv.second.state != State::ready && kv.second.state != State::failed;
  });
}

size_t Images::resident_bytes() const {
  std::lock_guard lock(mutex_);
  size_t total = 0;
  for (const auto& [k, e] : entries_) {
    if (e.texture) total += e.texture->bytes();
  }
  return total;
}

}  // namespace nexiq
