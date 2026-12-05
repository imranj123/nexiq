#pragma once

#include <condition_variable>
#include <deque>
#include <filesystem>
#include <memory>
#include <mutex>
#include <string>
#include <thread>
#include <unordered_map>

#include "media/picture.h"
#include "render/texture.h"

namespace nexiq {

struct ImageRequest {
  std::filesystem::path path;
  Size box;
  Fit fit = Fit::cover;
};

// Pictures for the interface and content: decoded on a worker thread to the
// size they are shown at, uploaded to the GPU a slice per frame so no frame
// spikes, and kept in a least-recently-used cache under a memory budget.
class Images {
 public:
  explicit Images(size_t budget_bytes);
  ~Images();
  Images(const Images&) = delete;
  Images& operator=(const Images&) = delete;

  // The texture once it is ready, starting the work the first time; null until then.
  std::shared_ptr<const Texture> get(const ImageRequest& request);
  bool failed(const ImageRequest& request) const;

  // On the render thread once a frame: uploads up to `bytes` of decoded rows.
  // True when an image became ready (draw a frame).
  bool upload(size_t bytes);
  // Work is queued, decoding or uploading.
  bool busy() const;
  size_t resident_bytes() const;

 private:
  enum class State { queued, decoding, decoded, ready, failed };

  struct Entry {
    ImageRequest request;
    State state = State::queued;
    Picture picture;
    std::shared_ptr<Texture> texture;
    int rows_uploaded = 0;
    uint64_t used = 0;
  };

  static std::string key(const ImageRequest& request);
  void work();
  void evict();

  size_t budget_;
  uint64_t clock_ = 0;
  mutable std::mutex mutex_;
  std::condition_variable wake_;
  std::unordered_map<std::string, Entry> entries_;
  std::deque<std::string> queue_;
  bool stopping_ = false;
  std::thread worker_;
};

}  // namespace nexiq
