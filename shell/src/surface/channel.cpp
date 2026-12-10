#include "surface/channel.h"

#include <sys/socket.h>
#include <unistd.h>

#include <cerrno>
#include <cstring>

namespace nexiq::surface {

Channel::~Channel() {
  if (fd_ >= 0) close(fd_);
}

std::pair<int, int> Channel::pair() {
  int fds[2] = {-1, -1};
  if (socketpair(AF_UNIX, SOCK_SEQPACKET | SOCK_CLOEXEC | SOCK_NONBLOCK, 0, fds) != 0) return {-1, -1};
  return {fds[0], fds[1]};
}

bool Channel::send(const Message& message, const std::vector<int>& fds) {
  const std::vector<uint8_t> bytes = encode(message);
  iovec io{const_cast<uint8_t*>(bytes.data()), bytes.size()};
  msghdr msg{};
  msg.msg_iov = &io;
  msg.msg_iovlen = 1;
  std::vector<char> control(CMSG_SPACE(sizeof(int) * max_buffers));
  if (!fds.empty()) {
    msg.msg_control = control.data();
    msg.msg_controllen = CMSG_SPACE(sizeof(int) * fds.size());
    cmsghdr* c = CMSG_FIRSTHDR(&msg);
    c->cmsg_level = SOL_SOCKET;
    c->cmsg_type = SCM_RIGHTS;
    c->cmsg_len = CMSG_LEN(sizeof(int) * fds.size());
    std::memcpy(CMSG_DATA(c), fds.data(), sizeof(int) * fds.size());
  }
  const ssize_t n = sendmsg(fd_, &msg, MSG_NOSIGNAL);
  if (n < 0 && errno != EAGAIN) closed_ = true;
  return n == static_cast<ssize_t>(bytes.size());
}

std::optional<Channel::Received> Channel::receive() {
  for (;;) {
    uint8_t bytes[512];
    iovec io{bytes, sizeof bytes};
    std::vector<char> control(CMSG_SPACE(sizeof(int) * max_buffers));
    msghdr msg{};
    msg.msg_iov = &io;
    msg.msg_iovlen = 1;
    msg.msg_control = control.data();
    msg.msg_controllen = control.size();
    const ssize_t n = recvmsg(fd_, &msg, MSG_CMSG_CLOEXEC);
    if (n == 0) {
      closed_ = true;
      return std::nullopt;
    }
    if (n < 0) {
      if (errno != EAGAIN && errno != EINTR) closed_ = true;
      return std::nullopt;
    }
    std::vector<int> fds;
    for (cmsghdr* c = CMSG_FIRSTHDR(&msg); c; c = CMSG_NXTHDR(&msg, c)) {
      if (c->cmsg_level != SOL_SOCKET || c->cmsg_type != SCM_RIGHTS) continue;
      const size_t count = (c->cmsg_len - CMSG_LEN(0)) / sizeof(int);
      fds.resize(count);
      std::memcpy(fds.data(), CMSG_DATA(c), count * sizeof(int));
    }
    auto message =
        (msg.msg_flags & (MSG_TRUNC | MSG_CTRUNC)) ? std::nullopt : decode({bytes, static_cast<size_t>(n)});
    if (message) return Received{std::move(*message), std::move(fds)};
    for (const int fd : fds) close(fd);
  }
}

}  // namespace nexiq::surface
