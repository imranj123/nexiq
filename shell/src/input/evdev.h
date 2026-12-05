#pragma once

#include <chrono>
#include <string>
#include <utility>
#include <vector>

#include "input/keys.h"

namespace nexiq {

// Every keyboard and remote under /dev/input, including ones plugged in
// later. Presses and auto-repeat count; releases don't.
class Evdev {
 public:
  explicit Evdev(std::string dir = "/dev/input");
  ~Evdev();
  Evdev(const Evdev&) = delete;
  Evdev& operator=(const Evdev&) = delete;

  std::vector<Key> read();
  // F12 is kept separate from remote, cloud, and preview input.
  bool take_console_request() { return std::exchange(console_requested_, false); }
  // Sleeps until a key arrives or the time is up (an idle shell waits here).
  void wait(std::chrono::milliseconds most);

 private:
  void rescan();

  std::string dir_;
  int notify_ = -1;
  bool console_requested_ = false;
  std::vector<int> devices_;
};

}  // namespace nexiq
