#pragma once

#include <optional>
#include <vector>

#include "surface/protocol.h"

namespace nexiq::surface {

// One end of the shell–content socket (Linux: a seqpacket socketpair).
// Sending and receiving never block; file descriptors received are owned by
// the caller.
class Channel {
 public:
  explicit Channel(int fd) : fd_(fd) {}
  ~Channel();
  Channel(const Channel&) = delete;
  Channel& operator=(const Channel&) = delete;

  // Both ends, the second for the child process.
  static std::pair<int, int> pair();

  bool send(const Message& message, const std::vector<int>& fds = {});
  struct Received {
    Message message;
    std::vector<int> fds;
  };
  // Nothing waiting: nullopt. A malformed packet is dropped (and its fds closed).
  std::optional<Received> receive();
  // The other end went away.
  bool closed() const { return closed_; }
  int fd() const { return fd_; }

 private:
  int fd_;
  bool closed_ = false;
};

}  // namespace nexiq::surface
