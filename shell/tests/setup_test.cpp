#include "app/setup.h"

#include <gtest/gtest.h>

namespace nexiq {
namespace {

using Step = Setup::Step;
using Path = Setup::Path;

struct Recorder final : DaemonActions {
  std::vector<Json> saved;
  int network = 0;
  std::vector<bool> ota_choices;
  void frame_shown() override {}
  void save_setup(const Json& s) override { saved.push_back(s); }
  void power(const std::string&) override {}
  void network_setup() override { ++network; }
  void ota(bool download) override { ota_choices.push_back(download); }
  void report_plays(const Json&) override {}
  void display(bool) override {}
};

class SetupTest : public testing::Test {
 protected:
  void state(DeviceState s) { setup_.update(s, true, now_); }
  void press(Key key, const std::string& focused = {}) { setup_.press(key, focused, now_); }
  std::string screen() const { return setup_.page().screen; }

  Recorder daemon_;
  nexiq::Setup setup_{daemon_};
  nexiq::Setup::Clock::time_point now_{};
};

TEST(SetupFlow, DeviceSetupSkipsRegionAndLanguage) {
  const auto device = Setup::steps(Path::device);
  EXPECT_EQ(std::ranges::count(device, Step::region), 0);
  EXPECT_EQ(std::ranges::count(device, Step::language), 0);
  const auto manual = Setup::steps(Path::manual);
  EXPECT_EQ(manual[1], Step::region);
  EXPECT_EQ(manual.back(), Step::welcome);
}

TEST(SetupFlow, TheUpdateStepIsSkippedUnlessOffered) {
  const auto steps = Setup::steps(Path::device);
  const auto wifi = static_cast<size_t>(std::ranges::find(steps, Step::wifi) - steps.begin());
  EXPECT_EQ(steps[Setup::step_index(steps, wifi, 1, false)], Step::name);
  EXPECT_EQ(steps[Setup::step_index(steps, wifi, 1, true)], Step::update);
  const auto name = wifi + 2;
  EXPECT_EQ(steps[Setup::step_index(steps, name, -1, false)], Step::wifi);
  EXPECT_EQ(Setup::step_index(steps, 0, -1, true), 0u);
}

TEST_F(SetupTest, BluetoothSetupNamesTheNextAction) {
  DeviceState s;
  s.device_id = "dev_7f3a";
  s.ble = BleSetup{"advertising", "", ""};
  state(s);
  EXPECT_EQ(screen(), "setup.nearby");
  EXPECT_EQ(setup_.page().state["name"], "NEXIQ-7F3A");
  EXPECT_EQ(setup_.page().state["title"], "Set up with your phone");
}

TEST_F(SetupTest, TheCodeShowsWhileThePhoneConfirms) {
  DeviceState s;
  s.ble = BleSetup{"confirm", "4817", "Arshad's iPhone"};
  state(s);
  EXPECT_EQ(setup_.page().state["code"], "4817");
  EXPECT_EQ(setup_.page().state["title"], "Check the code");
}

TEST_F(SetupTest, PhoneOwnsSetupUntilClaimOrDisconnection) {
  DeviceState s;
  s.ble = BleSetup{"authorized", "", ""};
  state(s);
  EXPECT_EQ(setup_.page().state["title"], "Finish on your phone");
  press(Key::home, "");
  press(Key::back, "");
  press(Key::select, "Set Up Another Way");
  EXPECT_EQ(screen(), "setup.nearby");
  EXPECT_TRUE(daemon_.saved.empty());
  s.ble.reset();
  state(s);
  EXPECT_EQ(screen(), "setup.chooser");
}

TEST_F(SetupTest, WifiProgressKeepsThePhoneHandoffPageAndWords) {
  DeviceState s;
  s.ble = BleSetup{"authorized", "", ""};
  state(s);
  const auto before = setup_.page();
  s.network_ssid = "Venue";
  state(s);
  const auto after = setup_.page();
  EXPECT_EQ(before.state["page"], after.state["page"]);
  EXPECT_EQ(before.state["title"], after.state["title"]);
  EXPECT_EQ(before.state["body"], after.state["body"]);
  EXPECT_EQ(before.state["badge"], after.state["badge"]);
  EXPECT_EQ(before.state["step"], after.state["step"]);
  EXPECT_EQ(after.state["ssid"], "Venue");
  s.claimed = true;
  state(s);
  EXPECT_NE(after.state["page"], setup_.page().state["page"]);
}

TEST_F(SetupTest, ClaimedNearbyFinishesFiveSecondsLater) {
  DeviceState s;
  s.ble = BleSetup{"authorized", "", ""};
  s.claimed = true;
  s.org = "Harbour Cafe";
  state(s);
  EXPECT_EQ(setup_.page().state["title"], "This display is ready");
  EXPECT_FALSE(setup_.finished());
  now_ += std::chrono::seconds(5);
  state(s);
  EXPECT_FALSE(setup_.finished());
  EXPECT_EQ(daemon_.saved.back()["done"], true);
  EXPECT_TRUE(setup_.page().state["saving"]);
  state(s);
  EXPECT_EQ(daemon_.saved.size(), 1u);
  s.setup_complete = true;
  state(s);
  EXPECT_TRUE(setup_.finished());
}

TEST_F(SetupTest, AnotherWayLeadsToTheChooserAndBackReturns) {
  DeviceState s;
  s.ble = BleSetup{"advertising", "", ""};
  state(s);
  press(Key::select, "Set Up Another Way");
  EXPECT_EQ(screen(), "setup.chooser");
  state(s);
  EXPECT_EQ(screen(), "setup.chooser") << "Bluetooth coming back does not undo the choice";
  press(Key::back);
  EXPECT_EQ(screen(), "setup.nearby");
}

TEST_F(SetupTest, TheManualPathSavesEachChoice) {
  DeviceState s;
  s.network_ssid = "";
  state(s);
  EXPECT_EQ(screen(), "setup.chooser");
  press(Key::select, "Set Up Manually");
  EXPECT_EQ(screen(), "setup.region");
  EXPECT_EQ(setup_.page().state["initial_focus"], "United Kingdom");
  press(Key::select, "Spain");
  EXPECT_EQ(daemon_.saved.back()["region"], "ES");
  EXPECT_EQ(screen(), "setup.language");
  press(Key::select, "Deutsch");
  EXPECT_EQ(daemon_.saved.back()["language"], "de-DE");
  EXPECT_EQ(screen(), "setup.pair");
  EXPECT_EQ(daemon_.network, 0);
  press(Key::back);
  EXPECT_EQ(screen(), "setup.language");
}

TEST_F(SetupTest, DeviceSetupRaisesTheSetupNetwork) {
  state({});
  press(Key::select, "Set Up with Device");
  EXPECT_EQ(daemon_.network, 1);
  EXPECT_EQ(screen(), "setup.pair");
  EXPECT_FALSE(setup_.page().state.value("online", true));
}

TEST_F(SetupTest, TheNameIsTypedOnTheKeyboard) {
  DeviceState s;
  s.network_ssid = "Harbour";
  s.cloud_online = true;
  state(s);
  press(Key::select, "Set Up with Device");
  press(Key::select, "Continue");
  EXPECT_EQ(screen(), "setup.wifi");
  press(Key::select, "Continue");
  EXPECT_EQ(screen(), "setup.name") << "no update offered";
  press(Key::select, "suggest:Lobby");
  for (const char* k : {"key:space", "key:shift", "key:t", "key:v", "key:delete", "key:w"})
    press(Key::select, k);
  EXPECT_EQ(setup_.page().state["name"], "Lobby Tw");
  press(Key::select, "key:done");
  EXPECT_EQ(daemon_.saved.back()["name"], "Lobby Tw");
  EXPECT_EQ(screen(), "setup.add");
}

TEST_F(SetupTest, AnOfferedUpdateIsAStepWithAChangelog) {
  DeviceState s;
  s.network_ssid = "Harbour";
  s.ota = OtaStatus{"offered", "1.0.1", "", ""};
  s.ota->changelog = {"Faster start"};
  state(s);
  press(Key::select, "Set Up with Device");
  press(Key::select, "Continue");
  press(Key::select, "Continue");
  EXPECT_EQ(screen(), "setup.update");
  press(Key::select, "View changelog");
  EXPECT_TRUE(setup_.page().state["changelog_open"]);
  press(Key::down);
  EXPECT_FALSE(setup_.page().state["changelog_open"]);
  press(Key::select, "Download");
  EXPECT_EQ(daemon_.ota_choices, std::vector<bool>{true});
  EXPECT_EQ(screen(), "setup.name");
}

TEST_F(SetupTest, AddSaysWhyThereIsNoCode) {
  DeviceState s;
  state(s);
  press(Key::select, "Set Up with Device");
  press(Key::select, "Continue");
  press(Key::select, "Continue");
  press(Key::select, "key:done");
  ASSERT_EQ(screen(), "setup.add");
  EXPECT_EQ(setup_.page().state["body"], "Connect this display to a network to get a code.");
  now_ += std::chrono::seconds(31);
  state(s);
  EXPECT_EQ(setup_.page().state["body"],
            "No internet. The code appears once this display is online, or skip for now.");
  s.network_ssid = "Harbour";
  s.claim_rejected = "plan_limit";
  state(s);
  EXPECT_NE(setup_.page().state["body"].get<std::string>().find("no room"), std::string::npos);
}

TEST(LinkGrace, HoldsBackUntilTheGraceAndResetsOnline) {
  LinkGrace grace(std::chrono::seconds(30));
  const LinkGrace::Clock::time_point t{};
  EXPECT_FALSE(grace.shown("No internet", t));
  EXPECT_FALSE(grace.shown("Can't reach NEXIQ", t + std::chrono::seconds(20))) << "the clock keeps running";
  EXPECT_EQ(grace.shown("Can't reach NEXIQ", t + std::chrono::seconds(31)), "Can't reach NEXIQ");
  EXPECT_FALSE(grace.shown(std::nullopt, t + std::chrono::seconds(32)));
  EXPECT_FALSE(grace.shown("No internet", t + std::chrono::seconds(40))) << "online started it over";
}

TEST_F(SetupTest, GetStartedFinishes) {
  DeviceState s;
  s.network_ssid = "Harbour";
  s.claimed = true;
  state(s);
  press(Key::select, "Set Up with Device");
  for (const char* f : {"Continue", "Continue", "key:done", "Continue"}) press(Key::select, f);
  EXPECT_EQ(screen(), "setup.welcome");
  press(Key::select, "Get Started");
  EXPECT_FALSE(setup_.finished());
  setup_.actions({{"/v1/player/setup", false, 500, "", true}});
  EXPECT_TRUE(setup_.page().state["retry"]);
  press(Key::select, "Get Started");
  EXPECT_TRUE(setup_.page().state["saving"]);
  s.setup_complete = true;
  state(s);
  EXPECT_TRUE(setup_.finished());
}

TEST_F(SetupTest, HomeStartsOverAtTheChooser) {
  state({});
  press(Key::select, "Set Up Manually");
  press(Key::home);
  EXPECT_EQ(screen(), "setup.chooser");
}

TEST_F(SetupTest, ProtectedFactorySetupLeavesOptionalUpdatesForOwnerManagement) {
  DeviceState s;
  s.management = ManagementState{true, false, false};
  s.ota = OtaStatus{"offered", "1.0.1", "", ""};
  state(s);
  press(Key::select, "Set Up with Device");
  EXPECT_EQ(daemon_.network, 1);
  press(Key::select, "Continue");
  press(Key::select, "Continue");
  EXPECT_EQ(screen(), "setup.name");
  EXPECT_TRUE(daemon_.ota_choices.empty());
}

}  // namespace
}  // namespace nexiq
