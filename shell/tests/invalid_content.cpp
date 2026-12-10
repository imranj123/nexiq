#include <fcntl.h>
#include <sys/mman.h>
#include <unistd.h>

#include <chrono>
#include <cstdlib>
#include <string>
#include <thread>

#include "surface/channel.h"

// A test renderer: one usable frame, then an unreadable replacement on OK.
int main(int argc, char** argv) {
  if (argc != 3) return 1;
  nexiq::surface::Channel channel(std::atoi(argv[2]));
  int buffer = -1;
  while (!channel.closed()) {
    while (auto message = channel.receive()) {
      if (auto* config = std::get_if<nexiq::surface::Configure>(&message->message)) {
        buffer = memfd_create("test-content", MFD_CLOEXEC | MFD_ALLOW_SEALING);
        const auto bytes = static_cast<off_t>(config->width) * config->height * 4;
        if (buffer < 0 || ftruncate(buffer, bytes) != 0 ||
            fcntl(buffer, F_ADD_SEALS, F_SEAL_SHRINK | F_SEAL_GROW) != 0)
          return 2;
        nexiq::surface::Buffers b{.memory = nexiq::surface::Memory::shm,
                                  .width = config->width,
                                  .height = config->height,
                                  .count = 1};
        b.stride[0] = config->width * 4;
        if (!channel.send(b, {buffer}) || !channel.send(nexiq::surface::Present{0, 1})) return 3;
      } else if (std::holds_alternative<nexiq::surface::Press>(message->message)) {
        const int unreadable = open(("/proc/self/fd/" + std::to_string(buffer)).c_str(), O_WRONLY);
        if (unreadable < 0) return 4;
        nexiq::surface::Buffers b{
            .memory = nexiq::surface::Memory::shm, .width = 320, .height = 180, .count = 1};
        b.stride[0] = 1280;
        channel.send(b, {unreadable});
        channel.send(nexiq::surface::Present{0, 2});
        close(unreadable);
      }
    }
    std::this_thread::sleep_for(std::chrono::milliseconds(5));
  }
  if (buffer >= 0) close(buffer);
}
