#include "app/settings.h"

#include <gtest/gtest.h>

#include "app/management.h"

namespace nexiq {
namespace {

struct Recorder final : DaemonActions {
  std::vector<Json> saved;
  std::vector<Json> home_edits;
  std::vector<std::string> power_actions;
  std::vector<bool> displays;
  int network = 0;
  std::vector<std::string> pins;
  int locks = 0;
  void management_unlock(const std::string& pin) override { pins.push_back(pin); }
  void management_set_pin(const std::string& pin) override { pins.push_back(pin); }
  void management_lock() override { ++locks; }
  void frame_shown() override {}
  void save_setup(const Json& s) override { saved.push_back(s); }
  void save_home(const Json& edit) override { home_edits.push_back(edit); }
  void power(const std::string& a) override { power_actions.push_back(a); }
  void network_setup() override { ++network; }
  void ota(bool) override {}
  void report_plays(const Json&) override {}
  void display(bool on) override { displays.push_back(on); }
};

DeviceState box() {
  DeviceState s;
  s.device_id = "jqn5pp5yww2rvq357s6m";
  s.name = "Lobby";
  s.region = "GB";
  s.language = "en-GB";
  s.network_ssid = "SLT-Fiber-2.4G";
  s.cloud_online = true;
  s.claimed = true;
  AboutInfo a;
  a.model = "Raspberry Pi 3 Model B Plus Rev 1.3";
  a.os_version = "1.0.0";
  a.storage_free_mb = 12465;
  a.storage_total_mb = 12800;
  a.memory_used_mb = 232;
  a.memory_total_mb = 855;
  a.wifi = Wifi{"SLT-Fiber-2.4G", "192.168.1.8", "b8:27:eb:23:1c:74", 78};
  a.bluetooth = "B8:27:EB:DC:E3:8B";
  s.about = a;
  return s;
}

TEST(Settings, CloudHomeStaysConfirmedUntilTheOwnerEditIsAcknowledged) {
  Recorder daemon;
  Settings settings(daemon, "home");
  auto state = box();
  state.home = {.cloud_managed = true, .tiles = {"settings", "network"}, .version = 2};
  state.management = ManagementState{.required = true};
  settings.update(state, true);
  EXPECT_EQ(settings.press(Key::select, "Show Home"), Settings::Done::unlock);
  EXPECT_TRUE(daemon.home_edits.empty());
  state.management->unlocked = true;
  settings.update(state, true, true);
  settings.press(Key::select, "Show Home");
  ASSERT_EQ(daemon.home_edits.size(), 1u);
  EXPECT_EQ(daemon.home_edits[0]["version"], 2);
  EXPECT_EQ(daemon.home_edits[0]["preferences"]["show_home"], false);
  EXPECT_EQ(settings.page().state["groups"][0][0]["value"], "On");
  settings.press(Key::select, "Show Top Shelf");
  EXPECT_EQ(daemon.home_edits.size(), 1u);
  settings.actions({{.path = "/v1/player/home", .accepted = true, .status = 204}});
  state.home.show_home = false;
  state.home.version = 3;
  settings.update(state, true, true);
  EXPECT_EQ(settings.page().state["groups"][0][0]["value"], "Off");

  settings.press(Key::select, "Tiles");
  settings.press(Key::select, "tile:network");
  settings.press(Key::select, "Move earlier");
  ASSERT_EQ(daemon.home_edits.size(), 2u);
  EXPECT_EQ(daemon.home_edits[1]["preferences"]["tiles"], Json({"network", "settings"}));
  settings.actions({{.path = "/v1/player/home", .status = 409}});
  EXPECT_EQ(settings.page().state["hint"],
            "Home changed in the app. Check the current preferences and try again.");
  settings.press(Key::back, "");
  settings.press(Key::select, "tile:settings");
  settings.press(Key::select, "Hide tile");
  EXPECT_EQ(daemon.home_edits.size(), 2u);
}

TEST(Settings, AboutListsTheBoxInPlainWords) {
  using Rows = std::vector<std::pair<std::string, std::string>>;
  EXPECT_EQ(Settings::about_rows(box()), (Rows{{"Model", "Raspberry Pi 3 Model B Plus Rev 1.3"},
                                               {"Software", "NEXIQ OS 1 (1.0.0)"},
                                               {"Storage", "12.2 GB free of 12.5 GB"},
                                               {"Memory", "232 MB used of 855 MB"},
                                               {"Wi-Fi", "SLT-Fiber-2.4G · 78%"},
                                               {"IP Address", "192.168.1.8"},
                                               {"Wi-Fi Address", "b8:27:eb:23:1c:74"},
                                               {"Bluetooth", "B8:27:EB:DC:E3:8B"}}));
  DeviceState little;
  little.about = AboutInfo{.os_version = "1.0.0"};
  EXPECT_EQ(Settings::about_rows(little),
            (Rows{{"Software", "NEXIQ OS 1 (1.0.0)"}, {"Bluetooth", "Not available"}}));
}

TEST(Settings, CheckForUpdateSaysWhereUpdatesComeFrom) {
  EXPECT_EQ(Settings::update_note(std::nullopt, false),
            "No update waiting. Updates come from the NEXIQ app.");
  EXPECT_EQ(Settings::update_note(OtaStatus{"offered", "1.0.1", "", ""}, false),
            "Version 1.0.1 is available.");
  EXPECT_EQ(Settings::update_note(OtaStatus{"downloading", "", "", ""}, false), "Downloading the update…");
  EXPECT_EQ(Settings::update_note(std::nullopt, true), "Can’t reach this Nexiq Box.");
}

TEST(Settings, RollbackRemainsVisibleWhenTheActiveOfferIsGone) {
  Recorder d;
  Settings s(d);
  auto state = box();
  state.last_update = UpdateResult{"rolled_back", "1.0.1", "2026-11-08T01:00:00Z"};
  s.update(state, true);
  s.press(Key::select, "System");
  s.press(Key::select, "Software update");
  EXPECT_EQ(s.page().state["title"], "Previous version restored");
  s.press(Key::select, "Done");
  EXPECT_EQ(s.page().state["title"], "Software update");
  EXPECT_EQ(s.page().state["groups"][0][1]["value"], "Previous version restored");
}

TEST(Settings, BackLandsOnTheRowThatOpenedThePage) {
  Recorder d;
  Settings s(d);
  s.update(box(), true);
  s.press(Key::select, "System");
  EXPECT_EQ(s.page().state["title"], "System");
  EXPECT_EQ(s.press(Key::back, ""), Settings::Done::stay);
  EXPECT_EQ(s.page().state["title"], "Settings");
  EXPECT_EQ(s.page().state["initial_focus"], "System") << "OK again reopens System";
  EXPECT_EQ(s.press(Key::back, ""), Settings::Done::close);
}

TEST(Settings, SignedRecoveryRequiresSupportConfirmationAndOwnerApproval) {
  Recorder d;
  Settings s(d, "system");
  auto state = box();
  s.update(state, true);
  s.press(Key::select, "Display recovery");
  EXPECT_EQ(s.page().state["title"], "System");
  state.can_boot_recovery = true;
  state.management = ManagementState{.required = true};
  s.update(state, true);
  s.press(Key::select, "Display recovery");
  s.press(Key::select, "Restore signed software");
  EXPECT_EQ(s.page().state["initial_focus"], "Cancel");
  EXPECT_EQ(s.press(Key::select, "Enter recovery"), Settings::Done::unlock);
  EXPECT_TRUE(d.power_actions.empty());
  state.management->unlocked = true;
  s.update(state, true, true);
  s.press(Key::select, "Enter recovery");
  s.press(Key::select, "Enter recovery");
  EXPECT_EQ(d.power_actions, std::vector<std::string>{"recovery"});
  s.actions({{"/v1/player/power", false, 409, ""}});
  EXPECT_EQ(s.page().state["title"], "Recovery couldn’t start");
}

TEST(Settings, FactoryResetRequiresSeparateConfirmationAndManagement) {
  Recorder d;
  Settings s(d, "system");
  auto state = box();
  state.can_boot_recovery = true;
  state.can_factory_reset = true;
  state.management = ManagementState{.required = true};
  s.update(state, true);
  s.press(Key::select, "Display recovery");
  s.press(Key::select, "Factory reset");
  EXPECT_EQ(s.page().state["initial_focus"], "Cancel");
  EXPECT_EQ(s.press(Key::select, "Erase display"), Settings::Done::unlock);
  EXPECT_TRUE(d.power_actions.empty());
  state.management->unlocked = true;
  s.update(state, true, true);
  s.press(Key::select, "Erase display");
  EXPECT_EQ(d.power_actions, std::vector<std::string>{"factory-reset"});
}

TEST(Settings, GeneralSavesNameRegionAndLanguage) {
  Recorder d;
  Settings s(d);
  auto state = box();
  state.claimed = false;
  s.update(state, true);
  s.press(Key::select, "General");
  const auto rows = s.page().state["groups"][0];
  EXPECT_EQ(rows[1]["value"], "United Kingdom");
  s.press(Key::select, "Region");
  EXPECT_EQ(s.page().state["initial_focus"], "United Kingdom");
  s.press(Key::select, "Spain");
  EXPECT_EQ(d.saved.back()["region"], "ES");
  EXPECT_EQ(s.page().state["title"], "General") << "a choice saves and steps back";
  s.press(Key::select, "Name");
  EXPECT_EQ(s.page().screen, "settings.name");
  for (const char* k : {"key:space", "key:shift", "key:t", "key:done"}) s.press(Key::select, k);
  EXPECT_EQ(d.saved.back()["name"], "Lobby T");
  EXPECT_EQ(s.page().state["title"], "General");
}

TEST(Settings, AnEnrolledDisplayUsesTheCloudName) {
  Recorder d;
  Settings s(d, "general");
  auto state = box();
  s.update(state, true);
  s.press(Key::select, "Display name");
  EXPECT_EQ(s.page().state["title"], "Rename in the NEXIQ app");
  s.press(Key::select, "key:done");
  EXPECT_TRUE(d.saved.empty());
  s.press(Key::select, "Back");
  state.name = "Front Counter";
  s.update(state, true);
  EXPECT_EQ(s.page().state["groups"][0][0]["value"], "Front Counter");
}

TEST(Settings, SystemRestartsAndNetworkSetsUpWifiAgain) {
  Recorder d;
  Settings s(d);
  s.update(box(), true);
  s.press(Key::select, "System");
  s.press(Key::select, "Restart");
  EXPECT_EQ(d.power_actions, std::vector<std::string>{"reboot"});
  s.press(Key::back, "");
  s.press(Key::select, "Network");
  s.press(Key::select, "Set Up Wi-Fi Again");
  EXPECT_EQ(d.network, 1);
  EXPECT_EQ(s.page().state["title"], "Change Wi-Fi");
}

TEST(Settings, DisplaysRealConnectorModesAndDisconnects) {
  Recorder d;
  Settings s(d, "display");
  Json context{{"output", "1920 × 1080 · 60 Hz"},
               {"outputs",
                {{{"port", "HDMI-A-1"}, {"primary", true}, {"connected", true}},
                 {{"port", "HDMI-A-2"}, {"connected", true}, {"modes", {"1280 × 720 · 60 Hz"}}}}}};
  s.set_context(context);
  s.update(box(), true);
  s.press(Key::select, "HDMI-A-2");
  EXPECT_EQ(s.page().state["title"], "HDMI-A-2");
  EXPECT_EQ(s.page().state["groups"][0][0]["label"], "1280 × 720 · 60 Hz");
  context["outputs"][1]["connected"] = false;
  s.set_context(context);
  EXPECT_EQ(s.page().state["groups"][0][0]["value"], "Disconnected");
}

TEST(Settings, SleepNowTurnsThePictureOff) {
  Recorder d;
  Settings s(d);
  s.update(box(), true);
  EXPECT_EQ(s.press(Key::select, "Sleep Now"), Settings::Done::sleep);
  EXPECT_EQ(d.displays, std::vector<bool>{false});
}

TEST(Settings, LockedStatusDoesNotAuthorizeActionsEvenWithoutTheShellGuard) {
  Recorder d;
  auto state = box();
  state.management = ManagementState{true, true, true};
  Settings settings(d, "system");
  settings.update(state, true, false);
  EXPECT_EQ(settings.press(Key::select, "Restart"), Settings::Done::unlock);
  EXPECT_TRUE(d.power_actions.empty());
  settings.update(state, true, true);
  EXPECT_EQ(settings.press(Key::select, "Restart"), Settings::Done::stay);
  EXPECT_EQ(d.power_actions.size(), 1u);
}

TEST(Management, MasksCredentialsConfirmsPINAndWaitsForTheDaemon) {
  Recorder d;
  auto state = box();
  state.management = ManagementState{true, true, false};
  Management management(d, Management::Purpose::set_pin);
  management.update(state, {});
  const auto enter = [&](const std::string& pin) {
    for (char c : pin) management.press(Key::select, "pin:" + std::string(1, c));
    EXPECT_EQ(management.page().state["digits"], 8);
    EXPECT_EQ(management.page().state.dump().find(pin), std::string::npos);
    management.press(Key::select, "Continue");
  };
  enter("12345678");
  EXPECT_TRUE(d.pins.empty());
  enter("87654321");
  EXPECT_TRUE(d.pins.empty()) << "mismatch";
  enter("24681357");
  enter("24681357");
  ASSERT_EQ(d.pins.size(), 1u);
  EXPECT_EQ(d.pins[0], "24681357");
  EXPECT_TRUE(management.page().state["pending"]);
  management.update(state, {{"/v1/management/pin", true, 204, ""}});
  EXPECT_TRUE(management.page().state["saved"]);
}

TEST(Management, CooldownBlocksPINRequestsAndCancelRevokesTheChallenge) {
  Recorder d;
  auto state = box();
  state.management = ManagementState{true, false, true, 100};
  Management management(d, Management::Purpose::unlock);
  management.update(state, {});
  for (int i = 0; i < 8; ++i) management.press(Key::select, "pin:1");
  management.press(Key::select, "Continue");
  EXPECT_TRUE(d.pins.empty());
  EXPECT_EQ(management.press(Key::back, ""), Management::Done::cancel);
  EXPECT_EQ(d.locks, 1);
}

TEST(Management, ChallengeRepliesDoNotCompleteAPendingPINSubmission) {
  Recorder d;
  auto state = box();
  state.management = ManagementState{true, false, true};
  Management management(d, Management::Purpose::unlock);
  management.update(state, {});
  for (int i = 0; i < 8; ++i) management.press(Key::select, "pin:1");
  management.press(Key::select, "Continue");
  management.update(state, {{"/v1/management/challenge", true, 200, ""}});
  EXPECT_TRUE(management.page().state["pending"]);
  for (int i = 0; i < 8; ++i) management.press(Key::select, "pin:1");
  management.press(Key::select, "Continue");
  EXPECT_EQ(d.pins.size(), 1u);
}

}  // namespace
}  // namespace nexiq
