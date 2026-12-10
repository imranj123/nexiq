#pragma once

#include <string>
#include <vector>

#include "app/setup.h"

namespace nexiq {

// Settings: OS 0's pages and words (player/lib/screens/settings_screen.dart)
// on NEXIQ OS 1's glass pages. Each page is data for the settings.page screen
// (or settings.home, settings.name). Back steps up and lands on the row that
// opened the page.
class Settings {
 public:
  enum class Done {
    stay,
    close,
    sleep,
    unlock,
    set_pin,
    identify,
    test_mode,
    keep_mode,
    revert_mode,
    mirror
  };

  Settings(DaemonActions& daemon, std::string page = "root");

  void update(const DeviceState& state, bool connected, bool management_ready = false);
  void actions(const std::vector<ActionResult>& results);
  void set_context(Json context) { context_ = std::move(context); }
  Page page() const;
  void set_preview_note(std::string note) { preview_note_ = std::move(note); }
  // OK and Back on the focused row; `close` when Settings is done.
  Done press(Key key, const std::string& focused);
  std::string selected_output() const;
  bool display_playback_page() const;

  static std::string update_note(const std::optional<OtaStatus>& ota, bool unreachable);
  // The About page's rows, as OS 0 listed them.
  static std::vector<std::pair<std::string, std::string>> about_rows(const DeviceState& state);

 private:
  void open(const std::string& page, const std::string& from);
  bool can_test_mode(std::string_view label) const;
  std::string home_hint() const;
  void save_home(HomePrefs preferences);

  DaemonActions& daemon_;
  DeviceState state_;
  Json context_ = Json::object();
  std::string pending_name_;
  std::optional<int64_t> pending_home_;
  bool home_acknowledged_ = false;
  std::string home_message_;
  bool save_failed_ = false;
  bool recovery_requested_ = false;
  bool recovery_failed_ = false;
  std::string dismissed_rollback_;
  bool connected_ = true;
  bool can_manage_ = true;
  struct Level {
    std::string page;
    std::string opened_from;  // the row on the page below that opened this one
  };
  std::vector<Level> stack_;
  // After Back: the row the page we return to should open on.
  std::string returning_to_;
  std::string name_;
  std::string preview_note_;
  bool shifted_ = false;
  bool digits_ = false;
};

}  // namespace nexiq
