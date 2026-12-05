#pragma once

#include <chrono>
#include <cstdint>
#include <memory>
#include <optional>
#include <string>
#include <string_view>
#include <vector>

#include "input/keys.h"

namespace nexiq {

struct Size {
  int width = 0;
  int height = 0;
};

struct Presented {
  std::chrono::microseconds raster{};
  std::chrono::steady_clock::time_point at;
};

struct OutputInfo {
  std::string port;
  bool connected = false;
  bool primary = false;
  std::string active_mode;
  std::vector<std::string> modes;
};

struct ModeTest {
  enum class State { idle, starting, testing, kept, restored, failed };
  State state = State::idle;
  int seconds_left = 0;
};

// Where frames go: the panel (drm), a desktop window (window), or memory
// (headless). The GL context is current on the calling thread after open.
class Display {
 public:
  virtual ~Display() = default;

  virtual Size size() const = 0;
  // False once the display is closing (window closed, quit requested).
  virtual bool poll() { return true; }
  // Presses the display itself received since the last call (a window's keyboard).
  virtual std::vector<Key> take_keys() { return {}; }
  virtual Presented present() = 0;
  virtual std::vector<OutputInfo> outputs() const { return {}; }
  virtual bool test_mode(std::string_view, std::string_view) { return false; }
  virtual ModeTest mode_test() const { return {}; }
  virtual void finish_mode_test(bool) {}
  virtual bool needs_present() const { return false; }
  virtual void set_mirroring(bool) {}
  virtual bool mirroring() const { return false; }
  virtual std::string_view primary_port() const { return {}; }
  struct SecondaryOutput {
    std::string_view port;
    Size size;
  };
  virtual std::optional<SecondaryOutput> secondary_output() const { return std::nullopt; }
  virtual std::string_view mirror_port() const { return {}; }
  virtual std::optional<Size> begin_mirror_frame() { return std::nullopt; }
  virtual void present_mirror_frame() {}
  // The refresh rates the panel offers at this size, and a switch between
  // them that takes effect on the next frame. Only a panel has them.
  virtual std::vector<double> refresh_rates() const { return {}; }
  virtual double refresh_rate() const { return 60; }
  virtual void set_refresh_rate(double) {}
  // Leaves the frame just drawn (not yet presented) on screen after the shell
  // exits, through the kernel's framebuffer console, so a restart or
  // power-off never shows black. Only a panel can.
  virtual void hold_after_exit() {}
  // Turns the panel off (DPMS) and on again. Nothing is presented while it is
  // off. Only a panel can.
  virtual void set_awake(bool) {}
  // RGBA rows, top first. Only the headless display keeps pixels.
  virtual std::vector<uint8_t> pixels() { return {}; }
};

enum class Backend { drm, window, headless };

std::optional<Backend> backend_named(std::string_view name);
Backend default_backend();
// A hidden display draws only offscreen (previews on a developer's machine).
enum class Visibility { shown, hidden };
std::unique_ptr<Display> open_display(Backend backend, Size requested,
                                      Visibility visibility = Visibility::shown);

}  // namespace nexiq
