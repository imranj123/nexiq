#pragma once

#include "daemon/client.h"

namespace nexiq {

// nexiqd for a developer's window and for tests: starts from a state (a
// protocol/player-fixtures file) and applies what the interface asks of it,
// so the Setup Assistant can be walked end to end without a box.
class FakeDaemon final : public DaemonActions {
 public:
  explicit FakeDaemon(Json state);

  DaemonNews take();
  const Json& state() const { return state_; }
  // What nexiqd would say next (a test moving an update along).
  void set_state(Json state) {
    state_ = std::move(state);
    changed_ = true;
  }

  void frame_shown() override {}
  void save_setup(const Json& settings) override;
  void power(const std::string& action) override;
  void network_setup() override;
  void ota(bool download) override;
  void report_plays(const Json&) override {}
  void display(bool on) override;
  void management_challenge() override;
  void management_lock() override;

 private:
  Json state_;
  bool changed_ = true;
};

}  // namespace nexiq
