#pragma once

#include <chrono>
#include <optional>
#include <span>
#include <string>
#include <vector>

namespace nexiq {

using Micros = std::chrono::microseconds;

inline constexpr Micros frame_budget{16667};

// One window of frames: how long the CPU took to build each one and the GPU
// to raster it. The journal line matches OS 0's, so frame stats compare across
// both players.
struct FrameStats {
  int frames = 0;
  Micros build_p50{};
  Micros build_p90{};
  Micros raster_p50{};
  Micros raster_p90{};
  int janky = 0;

  static std::optional<FrameStats> of(std::span<const Micros> build, std::span<const Micros> raster);
  std::string line() const;
};

class FrameStatsLog {
 public:
  using Clock = std::chrono::steady_clock;

  explicit FrameStatsLog(Clock::duration every = std::chrono::seconds(10));

  std::optional<FrameStats> add(Micros build, Micros raster, Clock::time_point now);
  // The frames since the last report, when the run ends.
  std::optional<FrameStats> flush();

 private:
  Clock::duration every_;
  Clock::time_point since_;
  std::vector<Micros> build_;
  std::vector<Micros> raster_;
};

}  // namespace nexiq
