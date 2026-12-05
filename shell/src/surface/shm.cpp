#include "surface/shm.h"

#include <fcntl.h>
#include <sys/stat.h>

#include <limits>

namespace nexiq::surface {

bool seal_shared_buffer(int fd) { return fcntl(fd, F_ADD_SEALS, F_SEAL_SHRINK | F_SEAL_GROW) == 0; }

bool valid_shared_buffer(int fd, size_t bytes) {
  const int flags = fcntl(fd, F_GETFL);
  if (flags < 0 || (flags & O_ACCMODE) == O_WRONLY) return false;
  struct stat info{};
  if (!bytes || bytes > static_cast<size_t>(std::numeric_limits<off_t>::max()) || fstat(fd, &info) != 0 ||
      !S_ISREG(info.st_mode) || info.st_size < static_cast<off_t>(bytes))
    return false;
  const int seals = fcntl(fd, F_GET_SEALS);
  return seals >= 0 && (seals & (F_SEAL_SHRINK | F_SEAL_GROW)) == (F_SEAL_SHRINK | F_SEAL_GROW);
}

}  // namespace nexiq::surface
