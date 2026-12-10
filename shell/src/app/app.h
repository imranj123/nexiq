#pragma once

#include <memory>
#include <optional>
#include <utility>
#include <vector>

#include "app/management.h"
#include "app/settings.h"
#include "app/setup.h"
#include "platform/display.h"
#include "ui/host.h"

namespace nexiq {

// What the TV shows, decided from nexiqd's state: the boot screen until the
// first state arrives, the Setup Assistant until setup is complete, then
// content (ContentApp's), with Home, the control strip and Settings over it
// when the remote asks, and small notices (restarting content, low power, a
// download) over everything. Restarting, shutting down and installing an
// update take the whole screen (`busy`).
class App {
 public:
  using Clock = std::chrono::steady_clock;
  enum class Mode { boot, setup, content };
  enum class Over { none, home, strip, playback, settings, management, sleep, busy };

  App(ScreenHost& system, ScreenHost& notices, DaemonActions& daemon, bool animate_setup_boot = false,
      bool developer_skip_setup = false);
  // Start timing the visible loader only once the display has shown it.
  void presented(Clock::time_point now);
  // The content process is starting again (the shell's supervisor says so).
  void set_restarting(bool restarting) { restarting_ = restarting; }
  void set_output(std::string output) { output_ = std::move(output); }
  void set_outputs(Json outputs) { outputs_ = std::move(outputs); }
  void sync_display_modes(Display& display);
  void remote_display_control(Display& display, const Json& request);
  Json remote_display_status() const;
  bool output_assigned(std::string_view port) const;
  std::optional<Page> identification_for(std::string_view port) const;
  bool take_content_restart() { return std::exchange(restart_content_, false); }

  void news(const DaemonNews& news, Clock::time_point now);
  void press(Key key, Clock::time_point now);
  void tick(Clock::time_point now);
  Mode mode() const { return mode_; }
  Over over() const { return over_; }
  // The panel is off: nothing needs drawing until a key or nexiqd wakes it.
  bool asleep() const { return over_ == Over::sleep; }
  // What Settings › About says of a development screen's preview.
  void set_preview_note(std::string note) { preview_note_ = std::move(note); }
  // The system page on screen now (a preview session describes it).
  const Page& shown() const { return shown_system_; }

 private:
  void show(ScreenHost& host, const Page& page, Page& shown);
  void hide(ScreenHost& host, Page& shown);
  std::optional<Page> over_page() const;
  std::optional<Page> takeover() const;
  bool content_playing() const { return has_program_; }
  Json around() const;
  void open(Over over);
  void open_settings(const std::string& page);
  void select(const std::string& focused);
  bool can_manage() const;
  void unlock(const std::string& focused);
  void settings_done(Settings::Done done, const std::string& focused);
  enum class ModeOperation { test, keep, mirror_on, mirror_off };
  void request_mode_change(ModeOperation operation, const std::string& port = {},
                           const std::string& label = {});
  void cancel_mode_change();

  ScreenHost& system_;
  ScreenHost& notices_;
  bool restarting_ = false;
  bool restart_content_ = false;
  bool has_program_ = false;
  std::string output_;
  Json outputs_ = Json::array();
  struct ModeChange {
    ModeOperation operation;
    std::string port;
    std::string label;
  };
  bool mode_testing_available_ = false;
  bool awaiting_mode_authorization_ = false;
  bool mode_authorized_ = false;
  bool cancel_mode_test_ = false;
  bool remote_mode_trial_ = false;
  std::string remote_trial_id_, remote_trial_state_;
  int remote_trial_seconds_ = 0;
  bool mirroring_ = false;
  bool manual_mirror_ = false;
  bool independent_ = false;
  std::optional<ModeChange> mode_change_;
  ModeTest display_mode_test_;
  std::string mode_result_, mode_focus_, mirror_result_;
  Clock::time_point now_{};
  Clock::time_point service_idle_until_{};
  Clock::time_point identify_until_{};
  Clock::time_point notice_since_{};
  Clock::time_point content_changed_until_{};
  std::string notice_kind_, program_signature_, identify_focus_, identify_port_;
  Over settings_return_ = Over::none;
  std::string settings_return_focus_;
  DaemonActions& daemon_;
  Mode mode_ = Mode::boot;
  bool animate_setup_boot_;
  bool developer_skip_setup_;
  std::optional<Clock::time_point> boot_frame_at_;
  std::optional<Clock::time_point> setup_intro_until_;
  Over over_ = Over::none;
  std::unique_ptr<Settings> settings_;
  std::unique_ptr<Management> management_;
  bool management_ready_ = false;
  Over resume_ = Over::none;
  std::string pending_action_;
  std::string resume_focus_;
  std::string preview_note_;
  std::optional<DeviceState> state_;
  std::optional<ContentProgram> program_;
  bool connected_ = false;
  std::unique_ptr<Setup> setup_;
  Page shown_system_;
  Page shown_notice_;
};

}  // namespace nexiq
