#include "app/settings.h"

#include <algorithm>
#include <cmath>
#include <cstdio>

namespace nexiq {
namespace {

const std::vector<std::pair<std::string, std::string>> regions{
    {"GB", "United Kingdom"}, {"US", "United States"}, {"CA", "Canada"}, {"AU", "Australia"},
    {"DE", "Germany"},        {"FR", "France"},        {"ES", "Spain"},  {"IT", "Italy"},
    {"NL", "Netherlands"},    {"IE", "Ireland"},       {"IN", "India"},  {"AE", "United Arab Emirates"},
    {"SG", "Singapore"},      {"JP", "Japan"}};

const std::vector<std::pair<std::string, std::string>> languages{{"en-GB", "English (United Kingdom)"},
                                                                 {"en-US", "English (United States)"},
                                                                 {"en-AU", "English (Australia)"},
                                                                 {"de-DE", "Deutsch"},
                                                                 {"fr-FR", "Français"},
                                                                 {"es-ES", "Español"},
                                                                 {"it-IT", "Italiano"},
                                                                 {"nl-NL", "Nederlands"},
                                                                 {"ja-JP", "日本語"}};

std::string label_for(const std::vector<std::pair<std::string, std::string>>& list, const std::string& code) {
  for (const auto& [c, label] : list) {
    if (c == code) return label;
  }
  return code.empty() ? "Not set" : code;
}

std::string size_of(int mb) {
  if (mb < 1024) return std::to_string(mb) + " MB";
  char text[32];
  std::snprintf(text, sizeof text, "%.1f GB", mb / 1024.0);
  return text;
}

Json row(const std::string& label, const std::string& value = {}, bool chevron = true,
         const std::string& icon = "", bool healthy = false) {
  return {{"label", label}, {"value", value}, {"chevron", chevron}, {"icon", icon}, {"healthy", healthy}};
}

const std::vector<std::string> home_tiles{"playback", "network", "cloud", "output", "storage", "settings"};

std::string tile_name(std::string id) {
  if (!id.empty()) id.front() = static_cast<char>(std::toupper(static_cast<unsigned char>(id.front())));
  return id;
}

}  // namespace

Settings::Settings(DaemonActions& daemon, std::string page) : daemon_(daemon) {
  stack_.push_back({"root", ""});
  if (page != "root") stack_.push_back({page, ""});
}

void Settings::update(const DeviceState& state, bool connected, bool management_ready) {
  if (recovery_requested_ && (state_.power == "recovery" || state_.power == "factory-reset") &&
      state.power.empty()) {
    recovery_requested_ = false;
    recovery_failed_ = true;
  }
  state_ = state;
  connected_ = connected;
  if (pending_home_ &&
      (!state_.home.cloud_managed || (home_acknowledged_ && state_.home.version > *pending_home_))) {
    pending_home_.reset();
    home_message_ = state_.home.cloud_managed ? "Home preferences saved." : "Home policy was removed.";
  }
  can_manage_ =
      !state.management || !state.management->required || (state.management->unlocked && management_ready);
  if (!pending_name_.empty() && state.name == pending_name_) {
    pending_name_.clear();
    save_failed_ = false;
  }
}

void Settings::actions(const std::vector<ActionResult>& results) {
  for (const auto& result : results) {
    if (recovery_requested_ && result.path == "/v1/player/power" && !result.accepted) {
      recovery_requested_ = false;
      recovery_failed_ = true;
    }
    if (!pending_name_.empty() && result.path == "/v1/player/setup" && !result.accepted) {
      pending_name_.clear();
      save_failed_ = true;
    }
    if (pending_home_ && result.path == "/v1/player/home") {
      home_acknowledged_ = result.accepted;
      if (!result.accepted) {
        pending_home_.reset();
        home_message_ = result.status == 409
                            ? "Home changed in the app. Check the current preferences and try again."
                            : "Could not confirm these preferences. Check the connection and try again.";
      }
    }
  }
}

std::string Settings::home_hint() const {
  if (pending_home_) return "Waiting for cloud confirmation…";
  if (!home_message_.empty()) return home_message_;
  if (state_.home.version <= 0) return "Change these preferences in the NEXIQ app.";
  if (!state_.cloud_online) return "Connect to the cloud to change Home.";
  return "Changes sync with your organization’s NEXIQ account.";
}

void Settings::save_home(HomePrefs preferences) {
  if (pending_home_ || state_.home.version <= 0 || !state_.cloud_online) return;
  pending_home_ = state_.home.version;
  home_acknowledged_ = false;
  home_message_.clear();
  daemon_.save_home({{"version", *pending_home_},
                     {"preferences",
                      {{"show_home", preferences.show_home},
                       {"show_top_shelf", preferences.show_top_shelf},
                       {"tiles", std::move(preferences.tiles)}}}});
}

std::string Settings::selected_output() const {
  const auto& page = stack_.back().page;
  constexpr std::string_view prefix = "display-output:";
  return page.starts_with(prefix) ? page.substr(prefix.size()) : "";
}

bool Settings::display_playback_page() const { return stack_.back().page == "display-playback"; }

bool Settings::can_test_mode(std::string_view label) const {
  const auto port = selected_output();
  if (port.empty() || !context_.value("mode_testing_available", false) ||
      label == context_.value("output", ""))
    return false;
  for (const auto& output : context_.value("outputs", Json::array())) {
    if (output.value("port", "") == port && output.value("connected", false) &&
        output.value("primary", false)) {
      const auto modes = output.value("modes", std::vector<std::string>{});
      return std::ranges::find(modes, label) != modes.end();
    }
  }
  return false;
}

std::string Settings::update_note(const std::optional<OtaStatus>& ota, bool unreachable) {
  if (unreachable) return "Can’t reach this Nexiq Box.";
  const std::string phase = ota ? ota->phase : "";
  if (phase == "offered")
    return ota->version.empty() ? "An update is available." : "Version " + ota->version + " is available.";
  if (phase == "downloading") return "Downloading the update…";
  if (phase == "verifying") return "Checking the update…";
  if (phase == "deferred") return "The update waits for its install window.";
  if (phase == "installing") return "Installing the update…";
  if (phase == "reboot_pending") return "Restarting to finish the update.";
  if (phase == "confirming") return "Finishing the update…";
  if (phase == "failed" || phase == "rolled_back")
    return "The last update didn't install. Try again from the NEXIQ app.";
  return "No update waiting. Updates come from the NEXIQ app.";
}

std::vector<std::pair<std::string, std::string>> Settings::about_rows(const DeviceState& s) {
  std::vector<std::pair<std::string, std::string>> rows;
  if (!s.about) return rows;
  const AboutInfo& a = *s.about;
  if (!a.model.empty()) rows.emplace_back("Model", a.model);
  if (a.uptime_seconds) {
    const auto hours = *a.uptime_seconds / 3600;
    rows.emplace_back("Uptime", std::to_string(hours / 24) + " d " + std::to_string(hours % 24) + " h");
  }
  if (!a.os_version.empty())
    rows.emplace_back(
        "Software", "NEXIQ OS " + a.os_version.substr(0, a.os_version.find('.')) + " (" + a.os_version + ")");
  if (a.storage_free_mb && a.storage_total_mb) {
    rows.emplace_back("Storage", size_of(*a.storage_free_mb) + " free of " + size_of(*a.storage_total_mb));
  }
  if (a.memory_used_mb && a.memory_total_mb) {
    rows.emplace_back("Memory", size_of(*a.memory_used_mb) + " used of " + size_of(*a.memory_total_mb));
  }
  if (a.wifi && !a.wifi->ssid.empty()) {
    rows.emplace_back("Wi-Fi", a.wifi->signal ? a.wifi->ssid + " · " + std::to_string(*a.wifi->signal) + "%"
                                              : a.wifi->ssid);
  }
  if (a.wifi && !a.wifi->ip.empty()) rows.emplace_back("IP Address", a.wifi->ip);
  if (a.wifi && !a.wifi->mac.empty()) rows.emplace_back("Wi-Fi Address", a.wifi->mac);
  rows.emplace_back("Bluetooth", a.bluetooth.empty() ? "Not available" : a.bluetooth);
  return rows;
}

void Settings::open(const std::string& page, const std::string& from) {
  stack_.push_back({page, from});
  if (page == "name") {
    name_ = state_.name;
    shifted_ = name_.empty();
    digits_ = false;
  }
}

Page Settings::page() const {
  const std::string& at = stack_.back().page;
  const bool wifi = !state_.network_ssid.empty();
  Json s = context_;
  s.update({{"name", state_.name}, {"page", at}, {"device_id", state_.device_id}});
  if (!returning_to_.empty()) s["initial_focus"] = returning_to_;

  if (at == "root") {
    const std::string account = !state_.claimed      ? "Not added"
                                : state_.org.empty() ? "Added to an account"
                                                     : state_.org;
    s.update({{"title", "Settings"},
              {"groups",
               {{row("General", state_.name, true, "general"),
                 row("Network", wifi ? "Connected" : "Wi-Fi disconnected", true, "wifi", wifi),
                 row("Display", context_.value("output", "Automatic"), true, "display"),
                 row("Content", context_.value("playing", "No program"), true, "play"),
                 row("Account", account, true, "account"),
                 row("System", state_.about ? state_.about->os_version : "", true, "system")}}}});
    return {"settings.page", s};
  }
  if (at == "general" && save_failed_) {
    s.update({{"page", "save-failed"},
              {"presentation", "dialog"},
              {"tone", "warn"},
              {"title", "Couldn’t save the change"},
              {"badge", "SETTINGS"},
              {"body", state_.name.empty() ? "The display name stayed the same."
                                           : state_.name + " is still the display name."},
              {"actions", {row("Try again", "", false), row("Back", "", false)}},
              {"initial_focus", "Try again"}});
    return {"settings.page", s};
  }
  if (at == "general") {
    s.update({{"crumb", "Settings / General"},
              {"title", "General"},
              {"icon", "general"},
              {"hint", "Name, language and region for this display."},
              {"groups",
               {{row("Display name",
                     pending_name_.empty() ? state_.name
                     : state_.name.empty() ? "Saving…"
                                           : state_.name + " · Saving…",
                     true, "pencil"),
                 row("Region", label_for(regions, state_.region), true, "region"),
                 row("Language", label_for(languages, state_.language), true, "language"),
                 row("Time zone", state_.timezone, false, "clock"),
                 row("About", state_.about ? state_.about->os_version : "", true, "info")}}}});
    return {"settings.page", s};
  }
  if (at == "display" || at.starts_with("display-output:")) {
    const auto output = context_.value("output", "");
    const auto outputs = context_.value("outputs", Json::array());
    const bool details = at.starts_with("display-output:");
    const auto port = selected_output();
    const auto trial = context_.value("mode_trial", "");
    if (details && !trial.empty()) {
      const bool testing = trial == "testing";
      const auto seconds = context_.value("mode_seconds_left", 0);
      Json actions = Json::array();
      if (testing) actions.push_back(row("Keep mode", "", false));
      actions.push_back(row("Restore previous mode", "", false));
      s.update({{"page", at + ":mode-test"},
                {"presentation", "dialog"},
                {"badge", port},
                {"icon", "display"},
                {"title", testing ? "Keep this display mode?" : "Checking display mode"},
                {"body", seconds > 0 ? "Restoring the previous mode in " + std::to_string(seconds) + " s."
                                     : "Waiting for owner authorization."},
                {"actions", actions},
                {"initial_focus", "Restore previous mode"}});
      return {"settings.page", s};
    }
    Json rows = Json::array();
    if (details) {
      const auto found =
          std::ranges::find_if(outputs, [&](const Json& entry) { return entry.value("port", "") == port; });
      if (found == outputs.end() || !found->value("connected", false)) {
        rows.push_back(row("Connection", "Disconnected", false, "display"));
      } else {
        const bool primary = found->value("primary", false);
        const auto active = primary ? output : found->value("active_mode", "");
        if (!active.empty()) rows.push_back(row("Active mode", active, false, "display"));
        if (!active.empty()) rows.push_back(row("Identify this output", "", true, "identify"));
        const bool tests_available = primary && context_.value("mode_testing_available", false);
        for (const auto& mode : found->value("modes", std::vector<std::string>{})) {
          const bool testable = tests_available && mode != output;
          rows.push_back(row(mode, testable ? "Test" : "Supported", testable));
        }
      }
    } else {
      for (const auto& entry : outputs) {
        const bool primary = entry.value("primary", false);
        const auto active = primary ? output : entry.value("active_mode", "");
        rows.push_back(row(entry.value("port", ""),
                           !entry.value("connected", false) ? "Disconnected"
                           : !active.empty()                ? active
                                                            : "Connected",
                           true, "display"));
      }
      if (rows.empty()) rows.push_back(row("Connector status", "Unavailable", false, "display"));
      if (outputs.size() > 1 && context_.value("mode_testing_available", false))
        rows.push_back(row("Output playback",
                           context_.value("independent", false) ? "Independent"
                           : context_.value("mirroring", false) ? "Mirrored"
                                                                : "Primary only",
                           true, "display"));
      const bool active = std::ranges::any_of(outputs, [](const Json& entry) {
        return entry.value("connected", false) && entry.value("primary", false);
      });
      if (active) rows.push_back(row("Identify output", "Current display", true, "identify"));
    }
    s.update({{"crumb", details ? "Settings / Display" : "Settings"},
              {"title", details ? port : "Display"},
              {"icon", "display"},
              {"hint", details ? context_.value("mode_result", "Supported modes reported by the display.")
                               : "Connected ports and their active display mode."},
              {"window", 8},
              {"groups", {rows}}});
    return {"settings.page", s};
  }
  if (at == "display-playback") {
    if (context_.value("independent", false)) {
      s.update({{"crumb", "Settings / Display"},
                {"title", "Output playback"},
                {"icon", "display"},
                {"hint", "Manage each HDMI assignment in NEXIQ."},
                {"groups", {{row("Independent", "Managed online", false, "display")}}}});
      return {"settings.page", s};
    }
    const bool mirroring = context_.value("mirroring", false);
    const bool pending = context_.value("mirror_authorizing", false);
    const bool mirror_active =
        std::ranges::any_of(context_.value("outputs", Json::array()), [](const Json& entry) {
          return !entry.value("primary", false) && !entry.value("active_mode", "").empty();
        });
    const std::string hint = !mirroring      ? "Choose where the assigned program plays."
                             : mirror_active ? "The same program plays on both displays."
                                             : "Waiting for a compatible second HDMI display.";
    s.update({{"crumb", "Settings / Display"},
              {"title", "Output playback"},
              {"icon", "display"},
              {"hint", pending ? "Waiting for owner authorization." : context_.value("mirror_result", hint)},
              {"groups",
               {{row("Primary only", mirroring ? "" : "Selected", true, "display"),
                 row("Mirrored", mirroring ? "Selected" : "", true, "display")}}}});
    return {"settings.page", s};
  }
  if (at == "content") {
    s.update({{"crumb", "Settings / Content"},
              {"title", "Service overlay"},
              {"icon", "play"},
              {"hint", "How the service overlay behaves over customer content."},
              {"groups",
               {{row("Overlay access", "Remote and app", true, "home"),
                 row("System notices", "Operator only", false, "info"),
                 row("Changes", "Owner approval", false, "lock"),
                 row("Auto-close", "After 30 s", false, "clock")}}}});
    return {"settings.page", s};
  }
  if (at == "about") {
    Json first = Json::array(), second = Json::array();
    const auto rows = about_rows(state_);
    for (size_t i = 0; i < rows.size(); ++i) {
      (i < 4 ? first : second).push_back(row(rows[i].first, rows[i].second, false));
    }
    if (!state_.device_id.empty()) second.push_back(row("Device ID", state_.device_id, false));
    if (!preview_note_.empty()) second.push_back(row("Preview", preview_note_, false));
    const std::string version = state_.about ? state_.about->os_version : "";
    s.update({{"crumb", "Settings › General"},
              {"title", "About"},
              {"visual", "about"},
              {"version", version.empty() ? "" : "Version " + version},
              {"groups", {first, second}}});
    return {"settings.page", s};
  }
  if (at == "network") {
    s.update({{"crumb", "Settings"},
              {"title", "Network"},
              {"icon", "globe"},
              {"groups",
               {{row("Wi-Fi", state_.network_ssid.empty() ? "Not connected" : state_.network_ssid, false,
                     "wifi", wifi),
                 row("NEXIQ cloud", state_.cloud_online ? "Connected" : "Offline", false, "globe",
                     state_.cloud_online),
                 row("IP address", state_.about && state_.about->wifi ? state_.about->wifi->ip : "", false,
                     "info")},
                {{{"id", "Set Up Wi-Fi Again"},
                  {"label", "Change Wi-Fi"},
                  {"value", "Owner app"},
                  {"icon", "phone"},
                  {"chevron", true}}}}}});
    return {"settings.page", s};
  }
  if (at == "wifi") {
    std::string words;
    if (state_.setup) {
      words = "Scan with the NEXIQ app to send new network details to this display.";
      s.update({{"qr", state_.setup->url},
                {"network", state_.setup->ssid},
                {"pin", state_.setup->pin},
                {"password", state_.setup->psk}});
    } else {
      words = wifi ? "This display is online."
                   : "Use the NEXIQ app on your phone to connect this display to your network.";
    }
    s.update({{"crumb", "Settings › Network"},
              {"title", "Change Wi-Fi"},
              {"presentation", "handoff"},
              {"icon", "wifi"},
              {"hint", words},
              {"groups",
               Json::array({wifi ? Json::array({row(state_.network_ssid, "", false)}) : Json::array()})}});
    return {"settings.page", s};
  }
  if (at == "account") {
    Json rows = {
        row("Organization", state_.org.empty() ? "Not added" : state_.org, false, "building"),
        row("Enrollment", state_.claimed ? "Active" : "Waiting for phone", false, "check", state_.claimed)};
    if (!state_.claimed && state_.pairing) rows.push_back(row("Pairing code", state_.pairing->code, false));
    rows.push_back(row("Display ID", state_.device_id, false, "info"));
    rows.push_back(row("Management", can_manage_ ? "Unlocked" : "Locked", true, "lock"));
    s.update({{"crumb", "Settings"}, {"title", "Account"}, {"icon", "account"}, {"groups", {rows}}});
    return {"settings.page", s};
  }
  if (at == "recovery") {
    Json rows = {{{"label", "Restart normally"}, {"icon", "restart"}, {"detail", "Reboot the display"}},
                 {{"label", "Restore signed software"},
                  {"icon", "download"},
                  {"detail", "Keeps device data"},
                  {"chevron", true}}};
    if (state_.can_factory_reset)
      rows.push_back({{"label", "Factory reset"},
                      {"icon", "trash"},
                      {"detail", "Erases device data"},
                      {"chevron", true},
                      {"danger", true}});
    s.update({{"presentation", "service"},
              {"title", "Display recovery"},
              {"hint", "Owner authorization required"},
              {"back_hint", "BACK  Return to System    HOME  Close"},
              {"groups", {rows}}});
    return {"settings.page", s};
  }
  if (at == "confirm-recovery" || at == "confirm-reset") {
    const bool reset = at == "confirm-reset";
    std::string body =
        reset ? "This removes identity, Wi-Fi, settings and saved content. You’ll confirm "
                "with a keyboard after restarting."
              : "The display will restart into recovery and needs a signed package for this model "
                "before playback can resume. Keep power connected.";
    if (recovery_failed_) body = "Check the connection or unlock management and try again.";
    if (recovery_requested_) body = "Waiting for this display to restart.";
    s.update(
        {{"presentation", "dialog"},
         {"badge", reset ? "FACTORY RESET" : "RECOVERY"},
         {"tone", reset ? "bad" : ""},
         {"icon", reset ? "trash" : "recovery"},
         {"title", recovery_failed_ ? "Recovery couldn’t start"
                   : reset          ? "Erase this display?"
                                    : "Start software recovery?"},
         {"body", body},
         {"action_heading", "Confirm your choice"},
         {"actions", {{{"label", "Cancel"}, {"icon", "back"}, {"detail", "Return to recovery options"}}}},
         {"initial_focus", "Cancel"}});
    if (!recovery_requested_ && (reset ? state_.can_factory_reset : state_.can_boot_recovery))
      s["actions"].push_back(
          {{"label", reset ? "Erase display" : "Enter recovery"},
           {"icon", reset ? "trash" : "recovery"},
           {"detail", reset ? "Restart and confirm with a keyboard" : "Restart into service mode"},
           {"danger", reset}});
    return {"settings.page", s};
  }
  if (at == "restart" || at == "shutdown") {
    const bool restart = at == "restart";
    s.update({{"presentation", "dialog"},
              {"badge", "POWER"},
              {"icon", restart ? "restart" : "power"},
              {"title", restart ? "Restart this display?" : "Shut down this display?"},
              {"body", restart ? "Playback resumes automatically. This takes about a minute."
                               : "Power the display back on to resume playback."},
              {"actions",
               {row("Cancel", "", false),
                {{"id", restart ? "Confirm restart" : "Confirm shutdown"},
                 {"label", restart ? "Restart display" : "Shut down"}}}},
              {"initial_focus", "Cancel"}});
    return {"settings.page", s};
  }
  if (at == "power") {
    s.update({{"presentation", "service"},
              {"title", "Power"},
              {"hint", can_manage_ ? "Owner session active" : "Changes need owner approval"},
              {"back_hint", "BACK  Return to System    HOME  Close"},
              {"groups",
               {{row("Sleep display", "", false, "moon"), row("Restart display", "", true, "restart"),
                 row("Shut down", "", true, "power")}}}});
    return {"settings.page", s};
  }
  if (at == "system") {
    const auto software = state_.ota && state_.ota->phase == "offered" ? "Update available"
                          : state_.about                               ? "OS " + state_.about->os_version
                                                                       : "";
    Json rows = {row("Software update", software, true, "download"),
                 row("Management", can_manage_ ? "Unlocked" : "Locked", true, "lock"),
                 row("About this display", "", true, "info"), row("Power options", "", true, "power")};
    if (state_.can_boot_recovery) rows.push_back(row("Display recovery", "", true, "recovery"));
    s.update({{"crumb", "Settings / System"},
              {"title", "System"},
              {"icon", "system"},
              {"hint", "Software, management and power."},
              {"groups", {rows}}});
    return {"settings.page", s};
  }
  if (at == "management") {
    s.update(
        {{"title", "Management"},
         {"crumb", "Settings › System"},
         {"icon", "lock"},
         {"hint", can_manage_
                      ? "Management is unlocked. It locks after five idle minutes or fifteen minutes total."
                      : "Viewing status is available to everyone. Unlock to make changes."},
         {"groups",
          {{row("Session", can_manage_ ? "Unlocked" : "Locked", false, "check", can_manage_),
            row("Service PIN",
                state_.management && state_.management->pin_configured ? "Configured" : "Not set")},
           {row(can_manage_ ? "Lock Management" : "Unlock Management")}}}});
    return {"settings.page", s};
  }
  if (at == "update" || at == "release-notes") {
    const auto phase = state_.ota ? state_.ota->phase : "";
    const auto version = state_.ota ? state_.ota->version : "";
    const auto window = state_.ota ? state_.ota->install_window : "";
    if (phase.empty() && state_.last_update && state_.last_update->phase == "rolled_back" &&
        state_.last_update->finished_at != dismissed_rollback_) {
      s.update({{"presentation", "dialog"},
                {"tone", "warn"},
                {"badge", "SOFTWARE UPDATE"},
                {"title", "Previous version restored"},
                {"body", "The update didn’t finish. This display is back on its working version."},
                {"actions", {row("Done", "", false)}},
                {"initial_focus", "Done"}});
      return {"settings.page", s};
    }
    Json rows = Json::array();
    std::string title = "Software update";
    std::string hint = update_note(state_.ota, !connected_);
    if (at == "release-notes" && phase == "offered") {
      title = "What’s new";
      s["notes"] = state_.ota->changelog;
      hint = "NEXIQ OS " + version;
    } else if (phase == "offered") {
      title = "Update available";
      rows = {{{"id", "Release notes"},
               {"label", "What’s new"},
               {"value", "View details"},
               {"icon", "info"},
               {"chevron", true}},
              {{"id", "Download"}, {"label", "Download now"}, {"icon", "download"}},
              row("Later", "", false, "clock")};
      if (!window.empty()) rows.push_back(row("Install window", window, false, "clock"));
    } else if (phase == "deferred") {
      title = "Ready to install";
      rows = {
          row("Scheduled install", window.empty() ? "Waiting for install window" : window, false, "clock"),
          row("Package verification", "Passed", false, "check", true)};
    } else {
      rows = {row("Installed", state_.about ? "OS " + state_.about->os_version : "", false, "check"),
              row("Check for update", "NEXIQ app", false, "download")};
      if (state_.last_update) {
        const auto& result = *state_.last_update;
        const auto outcome = result.phase == "succeeded"     ? "Installed"
                             : result.phase == "rolled_back" ? "Previous version restored"
                                                             : "Failed";
        rows.insert(rows.begin() + 1, row("Last update", outcome, false, "info"));
      }
    }
    s.update({{"crumb", "Settings / System"},
              {"title", title},
              {"icon", "download"},
              {"hint", hint},
              {"groups", {rows}}});
    return {"settings.page", s};
  }
  if (at == "region" || at == "language") {
    const auto& list = at == "region" ? regions : languages;
    const std::string current = at == "region" ? state_.region : state_.language;
    Json rows = Json::array();
    std::string picked;
    for (const auto& [code, label] : list) {
      rows.push_back({{"label", label}, {"check", code == current}});
      if (code == current) picked = label;
    }
    s.update({{"crumb", "Settings › General"},
              {"title", at == "region" ? "Region" : "Language"},
              {"icon", at == "region" ? "region" : "language"},
              {"groups", {rows}},
              {"window", 8}});
    if (!s.contains("initial_focus")) s["initial_focus"] = picked.empty() ? list[0].second : picked;
    return {"settings.page", s};
  }
  if (at == "name") {
    if (state_.claimed) {
      s.update({{"presentation", "dialog"},
                {"badge", "DISPLAY NAME"},
                {"icon", "phone"},
                {"title", "Rename in the NEXIQ app"},
                {"body",
                 "Open this display in the NEXIQ app to change its name. The new name appears here "
                 "when the display syncs."},
                {"actions", {row("Back", "", false)}},
                {"initial_focus", "Back"}});
      return {"settings.page", s};
    }
    s.update({{"crumb", "Settings › General"},
              {"title", "Name"},
              {"field", name_},
              {"shifted", shifted_},
              {"digits", digits_},
              {"initial_focus", "key:done"}});
    return {"settings.name", s};
  }
  if (at == "home") {
    if (state_.home.cloud_managed) {
      s.update({{"title", "Home"},
                {"crumb", "Settings / Content"},
                {"hint", home_hint()},
                {"icon", "home"},
                {"groups",
                 {{row("Show Home", state_.home.show_home ? "On" : "Off", state_.home.version > 0),
                   row("Show Top Shelf", state_.home.show_top_shelf ? "On" : "Off", state_.home.version > 0),
                   row("Tiles", std::to_string(state_.home.tiles.size()) + " assigned")}}}});
      return {"settings.page", s};
    }
    Json h{{"show_home", state_.home.show_home},
           {"show_top_shelf", state_.home.show_top_shelf},
           {"page", "home"}};
    if (!returning_to_.empty()) h["initial_focus"] = returning_to_;
    return {"settings.home", h};
  }
  if (at == "home-tiles") {
    auto order = state_.home.cloud_managed ? state_.home.tiles : home_tiles;
    const bool editable = state_.home.cloud_managed && state_.home.version > 0;
    if (editable)
      for (const auto& id : home_tiles)
        if (std::ranges::find(order, id) == order.end()) order.push_back(id);
    Json rows = Json::array();
    for (const auto& id : order) {
      if (!editable && id == "playback" && !state_.home.show_top_shelf) continue;
      const bool shown = std::ranges::find(state_.home.tiles, id) != state_.home.tiles.end();
      auto tile = row(tile_name(id), editable ? (shown ? "Included" : "Hidden") : "", editable);
      if (editable) tile["id"] = "tile:" + id;
      rows.push_back(std::move(tile));
    }
    s.update({{"title", "Home tiles"},
              {"crumb", "Settings / Home"},
              {"icon", "home"},
              {"hint", editable ? home_hint() : ""},
              {"groups", {rows}}});
    return {"settings.page", s};
  }
  if (at.starts_with("home-tile:")) {
    const auto id = at.substr(sizeof("home-tile:") - 1);
    const auto& tiles = state_.home.tiles;
    const auto current = std::ranges::find(tiles, id);
    Json rows = Json::array();
    if (id != "settings") rows.push_back(row(current == tiles.end() ? "Show tile" : "Hide tile"));
    if (current != tiles.end() && current != tiles.begin()) rows.push_back(row("Move earlier"));
    if (current != tiles.end() && current + 1 != tiles.end()) rows.push_back(row("Move later"));
    if (rows.empty()) rows.push_back(row("Back"));
    s.update({{"title", tile_name(id)},
              {"crumb", "Settings / Home tiles"},
              {"icon", "home"},
              {"hint", home_hint()},
              {"groups", {rows}}});
    return {"settings.page", s};
  }
  return {"settings.page", s};
}

Settings::Done Settings::press(Key key, const std::string& focused) {
  returning_to_.clear();
  if (!selected_output().empty() && !context_.value("mode_trial", "").empty()) {
    if (key == Key::back || (key == Key::select && focused == "Restore previous mode"))
      return Done::revert_mode;
    if (key == Key::select && focused == "Keep mode" && context_.value("mode_trial", "") == "testing")
      return Done::keep_mode;
    return Done::stay;
  }
  if (stack_.back().page == "general" && save_failed_) {
    if (key == Key::back || (key == Key::select && focused == "Back")) {
      save_failed_ = false;
      returning_to_ = "Display name";
      return Done::stay;
    }
    if (key == Key::select && focused == "Try again") {
      auto attempted = name_;
      save_failed_ = false;
      open("name", "Display name");
      name_ = std::move(attempted);
      return Done::stay;
    }
  }
  if (key == Key::back) {
    if (stack_.size() <= 1) return Done::close;
    returning_to_ = stack_.back().opened_from;
    stack_.pop_back();
    return Done::stay;
  }
  if (key != Key::select) return Done::stay;
  const std::string at = stack_.back().page;
  if (at == "name" && state_.claimed) return focused == "Back" ? press(Key::back, focused) : Done::stay;
  const bool home_toggle = at == "home" && (focused == "Show Home" || focused == "Show Top Shelf");
  const bool home_tile_edit = at.starts_with("home-tile:") && focused != "Back";
  if ((home_toggle || home_tile_edit) && state_.home.cloud_managed &&
      (state_.home.version <= 0 || pending_home_ || !state_.cloud_online))
    return Done::stay;
  const bool confirm_recovery = at == "confirm-recovery" && focused == "Enter recovery";
  const bool confirm_reset = at == "confirm-reset" && focused == "Erase display";
  if (confirm_recovery && (!state_.can_boot_recovery || recovery_requested_)) return Done::stay;
  if (confirm_reset && (!state_.can_factory_reset || recovery_requested_)) return Done::stay;
  const auto go = [&](const std::string& page) { open(page, focused); };
  const bool mutation =
      (at == "root" && focused == "Sleep Now") || (at == "network" && focused == "Set Up Wi-Fi Again") ||
      (at == "system" && (focused == "Restart" || focused == "Shut Down")) ||
      (at == "power" && focused == "Sleep display") || (at == "restart" && focused == "Confirm restart") ||
      (at == "shutdown" && focused == "Confirm shutdown") || confirm_recovery || confirm_reset ||
      (at == "update" && (focused == "Download" || focused == "Later")) || at == "region" ||
      at == "language" || home_toggle || home_tile_edit || (at == "name" && focused == "key:done") ||
      (at == "management" && (focused == "Service PIN" || focused == "Unlock Management"));
  const bool bootstrap =
      !state_.claimed && (at == "region" || at == "language" || (at == "name" && focused == "key:done") ||
                          (at == "network" && focused == "Set Up Wi-Fi Again"));
  if (mutation && !can_manage_ && !bootstrap) return Done::unlock;
  if (can_test_mode(focused)) return can_manage_ ? Done::test_mode : Done::unlock;
  if (!selected_output().empty() && focused == "Identify this output") return Done::identify;
  if (at == "display-playback" && (focused == "Mirrored" || focused == "Primary only") &&
      !context_.value("independent", false) && !context_.value("mirror_authorizing", false) &&
      (focused == "Mirrored") != context_.value("mirroring", false))
    return can_manage_ ? Done::mirror : Done::unlock;
  if (at == "root") {
    if (focused == "Content") go("content");
    if (focused == "Display") go("display");
    if (focused == "General") go("general");
    if (focused == "Network") go("network");
    if (focused == "Account") go("account");
    if (focused == "Home") go("home");
    if (focused == "System") go("system");
    if (focused == "Sleep Now") {
      daemon_.display(false);
      return Done::sleep;
    }
  } else if (at == "content") {
    if (focused == "Overlay access") go("home");
  } else if (at == "display") {
    if (focused == "Identify output") return Done::identify;
    if (focused == "Output playback" && context_.value("mode_testing_available", false) &&
        context_.value("outputs", Json::array()).size() > 1)
      go("display-playback");
    for (const auto& port : context_.value("outputs", Json::array())) {
      if (port.value("port", "") == focused) go("display-output:" + focused);
    }
  } else if (at == "general") {
    if (focused == "Name" || focused == "Display name") go("name");
    if (focused == "Region") go("region");
    if (focused == "Language") go("language");
    if (focused == "About") go("about");
  } else if (at == "network") {
    if (focused == "Wi-Fi") go("wifi");
    if (focused == "Set Up Wi-Fi Again") {
      daemon_.network_setup();
      go("wifi");
    }
  } else if (at == "system") {
    if (focused == "Check for Update" || focused == "Software update") go("update");
    if (focused == "About this display") go("about");
    if (focused == "Power options") go("power");
    if (focused == "Display recovery" && state_.can_boot_recovery) go("recovery");
    if (focused == "Management") go("management");
    if (focused == "Restart") daemon_.power("reboot");
    if (focused == "Shut Down") daemon_.power("shutdown");
  } else if (at == "account") {
    if (focused == "Management") go("management");
  } else if (at == "power") {
    if (focused == "Sleep display") {
      daemon_.display(false);
      return Done::sleep;
    }
    if (focused == "Restart display") go("restart");
    if (focused == "Shut down") go("shutdown");
  } else if (at == "recovery") {
    if (focused == "Restart normally") go("restart");
    if (focused == "Restore signed software" && state_.can_boot_recovery) {
      recovery_failed_ = false;
      go("confirm-recovery");
    }
    if (focused == "Factory reset" && state_.can_factory_reset) {
      recovery_failed_ = false;
      go("confirm-reset");
    }
  } else if (at == "confirm-recovery" || at == "confirm-reset") {
    if (focused == "Cancel") return press(Key::back, focused);
    if (confirm_recovery || confirm_reset) {
      recovery_requested_ = true;
      recovery_failed_ = false;
      daemon_.power(confirm_reset ? "factory-reset" : "recovery");
    }
  } else if (at == "restart" || at == "shutdown") {
    if (focused == "Cancel") return press(Key::back, focused);
    if (focused == "Confirm restart" || focused == "Confirm shutdown")
      daemon_.power(at == "restart" ? "reboot" : "shutdown");
  } else if (at == "management") {
    if (focused == "Service PIN") return Done::set_pin;
    if (focused == "Lock Management") daemon_.management_lock();
  } else if (at == "update" || at == "release-notes") {
    if (focused == "Release notes") go("release-notes");
    if (focused == "Done" && state_.last_update) dismissed_rollback_ = state_.last_update->finished_at;
    if (focused == "Download" || focused == "Later") daemon_.ota(focused == "Download");
  } else if (at == "region" || at == "language") {
    const auto& list = at == "region" ? regions : languages;
    for (const auto& [code, label] : list) {
      if (label != focused) continue;
      daemon_.save_setup({{at, code}});
      if (at == "region")
        state_.region = code;
      else
        state_.language = code;
      returning_to_ = stack_.back().opened_from;
      stack_.pop_back();
    }
  } else if (at == "home") {
    if (focused == "Tiles") go("home-tiles");
    if (home_toggle) {
      auto preferences = state_.home;
      if (focused == "Show Home")
        preferences.show_home = !preferences.show_home;
      else
        preferences.show_top_shelf = !preferences.show_top_shelf;
      if (preferences.cloud_managed)
        save_home(std::move(preferences));
      else if (focused == "Show Home")
        daemon_.save_setup({{"show_home", preferences.show_home}});
      else
        daemon_.save_setup({{"show_top_shelf", preferences.show_top_shelf}});
    }
    returning_to_ = focused;
  } else if (at == "home-tiles" && state_.home.cloud_managed && state_.home.version > 0 &&
             focused.starts_with("tile:") &&
             std::ranges::find(home_tiles, focused.substr(5)) != home_tiles.end()) {
    go("home-tile:" + focused.substr(5));
  } else if (at.starts_with("home-tile:")) {
    if (focused == "Back") return press(Key::back, focused);
    auto preferences = state_.home;
    auto& tiles = preferences.tiles;
    const auto id = at.substr(sizeof("home-tile:") - 1);
    const auto current = std::ranges::find(tiles, id);
    if (focused == "Show tile" && current == tiles.end())
      tiles.push_back(id);
    else if (focused == "Hide tile" && id != "settings" && current != tiles.end())
      tiles.erase(current);
    else if (focused == "Move earlier" && current != tiles.end() && current != tiles.begin())
      std::iter_swap(current, current - 1);
    else if (focused == "Move later" && current != tiles.end() && current + 1 != tiles.end())
      std::iter_swap(current, current + 1);
    else
      return Done::stay;
    save_home(std::move(preferences));
  } else if (at == "name") {
    if (focused == "key:delete") {
      if (!name_.empty()) name_.pop_back();
    } else if (focused == "key:space") {
      if (!name_.empty() && name_.back() != ' ') name_ += ' ';
    } else if (focused == "key:shift") {
      shifted_ = !shifted_;
    } else if (focused == "key:123") {
      digits_ = !digits_;
    } else if (focused == "key:done") {
      while (!name_.empty() && name_.back() == ' ') name_.pop_back();
      if (!name_.empty()) {
        if (name_ != state_.name) {
          pending_name_ = name_;
          save_failed_ = false;
          daemon_.save_setup({{"name", name_}});
        }
        returning_to_ = stack_.back().opened_from;
        stack_.pop_back();
      }
    } else if (focused.size() == 5 && focused.starts_with("key:")) {
      char c = focused[4];
      if (shifted_ && c >= 'a' && c <= 'z') c = static_cast<char>(c - 'a' + 'A');
      if (name_.size() < 120) name_ += c;
      shifted_ = false;
    }
  }
  return Done::stay;
}

}  // namespace nexiq
