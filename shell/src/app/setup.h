#pragma once

#include <chrono>
#include <string>
#include <vector>

#include "app/link.h"
#include "daemon/client.h"
#include "input/keys.h"

namespace nexiq {

// A screen to show and the state to show it in.
struct Page {
  std::string screen;
  Json state;
};

// The Setup Assistant: OS 0's steps, paths and words (player/lib/setup), as
// pages for the setup.* screens. It follows nexiqd's state and turns OK, Back
// and Home on the focused item into steps and into what nexiqd should save.
class Setup {
 public:
  using Clock = std::chrono::steady_clock;
  enum class Path { unset, ble, device, manual };
  enum class Step { nearby, chooser, region, language, pair, wifi, update, name, add, welcome };

  explicit Setup(DaemonActions& daemon);

  void update(const DeviceState& state, bool connected, Clock::time_point now);
  void actions(const std::vector<ActionResult>& results);
  Page page() const;
  // OK, Back and Home; true when it was setup's to handle.
  bool press(Key key, const std::string& focused, Clock::time_point now);
  // Setup is over and saved: content takes the screen.
  bool finished() const { return finished_; }

  static std::vector<Step> steps(Path path);
  // One step forward or back; the update step only when an update is offered.
  static size_t step_index(const std::vector<Step>& steps, size_t from, int direction, bool offer);

 private:
  Step step() const { return steps(path_)[index_]; }
  void go(int direction);
  void choose(Path path);
  void back();
  void finish();
  bool type(const std::string& key);
  Page nearby() const;
  Json progress() const;

  DaemonActions& daemon_;
  DeviceState state_;
  bool connected_ = false;
  Path path_ = Path::unset;
  size_t index_ = 0;
  bool other_way_ = false;
  bool finishing_ = false;
  bool finished_ = false;
  bool finish_requested_ = false;
  bool finish_failed_ = false;
  Clock::time_point finish_at_{};
  Clock::time_point now_{};
  Clock::time_point network_started_{};
  std::string region_ = "GB";
  std::string language_ = "en-GB";
  std::string name_;
  bool shifted_ = true;
  bool digits_ = false;
  bool changelog_ = false;
  bool started_ = false;
  LinkGrace grace_;
  std::optional<std::string> link_;
};

}  // namespace nexiq
