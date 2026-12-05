#include "surface/remote.h"

#include <signal.h>
#include <spawn.h>
#include <sys/mman.h>
#include <sys/wait.h>
#include <unistd.h>

#include <cerrno>

#include "render/dmabuf.h"
#include "surface/shm.h"

extern char** environ;

namespace nexiq {

struct RemoteContent::Buffer {
  surface::Memory memory;
  int fd = -1;
  Size size;
  uint32_t stride = 0, offset = 0;
  void* pixels = nullptr;
  size_t length = 0;
  std::shared_ptr<Texture> texture;

  ~Buffer() {
    texture.reset();
    if (pixels) munmap(pixels, length);
    if (fd >= 0) close(fd);
  }
};

RemoteContent::RemoteContent(std::string program, std::vector<std::string> args)
    : program_(std::move(program)), args_(std::move(args)) {}

RemoteContent::~RemoteContent() { stop(); }

void RemoteContent::start() {
  auto [mine, theirs] = surface::Channel::pair();
  if (mine < 0) return;
  // The child's end must survive exec: clear close-on-exec on it alone.
  const int child_fd = dup(theirs);
  close(theirs);
  std::vector<std::string> argv{program_, "--surface-fd", std::to_string(child_fd)};
  argv.insert(argv.end(), args_.begin(), args_.end());
  std::vector<char*> raw;
  for (auto& a : argv) raw.push_back(a.data());
  raw.push_back(nullptr);
  pid_t pid = -1;
  const int spawned = posix_spawn(&pid, program_.c_str(), nullptr, nullptr, raw.data(), environ);
  close(child_fd);
  if (spawned != 0) {
    close(mine);
    return;
  }
  pid_ = pid;
  channel_ = std::make_unique<surface::Channel>(mine);
  configured_ = {};
  accepting_ = false;
  ++starts_;
}

void RemoteContent::stop() {
  buffers_.clear();
  channel_.reset();
  if (pid_ > 0) {
    kill(pid_, SIGTERM);
    for (int i = 0; i < 50; ++i) {
      const auto result = waitpid(pid_, nullptr, WNOHANG);
      if (result == pid_ || (result < 0 && errno == ECHILD)) {
        pid_ = -1;
        return;
      }
      usleep(10000);
    }
    kill(pid_, SIGKILL);
    while (waitpid(pid_, nullptr, 0) < 0 && errno == EINTR) {
    }
  }
  pid_ = -1;
}

void RemoteContent::take(surface::Buffers b, std::vector<int> fds) {
  const auto reject = [&] {
    accepting_ = false;
    restarting_ = true;
    if (pid_ > 0) kill(pid_, SIGKILL);
    for (const int fd : fds)
      if (fd >= 0) close(fd);
  };
  if (fds.size() != b.count || b.width != static_cast<uint32_t>(configured_.width) ||
      b.height != static_cast<uint32_t>(configured_.height)) {
    reject();
    return;
  }
  for (uint32_t i = 0; i < b.count; ++i) {
    const size_t bytes = static_cast<size_t>(b.offset[i]) + static_cast<size_t>(b.stride[i]) * b.height;
    if (b.memory == surface::Memory::shm && (b.offset[i] > 4096 || b.stride[i] > b.width * 4 + 4096 ||
                                             !surface::valid_shared_buffer(fds[i], bytes))) {
      reject();
      return;
    }
  }
  std::vector<std::unique_ptr<Buffer>> next;
  for (uint32_t i = 0; i < b.count; ++i) {
    auto buffer = std::make_unique<Buffer>();
    buffer->memory = b.memory;
    buffer->fd = fds[i];
    fds[i] = -1;
    buffer->size = {static_cast<int>(b.width), static_cast<int>(b.height)};
    buffer->stride = b.stride[i];
    buffer->offset = b.offset[i];
    if (b.memory == surface::Memory::dmabuf) {
      buffer->texture =
          import_dmabuf(buffer->fd, buffer->size, b.fourcc, b.stride[i], b.offset[i], b.modifier);
      if (!buffer->texture) {
        reject();
        return;
      }
    } else {
      buffer->length = static_cast<size_t>(b.offset[i]) + static_cast<size_t>(b.stride[i]) * b.height;
      buffer->pixels = mmap(nullptr, buffer->length, PROT_READ, MAP_SHARED, buffer->fd, 0);
      if (buffer->pixels == MAP_FAILED) {
        buffer->pixels = nullptr;
        reject();
        return;
      }
      buffer->texture = std::make_shared<Texture>(buffer->size);
    }
    if (buffer->texture) buffer->texture->set_bottom_first(true);
    next.push_back(std::move(buffer));
  }
  buffers_ = std::move(next);
  shown_ = -1;
  accepting_ = true;
}

bool RemoteContent::show(uint32_t index) {
  if (!accepting_ || index >= buffers_.size() || !buffers_[index]->texture) return false;
  Buffer& b = *buffers_[index];
  if (b.memory == surface::Memory::shm && b.pixels) {
    glBindTexture(GL_TEXTURE_2D, b.texture->id());
    glPixelStorei(GL_UNPACK_ALIGNMENT, 4);
    const auto* rows = static_cast<const uint8_t*>(b.pixels) + b.offset;
    if (b.stride == static_cast<uint32_t>(b.size.width) * 4) {
      glTexSubImage2D(GL_TEXTURE_2D, 0, 0, 0, b.size.width, b.size.height, GL_RGBA, GL_UNSIGNED_BYTE, rows);
    } else {
      for (int y = 0; y < b.size.height; ++y) {
        glTexSubImage2D(GL_TEXTURE_2D, 0, 0, y, b.size.width, 1, GL_RGBA, GL_UNSIGNED_BYTE,
                        rows + y * b.stride);
      }
    }
  }
  // The buffer on screen until now goes back to the content process.
  if (shown_ >= 0 && shown_ != static_cast<int>(index))
    channel_->send(surface::Release{static_cast<uint32_t>(shown_)});
  shown_ = static_cast<int>(index);
  frame_ = b.texture;
  restarting_ = false;
  return true;
}

void RemoteContent::restart(Clock::time_point now) {
  if (pid_ <= 0 || restart_deadline_ != Clock::time_point{}) return;
  kill(pid_, SIGTERM);
  restart_deadline_ = now + std::chrono::milliseconds(500);
  restarting_ = true;
}

void RemoteContent::retire(Clock::time_point now) {
  restart(now);
  channel_.reset();
  buffers_.clear();
  frame_.reset();
}

bool RemoteContent::reap(Clock::time_point now) {
  if (pid_ <= 0) return true;
  if (now >= restart_deadline_) kill(pid_, SIGKILL);
  int status = 0;
  const auto result = waitpid(pid_, &status, WNOHANG);
  if (result == 0 || (result < 0 && errno != ECHILD)) return false;
  pid_ = -1;
  return true;
}

bool RemoteContent::update(Size size, Clock::time_point now) {
  if (pid_ > 0 && restart_deadline_ != Clock::time_point{} && now >= restart_deadline_) kill(pid_, SIGKILL);
  if (pid_ > 0) {
    int status = 0;
    if (waitpid(pid_, &status, WNOHANG) == pid_) {
      pid_ = -1;
      restart_deadline_ = {};
      buffers_.clear();
      channel_.reset();
      restarting_ = true;
      retry_at_ = now + std::chrono::milliseconds(starts_ > 0 ? 500 : 0);
    } else if (channel_ && channel_->closed()) {
      restart(now);
      channel_.reset();
    }
  }
  if (pid_ <= 0 && now >= retry_at_) start();
  if (!channel_) return false;
  if (configured_.width != size.width || configured_.height != size.height) {
    if (channel_->send(surface::Configure{static_cast<uint32_t>(size.width),
                                          static_cast<uint32_t>(size.height), true})) {
      configured_ = size;
    }
  }
  bool changed = false;
  while (auto received = channel_->receive()) {
    if (auto* b = std::get_if<surface::Buffers>(&received->message)) {
      take(*b, std::move(received->fds));
      continue;
    }
    for (const int fd : received->fds) close(fd);
    if (const auto* p = std::get_if<surface::Present>(&received->message)) {
      changed = show(p->index) || changed;
    }
  }
  return changed;
}

void RemoteContent::press(Key key) {
  if (channel_) channel_->send(surface::Press{key});
}

}  // namespace nexiq
