#include "core/boot_marks.h"

#include <fcntl.h>
#include <unistd.h>

#include <cstdlib>
#include <ctime>
#include <string_view>

namespace nexiq {

uint64_t monotonic_us() {
  timespec t{};
  clock_gettime(CLOCK_MONOTONIC, &t);
  return static_cast<uint64_t>(t.tv_sec) * 1'000'000u + static_cast<uint64_t>(t.tv_nsec) / 1000u;
}

std::optional<std::filesystem::path> boot_marks_dir() {
  const char* dir = std::getenv("RUNTIME_DIRECTORY");
  if (!dir || !*dir) return std::nullopt;
  // systemd lists several directories separated by colons; the first is ours.
  const std::string_view all(dir);
  return std::filesystem::path(std::string(all.substr(0, all.find(':'))));
}

void BootMarks::mark(const std::string& name) {
  if (!done_.insert(name).second) return;
  const std::string path = (dir_ / name).string();
  const int fd = open(path.c_str(), O_WRONLY | O_CREAT | O_EXCL | O_CLOEXEC | O_NOFOLLOW, 0644);
  if (fd < 0) return;  // Already marked this boot, or no directory: nothing to do.
  const std::string value = std::to_string(monotonic_us()) + "\n";
  [[maybe_unused]] const ssize_t written = write(fd, value.data(), value.size());
  close(fd);
}

}  // namespace nexiq
