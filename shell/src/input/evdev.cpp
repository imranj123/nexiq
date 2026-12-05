#include "input/evdev.h"

#include <dirent.h>
#include <fcntl.h>
#include <linux/input.h>
#include <poll.h>
#include <sys/inotify.h>
#include <unistd.h>

#include <algorithm>
#include <cerrno>
#include <cstring>

namespace nexiq {
namespace {

bool has_keys(int fd) {
  unsigned long types = 0;
  return ioctl(fd, EVIOCGBIT(0, sizeof types), &types) >= 0 && (types & (1UL << EV_KEY));
}

}  // namespace

Evdev::Evdev(std::string dir) : dir_(std::move(dir)) {
  notify_ = inotify_init1(IN_NONBLOCK | IN_CLOEXEC);
  if (notify_ >= 0) inotify_add_watch(notify_, dir_.c_str(), IN_CREATE | IN_ATTRIB);
  rescan();
}

Evdev::~Evdev() {
  for (const int fd : devices_) close(fd);
  if (notify_ >= 0) close(notify_);
}

void Evdev::rescan() {
  for (const int fd : devices_) close(fd);
  devices_.clear();
  DIR* dir = opendir(dir_.c_str());
  if (!dir) return;
  while (const dirent* entry = readdir(dir)) {
    if (std::strncmp(entry->d_name, "event", 5) != 0) continue;
    const std::string path = dir_ + "/" + entry->d_name;
    const int fd = open(path.c_str(), O_RDONLY | O_NONBLOCK | O_CLOEXEC);
    if (fd < 0) continue;
    if (has_keys(fd)) {
      devices_.push_back(fd);
    } else {
      close(fd);
    }
  }
  closedir(dir);
}

std::vector<Key> Evdev::read() {
  if (notify_ >= 0) {
    char buffer[1024];
    if (::read(notify_, buffer, sizeof buffer) > 0) rescan();
  }
  std::vector<Key> keys;
  bool lost = false;
  for (const int fd : devices_) {
    input_event events[32];
    ssize_t n;
    while ((n = ::read(fd, events, sizeof events)) > 0) {
      for (size_t i = 0; i < static_cast<size_t>(n) / sizeof(input_event); ++i) {
        const input_event& e = events[i];
        if (e.type != EV_KEY || e.value == 0) continue;
        if (e.code == KEY_F12 && e.value == 1) console_requested_ = true;
        if (const auto key = key_for_code(e.code)) {
          if (e.value == 2 && (*key == Key::select || *key == Key::back)) continue;
          keys.push_back(*key);
        }
      }
    }
    if (n < 0 && errno == ENODEV) lost = true;
  }
  if (lost) rescan();
  return keys;
}

void Evdev::wait(std::chrono::milliseconds most) {
  std::vector<pollfd> fds;
  for (const int fd : devices_) fds.push_back({fd, POLLIN, 0});
  if (notify_ >= 0) fds.push_back({notify_, POLLIN, 0});
  ::poll(fds.data(), fds.size(), static_cast<int>(most.count()));
}

}  // namespace nexiq
