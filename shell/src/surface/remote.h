#pragma once

#include <chrono>
#include <memory>
#include <string>
#include <vector>

#include "input/keys.h"
#include "render/texture.h"
#include "surface/channel.h"

namespace nexiq {

// nexiq-content as the shell sees it: a child process that draws into
// buffers it shares, started again whenever it stops. The latest frame is a
// texture for the content layer.
class RemoteContent {
 public:
  using Clock = std::chrono::steady_clock;

  // `program` is nexiq-content; `args` go to it after --surface-fd.
  RemoteContent(std::string program, std::vector<std::string> args);
  ~RemoteContent();
  RemoteContent(const RemoteContent&) = delete;
  RemoteContent& operator=(const RemoteContent&) = delete;

  // Once a frame on the render thread: takes new frames, notices a stopped
  // child and starts another. True when the picture changed.
  bool update(Size size, Clock::time_point now);
  std::shared_ptr<const Texture> frame() const { return frame_; }
  void press(Key key);
  void restart(Clock::time_point now);
  // Detach the surface immediately and reap the retired child without waiting
  // on the render thread. The caller keeps this object until reap() succeeds.
  void retire(Clock::time_point now);
  bool reap(Clock::time_point now);
  // Between a stop and the new process's first frame.
  bool restarting() const { return restarting_; }
  int starts() const { return starts_; }
  int pid() const { return pid_; }

 private:
  struct Buffer;
  void start();
  void stop();
  void take(surface::Buffers buffers, std::vector<int> fds);
  bool show(uint32_t index);

  std::string program_;
  std::vector<std::string> args_;
  int pid_ = -1;
  std::unique_ptr<surface::Channel> channel_;
  std::vector<std::unique_ptr<Buffer>> buffers_;
  std::shared_ptr<Texture> frame_;
  int shown_ = -1;
  bool accepting_ = false;
  Size configured_;
  bool restarting_ = false;
  int starts_ = 0;
  Clock::time_point retry_at_{};
  Clock::time_point restart_deadline_{};
};

}  // namespace nexiq
