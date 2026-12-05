#include "core/frame_stats.h"

#include <algorithm>
#include <cmath>
#include <cstdio>

namespace nexiq {
namespace {

Micros percentile(std::vector<Micros> sorted, int p) {
  const auto index = std::lround(static_cast<double>(sorted.size() - 1) * p / 100.0);
  return sorted[static_cast<size_t>(index)];
}

std::vector<Micros> sorted(std::span<const Micros> values) {
  std::vector<Micros> out(values.begin(), values.end());
  std::ranges::sort(out);
  return out;
}

double ms(Micros d) { return static_cast<double>(d.count()) / 1000.0; }

}  // namespace

std::optional<FrameStats> FrameStats::of(std::span<const Micros> build, std::span<const Micros> raster) {
  if (build.empty() || build.size() != raster.size()) return std::nullopt;
  int janky = 0;
  for (size_t i = 0; i < build.size(); ++i) {
    if (build[i] > frame_budget || raster[i] > frame_budget) ++janky;
  }
  const auto b = sorted(build);
  const auto r = sorted(raster);
  return FrameStats{
      .frames = static_cast<int>(build.size()),
      .build_p50 = percentile(b, 50),
      .build_p90 = percentile(b, 90),
      .raster_p50 = percentile(r, 50),
      .raster_p90 = percentile(r, 90),
      .janky = janky,
  };
}

std::string FrameStats::line() const {
  char text[160];
  std::snprintf(text, sizeof text,
                "frames: %d build p50 %.1fms p90 %.1fms raster p50 %.1fms p90 %.1fms jank %d (%ld%%)", frames,
                ms(build_p50), ms(build_p90), ms(raster_p50), ms(raster_p90), janky,
                std::lround(janky * 100.0 / frames));
  return text;
}

FrameStatsLog::FrameStatsLog(Clock::duration every) : every_(every), since_(Clock::now()) {}

std::optional<FrameStats> FrameStatsLog::add(Micros build, Micros raster, Clock::time_point now) {
  build_.push_back(build);
  raster_.push_back(raster);
  if (now - since_ < every_) return std::nullopt;
  since_ = now;
  return flush();
}

std::optional<FrameStats> FrameStatsLog::flush() {
  auto stats = FrameStats::of(build_, raster_);
  build_.clear();
  raster_.clear();
  return stats;
}

}  // namespace nexiq
