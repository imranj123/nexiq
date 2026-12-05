#include "core/frame_stats.h"

#include <gtest/gtest.h>

namespace nexiq {
namespace {

Micros ms(double v) { return Micros(static_cast<long>(v * 1000 + 0.5)); }

TEST(FrameStats, NothingToReportWithoutFrames) {
  EXPECT_FALSE(FrameStats::of({}, {}));
  const std::vector build{ms(1)};
  EXPECT_FALSE(FrameStats::of(build, {}));
}

TEST(FrameStats, MediansPercentilesAndJank) {
  std::vector<Micros> build;
  std::vector<Micros> raster;
  for (int i = 1; i <= 10; ++i) build.push_back(ms(i / 2.0));
  for (int i = 1; i <= 8; ++i) raster.push_back(ms(i));
  raster.push_back(ms(20));
  raster.push_back(ms(30));

  const auto s = FrameStats::of(build, raster);
  ASSERT_TRUE(s);
  EXPECT_EQ(s->frames, 10);
  EXPECT_EQ(s->build_p50, ms(3));
  EXPECT_EQ(s->raster_p90, ms(20));
  EXPECT_EQ(s->janky, 2);
  EXPECT_EQ(s->line(), "frames: 10 build p50 3.0ms p90 4.5ms raster p50 6.0ms p90 20.0ms jank 2 (20%)");
}

TEST(FrameStats, AFrameCountsOnceWhenBothMiss) {
  const std::vector build{ms(20), ms(1)};
  const std::vector raster{ms(20), ms(1)};
  EXPECT_EQ(FrameStats::of(build, raster)->janky, 1);
}

TEST(FrameStatsLog, ReportsOncePerWindowAndStartsOver) {
  using namespace std::chrono_literals;
  FrameStatsLog log(10s);
  const auto start = FrameStatsLog::Clock::now();
  EXPECT_FALSE(log.add(ms(1), ms(2), start + 1s));
  const auto first = log.add(ms(1), ms(2), start + 11s);
  ASSERT_TRUE(first);
  EXPECT_EQ(first->frames, 2);
  EXPECT_FALSE(log.add(ms(1), ms(2), start + 12s));
}

TEST(FrameStatsLog, FlushesWhatIsLeft) {
  using namespace std::chrono_literals;
  FrameStatsLog log(10s);
  EXPECT_FALSE(log.flush());
  log.add(ms(1), ms(2), FrameStatsLog::Clock::now());
  EXPECT_EQ(log.flush()->frames, 1);
  EXPECT_FALSE(log.flush());
}

}  // namespace
}  // namespace nexiq
