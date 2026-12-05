#include "core/boot_marks.h"

#include <gtest/gtest.h>

#include <fstream>

namespace nexiq {
namespace {

uint64_t read_mark(const std::filesystem::path& file) {
  std::ifstream in(file);
  uint64_t v = 0;
  in >> v;
  return v;
}

TEST(BootMarks, EachMarkIsWrittenOnceABootOnTheMonotonicClock) {
  const auto dir = std::filesystem::temp_directory_path() / ("nexiq-marks-" + std::to_string(monotonic_us()));
  std::filesystem::create_directories(dir);
  const uint64_t before = monotonic_us();
  BootMarks first(dir);
  first.mark("first-frame");
  const uint64_t at = read_mark(dir / "first-frame");
  EXPECT_GE(at, before);
  EXPECT_LE(at, monotonic_us());
  // A restarted shell (a new BootMarks) doesn't move it.
  BootMarks restarted(dir);
  restarted.mark("first-frame");
  EXPECT_EQ(read_mark(dir / "first-frame"), at);
  restarted.mark("first-content");
  EXPECT_GE(read_mark(dir / "first-content"), at);
  std::filesystem::remove_all(dir);
}

TEST(BootMarks, NoDirectoryIsNotAnError) {
  BootMarks nowhere("/nonexistent/nexiq-marks");
  nowhere.mark("first-frame");
  SUCCEED();
}

}  // namespace
}  // namespace nexiq
