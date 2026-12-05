#pragma once

#include "app/setup.h"

namespace nexiq {

// Credentials stay inside this controller and the private daemon request. The
// page/preview tree contains only the number of entered digits.
class Management {
 public:
  enum class Purpose { unlock, set_pin };
  enum class Done { stay, cancel };
  Management(DaemonActions& daemon, Purpose purpose);
  void update(const DeviceState& state, const std::vector<ActionResult>& results);
  Page page() const;
  Done press(Key key, const std::string& focused);

 private:
  DaemonActions& daemon_;
  Purpose purpose_;
  ManagementState state_;
  std::string device_, pin_, confirmation_, message_;
  bool confirming_ = false;
  bool using_pin_ = false;
  bool cooldown_seen_ = false;
  bool pending_ = false;
  bool saved_ = false;
};

}  // namespace nexiq
