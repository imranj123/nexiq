#pragma once

#include <cstdint>
#include <filesystem>
#include <optional>
#include <set>
#include <string>

namespace nexiq {

// Moments of this boot the shell reached, for `nexiqd boot-report`: one file
// per mark in the shell's runtime directory, holding the time in
// microseconds on CLOCK_MONOTONIC, the clock of systemd's own timestamps.
// Each mark is written once a boot (the directory outlives a restart), so a
// restarted shell doesn't move it.
class BootMarks {
 public:
  explicit BootMarks(std::filesystem::path dir) : dir_(std::move(dir)) {}
  void mark(const std::string& name);

 private:
  std::filesystem::path dir_;
  std::set<std::string> done_;
};

// Where marks go: systemd's RUNTIME_DIRECTORY for the unit, if it has one.
std::optional<std::filesystem::path> boot_marks_dir();
// Microseconds on CLOCK_MONOTONIC.
uint64_t monotonic_us();

}  // namespace nexiq
