#pragma once

#include <atomic>
#include <condition_variable>
#include <deque>
#include <mutex>
#include <optional>
#include <string>
#include <thread>
#include <vector>

#include "daemon/models.h"

namespace nexiq {

struct ActionResult {
  std::string path;
  bool accepted = false;
  long status = 0;
  std::string message;
  bool setup_completion = false;
  bool display_mode_authorization = false;
};

// What arrived from nexiqd since the last frame.
struct DaemonNews {
  std::optional<DeviceState> state;
  std::optional<ContentProgram> program;
  std::vector<DaemonCommand> commands;
  bool connected = false;
  std::vector<ActionResult> actions;
  bool management_ready = false;
};

// What the interface asks of nexiqd. Tests and previews record it instead.
class DaemonActions {
 public:
  virtual ~DaemonActions() = default;
  virtual void frame_shown() = 0;
  virtual void save_setup(const Json& settings) = 0;
  virtual void power(const std::string& action) = 0;
  virtual void network_setup() = 0;
  virtual void ota(bool download) = 0;
  virtual void report_plays(const Json& plays) = 0;
  // Sleep (off) and wake (on): the picture, not the box.
  virtual void display(bool on) = 0;
  virtual void management_challenge() {}
  virtual void management_unlock(const std::string&) {}
  virtual void management_set_pin(const std::string&) {}
  virtual void management_lock() {}
  virtual void management_touch() {}
  virtual void authorize_display_mode() {}
  virtual void save_home(const Json&) {}
};

// nexiqd's player API (127.0.0.1:8090). It may start before nexiqd: the event
// stream is followed on a thread of its own and reconnected whenever it ends
// or goes silent (the daemon sends a keepalive every 15 s). Requests go out on
// another thread, so the render thread never waits on the network.
class DaemonClient final : public DaemonActions {
 public:
  explicit DaemonClient(std::string base_url = "http://127.0.0.1:8090", std::string management_socket = {});
  ~DaemonClient();
  DaemonClient(const DaemonClient&) = delete;
  DaemonClient& operator=(const DaemonClient&) = delete;

  // Once a frame: the latest state and program, and every command, in order.
  DaemonNews take();
  void report_outputs(const Json& outputs);

  // Past the boot screen: the OS health gate keeps an update on it. Sent until
  // it is accepted.
  void frame_shown() override;
  void save_setup(const Json& settings) override;
  void power(const std::string& action) override;
  void network_setup() override;
  void ota(bool download) override;
  void report_plays(const Json& plays) override;
  void display(bool on) override;
  void management_challenge() override;
  void management_unlock(const std::string& pin) override;
  void management_set_pin(const std::string& pin) override;
  void management_lock() override;
  void management_touch() override;
  void authorize_display_mode() override;
  void save_home(const Json& edit) override;

 private:
  struct Request {
    std::string path;
    std::string body;
    bool until_accepted = false;
    bool management = false;
    bool once = false;
    bool quiet = false;
    bool setup_completion = false;
    bool display_mode_authorization = false;
  };

  void follow();
  void send();
  void post(Request request);
  void received(const std::string& name, const std::string& data);

  std::string base_;
  std::string management_socket_;
  // Accessed only by the sender, never serialized into DaemonNews.
  std::string management_token_;
  std::atomic<bool> management_ready_{false};
  std::atomic<bool> claim_pending_{false};
  std::atomic<bool> stopping_{false};
  std::atomic<bool> connected_{false};

  std::mutex news_mutex_;
  DaemonNews news_;

  std::mutex out_mutex_;
  std::condition_variable out_ready_;
  std::deque<Request> outbox_;

  std::thread follower_;
  std::thread sender_;
};

}  // namespace nexiq
