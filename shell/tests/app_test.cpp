#include "app/app.h"

#include <gtest/gtest.h>

#include <fstream>

#include "core/assets.h"
#include "daemon/fake.h"
#include "media/images.h"
#include "ui/kit.h"

namespace nexiq {
namespace {

Json fixture(const std::string& name) {
  std::ifstream in(std::filesystem::path(NEXIQ_ASSET_DIR) / "../../protocol/player-fixtures" / name);
  return Json::parse(in);
}

bool shows(const Layer& layer, const std::string& words) {
  if (layer.text() == words && layer.opacity() > 0) return true;
  for (const auto& child : layer.children()) {
    if (shows(*child, words)) return true;
  }
  return false;
}

// A set-up screen that is awake (the full fixture is asleep, restarting and
// downloading an update).
Json awake() {
  Json s = fixture("state-full.json");
  s["display_on"] = true;
  s["power"] = "";
  s.erase("ota");
  return s;
}

class AppTest : public testing::Test {
 protected:
  AppTest() { stage_.set_frame({0, 0, 1280, 720}); }

  void frame() { app_->news(fake_->take(), now_ += std::chrono::milliseconds(16)); }
  void press(Key key) {
    app_->press(key, now_);
    frame();
  }
  void select(const std::string& id) {
    for (int guard = 0; host_.focused() != id && guard < 40; ++guard) {
      // Walk focus there the way a person would: down, then right.
      if (!host_.press(Key::down) && !host_.press(Key::right)) break;
    }
    ASSERT_EQ(host_.focused(), id) << "on " << host_.screen();
    press(Key::select);
  }

  Fonts fonts_{assets_dir()};
  Images images_{1 << 20};
  Icons icons_{assets_dir() / "icons"};
  Animator animator_;
  Layer stage_;
  Layer notice_stage_;
  ScreenHost notices_{notice_stage_, fonts_, images_, icons_, animator_};
  ScreenHost host_{stage_, fonts_, images_, icons_, animator_};
  std::unique_ptr<FakeDaemon> fake_;
  std::unique_ptr<App> app_;
  App::Clock::time_point now_{};

  void start(Json state, bool animate_setup_boot = false) {
    fake_ = std::make_unique<FakeDaemon>(std::move(state));
    app_ = std::make_unique<App>(host_, notices_, *fake_, animate_setup_boot);
  }
};

class ModeTestDisplay : public Display {
 public:
  Size size() const override { return {1920, 1080}; }
  Presented present() override { return {}; }
  ModeTest mode_test() const override { return trial; }
  bool test_mode(std::string_view port, std::string_view mode) override {
    EXPECT_EQ(port, "HDMI-A-1");
    EXPECT_EQ(mode, "1280 × 720 · 60 Hz");
    ++tests;
    trial = {ModeTest::State::testing, 15};
    return true;
  }
  void finish_mode_test(bool keep) override {
    if (trial.state == ModeTest::State::testing)
      trial = {keep ? ModeTest::State::kept : ModeTest::State::restored, 0};
  }
  void set_mirroring(bool enabled) override { mirror = enabled; }
  bool mirroring() const override { return mirror; }
  std::string_view primary_port() const override { return "HDMI-A-1"; }
  int tests = 0;
  bool mirror = false;
  ModeTest trial;
};

TEST_F(AppTest, PhoneModeTrialBindsConfirmationAndRestoresWhenManagementLocks) {
  start(awake());
  frame();
  ModeTestDisplay display;
  const Json request{{"action", "test"},
                     {"output", "HDMI-A-1"},
                     {"mode", "1280 × 720 · 60 Hz"},
                     {"request_id", "cmd_mode1"}};
  app_->remote_display_control(display, request);
  app_->sync_display_modes(display);
  EXPECT_EQ(display.tests, 1);
  EXPECT_EQ(app_->remote_display_status().at("trial_seconds"), 15);
  app_->remote_display_control(display, {{"action", "keep"}, {"trial_id", "old_trial"}});
  EXPECT_EQ(display.trial.state, ModeTest::State::testing);
  app_->remote_display_control(display, {{"action", "keep"}, {"trial_id", "cmd_mode1"}});
  app_->sync_display_modes(display);
  EXPECT_EQ(app_->remote_display_status().at("trial_state"), "kept");
  app_->remote_display_control(display, request);
  auto locked = awake();
  locked["management"] = {{"required", true}, {"unlocked", false}};
  fake_->set_state(locked);
  frame();
  app_->sync_display_modes(display);
  EXPECT_EQ(display.trial.state, ModeTest::State::restored);
  const int tests = display.tests;
  app_->remote_display_control(display, request);
  EXPECT_EQ(display.tests, tests);
}

TEST_F(AppTest, HdmiModeTestWaitsForEachAuthorizationAndRestoresOnCancel) {
  start(awake());
  frame();
  ModeTestDisplay display;
  app_->set_output("1920 × 1080 · 60 Hz");
  app_->set_outputs(Json::array({{{"port", "HDMI-A-1"},
                                  {"primary", true},
                                  {"connected", true},
                                  {"modes", {"1920 × 1080 · 60 Hz", "1280 × 720 · 60 Hz"}}}}));
  app_->sync_display_modes(display);
  press(Key::home);
  select("Settings");
  press(Key::right);
  press(Key::right);
  ASSERT_EQ(host_.focused(), "Display");
  press(Key::select);
  select("HDMI-A-1");
  const auto authorize = [&](bool allowed) {
    auto news = fake_->take();
    news.actions.push_back({.path = "/v1/management/touch",
                            .accepted = allowed,
                            .status = allowed ? 204L : 403L,
                            .display_mode_authorization = true});
    app_->news(news, now_);
    app_->sync_display_modes(display);
    frame();
  };

  select("1280 × 720 · 60 Hz");
  EXPECT_EQ(display.tests, 0);
  press(Key::back);
  authorize(true);
  EXPECT_EQ(display.tests, 0) << "an approval that arrived after cancel must not change the signal";

  select("1280 × 720 · 60 Hz");
  authorize(true);
  EXPECT_EQ(display.tests, 1);
  EXPECT_EQ(app_->shown().state["title"], "Keep this display mode?");
  EXPECT_EQ(host_.focused(), "Restore previous mode");
  press(Key::back);
  app_->sync_display_modes(display);
  frame();
  EXPECT_EQ(display.trial.state, ModeTest::State::restored);
  EXPECT_EQ(host_.focused(), "1280 × 720 · 60 Hz");

  press(Key::select);
  authorize(true);
  press(Key::up);
  ASSERT_EQ(host_.focused(), "Keep mode");
  press(Key::select);
  EXPECT_EQ(display.trial.state, ModeTest::State::testing);
  authorize(false);
  EXPECT_EQ(display.trial.state, ModeTest::State::restored);

  press(Key::select);
  authorize(true);
  press(Key::up);
  press(Key::select);
  display.trial = {ModeTest::State::restored, 0};
  app_->sync_display_modes(display);
  authorize(true);
  EXPECT_EQ(display.trial.state, ModeTest::State::restored)
      << "the late Keep response must not revive a trial";

  press(Key::select);
  authorize(true);
  press(Key::up);
  press(Key::select);
  authorize(true);
  EXPECT_EQ(display.trial.state, ModeTest::State::kept);

  app_->set_outputs(Json::array({{{"port", "HDMI-A-1"}, {"primary", true}, {"connected", true}},
                                 {{"port", "HDMI-A-2"}, {"primary", false}, {"connected", false}}}));
  press(Key::back);
  select("Output playback");
  select("Mirrored");
  EXPECT_FALSE(display.mirror);
  authorize(true);
  EXPECT_TRUE(display.mirror);
  EXPECT_EQ(app_->shown().state["hint"], "Waiting for a compatible second HDMI display.");
}

TEST_F(AppTest, CloudAssignmentsActivateOnlyTheIndependentSecondaryAndSurviveDisconnect) {
  start(awake());
  frame();
  ModeTestDisplay display;
  ContentProgram program;
  program.outputs["HDMI-A-1"] = {{"kind", "none"}};
  auto receive = [&](const ContentProgram& p) {
    DaemonNews news;
    news.program = p;
    app_->news(news, now_);
    app_->sync_display_modes(display);
  };
  receive(program);
  EXPECT_TRUE(app_->output_assigned("HDMI-A-1"));
  EXPECT_FALSE(display.mirror);

  program.outputs["HDMI-A-2"] = {{"kind", "playlist"}, {"ref", "window"}};
  receive(program);
  EXPECT_FALSE(display.mirror) << "A port outside the connector inventory must not activate mirroring";
  app_->set_outputs(Json::array({{{"port", "HDMI-A-2"}, {"connected", true}}}));
  app_->sync_display_modes(display);
  EXPECT_TRUE(display.mirror);
  app_->set_outputs(Json::array({{{"port", "HDMI-A-2"}, {"connected", false}}}));
  app_->sync_display_modes(display);
  EXPECT_TRUE(app_->output_assigned("HDMI-A-2"));
  EXPECT_TRUE(display.mirror);

  program.outputs.erase("HDMI-A-2");
  receive(program);
  EXPECT_FALSE(app_->output_assigned("HDMI-A-2"));
  EXPECT_FALSE(display.mirror);
}

TEST_F(AppTest, IdentifyAnHDMIOutputWithoutCoveringTheOtherOutput) {
  auto state = awake();
  state["identify_until"] = "2099-01-01T00:00:00Z";
  state["identify_output"] = "HDMI-A-2";
  start(state);
  app_->set_outputs(Json::array({{{"port", "HDMI-A-1"}, {"primary", true}, {"connected", true}},
                                 {{"port", "HDMI-A-2"},
                                  {"primary", false},
                                  {"connected", true},
                                  {"active_mode", "1280 × 720 · 60 Hz"}}}));
  frame();
  EXPECT_FALSE(app_->identification_for({}));
  const auto secondary = app_->identification_for("HDMI-A-2");
  ASSERT_TRUE(secondary);
  EXPECT_EQ(secondary->state["output_port"], "HDMI-A-2");
  EXPECT_EQ(secondary->state["output"], "1280 × 720 · 60 Hz");
  state.erase("identify_output");
  fake_->set_state(state);
  frame();
  EXPECT_TRUE(app_->identification_for({}));
  EXPECT_FALSE(app_->identification_for("HDMI-A-2"));
}

TEST_F(AppTest, BootUntilTheFirstState) {
  start(fixture("state-unclaimed.json"));
  EXPECT_EQ(host_.screen(), "boot");
  frame();
  EXPECT_EQ(host_.screen(), "setup.nearby") << "Bluetooth: bring your phone close";
}

TEST_F(AppTest, DeveloperSkipOpensServiceWithoutChangingSetupOrEnrollment) {
  const auto device = fixture("state-unclaimed.json");
  fake_ = std::make_unique<FakeDaemon>(device);
  app_ = std::make_unique<App>(host_, notices_, *fake_, true, true);
  frame();
  EXPECT_EQ(app_->mode(), App::Mode::content);
  EXPECT_TRUE(app_->shown().state.value("developer_skip_setup", false));
  press(Key::home);
  EXPECT_EQ(host_.screen(), "home");
  EXPECT_FALSE(fake_->state()["setup_complete"].get<bool>());
  EXPECT_FALSE(fake_->state()["claimed"].get<bool>());
}

TEST_F(AppTest, DeviceSetupWaitsForTheVisibleBootActivity) {
  auto state = fixture("state-unclaimed.json");
  state["ble"] = {{"phase", "advertising"}};
  start(state, true);
  frame();
  now_ += std::chrono::seconds(2);
  frame();
  ASSERT_EQ(host_.screen(), "boot") << "setup arrived while the panel still showed the firmware splash";
  app_->presented(now_);
  frame();
  EXPECT_EQ(host_.screen(), "boot");
  now_ += std::chrono::milliseconds(450);
  frame();
  EXPECT_EQ(host_.screen(), "setup.intro");
  now_ += std::chrono::seconds(2);
  frame();
  EXPECT_EQ(host_.screen(), "setup.intro");
  now_ += std::chrono::milliseconds(6500);
  frame();
  EXPECT_EQ(host_.screen(), "setup.nearby");
}

TEST_F(AppTest, SetupIntroductionCanContinueWithoutCompletingSetup) {
  auto state = fixture("state-unclaimed.json");
  state["ble"] = {{"phase", "advertising"}};
  start(state, true);
  app_->presented(now_);
  now_ += std::chrono::milliseconds(500);
  frame();
  ASSERT_EQ(host_.screen(), "setup.intro");
  press(Key::select);
  EXPECT_EQ(host_.screen(), "setup.nearby");
  EXPECT_FALSE(fake_->state()["setup_complete"].get<bool>());
  now_ += std::chrono::seconds(6);
  frame();
  EXPECT_EQ(host_.screen(), "setup.nearby");
}

TEST_F(AppTest, PhonePairingPreemptsTheIntroduction) {
  auto state = fixture("state-unclaimed.json");
  state["ble"] = {{"phase", "advertising"}};
  start(state, true);
  app_->presented(now_);
  now_ += std::chrono::milliseconds(500);
  frame();
  ASSERT_EQ(host_.screen(), "setup.intro");
  state["ble"] = {{"phase", "confirm"}, {"code", "4817"}};
  fake_->set_state(state);
  frame();
  EXPECT_EQ(host_.screen(), "setup.nearby");
  EXPECT_EQ(app_->shown().state["code"], "4817");
  now_ += std::chrono::seconds(9);
  frame();
  EXPECT_EQ(host_.screen(), "setup.nearby");
}

TEST_F(AppTest, ReducedMotionIntroductionAdvancesSooner) {
  kit::set_reduced_motion(true);
  auto state = fixture("state-unclaimed.json");
  state["ble"] = {{"phase", "advertising"}};
  start(state, true);
  app_->presented(now_);
  now_ += std::chrono::milliseconds(500);
  frame();
  EXPECT_EQ(host_.screen(), "setup.intro");
  now_ += std::chrono::milliseconds(1250);
  frame();
  EXPECT_EQ(host_.screen(), "setup.nearby");
  kit::set_reduced_motion(false);
}

TEST_F(AppTest, ASetUpScreenGoesStraightToContent) {
  start(awake(), true);
  frame();
  EXPECT_EQ(app_->mode(), App::Mode::content);
  EXPECT_EQ(host_.screen(), "") << "nothing over content";
}

TEST_F(AppTest, TrustedShellShowsClaimCodeAfterAddLater) {
  Json state = awake();
  state["claimed"] = false;
  state["cloud_online"] = true;
  state["pairing"] = {{"code", "ABCD1234"},
                      {"claim_url", "https://nexiq.app/claim/ABCD1234"},
                      {"expires_at", "2030-01-01T00:00:00Z"}};
  start(state);
  frame();
  EXPECT_EQ(host_.screen(), "content.empty");
  EXPECT_EQ(app_->shown().state["code"], "ABCD1234");
  state["claimed"] = true;
  fake_->set_state(state);
  frame();
  EXPECT_EQ(host_.screen(), "");
}

TEST_F(AppTest, ReleasedProtectedDeviceReturnsToSetup) {
  Json state = awake();
  start(state);
  frame();
  state["claimed"] = false;
  state["setup_complete"] = false;
  fake_->set_state(state);
  frame();
  EXPECT_EQ(app_->mode(), App::Mode::setup);
  EXPECT_EQ(host_.screen().substr(0, 6), "setup.");
}

TEST_F(AppTest, HomeAndMenuOpenHomeAndTheStrip) {
  start(awake());
  frame();
  press(Key::home);
  EXPECT_EQ(host_.screen(), "home");
  EXPECT_EQ(host_.focused(), "Network");
  press(Key::home);
  EXPECT_EQ(app_->over(), App::Over::none) << "Home again returns to content";
  press(Key::menu);
  EXPECT_EQ(host_.screen(), "strip");
  press(Key::back);
  EXPECT_EQ(app_->over(), App::Over::none);
}

TEST_F(AppTest, CloudHomePreferencesSetTheLiveTileOrder) {
  auto state = awake();
  state["home"] = {{"show_home", true},
                   {"show_top_shelf", false},
                   {"cloud_managed", true},
                   {"tiles", {"settings", "playback", "output"}}};
  start(state);
  frame();
  press(Key::home);
  ASSERT_EQ(host_.focusables().size(), 2u);
  EXPECT_EQ(host_.focusables()[0].id, "Settings");
  EXPECT_EQ(host_.focusables()[1].id, "Output");
}

TEST_F(AppTest, WithHomeOffHomeOpensTheStrip) {
  Json state = awake();
  state["home"]["show_home"] = false;
  start(state);
  frame();
  press(Key::home);
  EXPECT_EQ(host_.screen(), "strip");
}

TEST_F(AppTest, SettingsHomeTurnsTheTopShelfOnAndOff) {
  start(awake());
  frame();
  press(Key::home);
  select("Settings");
  ASSERT_EQ(host_.screen(), "settings.page");
  press(Key::down);
  ASSERT_EQ(host_.focused(), "Content");
  press(Key::select);
  select("Overlay access");
  ASSERT_EQ(host_.screen(), "settings.home");
  select("Show Top Shelf");
  EXPECT_TRUE(fake_->state()["home"]["show_top_shelf"]) << "was off in the fixture";
  press(Key::back);
  EXPECT_EQ(host_.screen(), "settings.page");
  EXPECT_EQ(host_.focused(), "Overlay access");
  press(Key::back);
  EXPECT_EQ(host_.focused(), "Content");
  press(Key::back);
  EXPECT_EQ(app_->over(), App::Over::home);
  EXPECT_EQ(host_.focused(), "Settings");
}

TEST_F(AppTest, ServiceReturnsToContentAfterThirtyIdleSeconds) {
  start(awake());
  frame();
  press(Key::home);
  now_ += std::chrono::seconds(30);
  frame();
  EXPECT_EQ(app_->over(), App::Over::none);
}

TEST_F(AppTest, SleepAndWakeOnAnyKey) {
  start(awake());
  frame();
  press(Key::home);
  select("Settings");
  press(Key::right);
  press(Key::right);
  press(Key::down);
  ASSERT_EQ(host_.focused(), "System");
  press(Key::select);
  select("Power options");
  select("Sleep display");
  frame();
  EXPECT_EQ(host_.screen(), "sleep");
  press(Key::down);
  frame();
  EXPECT_EQ(app_->over(), App::Over::none);
}

TEST_F(AppTest, FailedRecoveryStartReturnsToTheConfirmation) {
  auto state = awake();
  state["can_boot_recovery"] = true;
  state["management"] = {{"required", true}, {"unlocked", true}};
  start(state);
  frame();
  press(Key::home);
  select("Settings");
  press(Key::right);
  press(Key::right);
  press(Key::down);
  ASSERT_EQ(host_.focused(), "System");
  press(Key::select);
  select("Display recovery");
  select("Restore signed software");
  select("Enter recovery");
  EXPECT_EQ(host_.screen(), "power");
  EXPECT_EQ(app_->shown().state["title"], "Starting recovery");
  fake_->set_state(state);
  frame();
  EXPECT_EQ(host_.screen(), "settings.page");
  EXPECT_EQ(app_->shown().state["title"], "Recovery couldn’t start");
}

TEST_F(AppTest, LowPowerAndRestartingContentAreNotices) {
  Json state = awake();
  state["power_low"] = true;
  start(state);
  frame();
  EXPECT_TRUE(notices_.screen().empty());
  press(Key::home);
  EXPECT_EQ(notices_.screen(), "notice");
  EXPECT_NE(notice_stage_.find("notice-pill"), nullptr);
  animator_.tick(now_ += std::chrono::seconds(1));
  animator_.tick(now_ += std::chrono::seconds(1));
  EXPECT_TRUE(shows(notice_stage_, "Check the power supply"));
  EXPECT_FALSE(shows(notice_stage_, "Restarting content"));
  app_->set_restarting(true);
  frame();
  animator_.tick(now_ += std::chrono::seconds(1));
  animator_.tick(now_ += std::chrono::seconds(1));
  EXPECT_TRUE(shows(notice_stage_, "Restarting content"));
}

TEST_F(AppTest, RestartingAndShuttingDownTakeTheScreen) {
  Json state = awake();
  state["power"] = "shutdown";
  start(state);
  frame();
  EXPECT_EQ(host_.screen(), "power");
  EXPECT_EQ(app_->shown().state["title"], "Shutting Down");
  EXPECT_EQ(app_->shown().state["words"],
            "Saving everything and turning off. Wait until the screen goes dark before unplugging.");
  press(Key::home);
  frame();
  EXPECT_EQ(host_.screen(), "power") << "nothing to choose while it goes";
}

TEST_F(AppTest, AnUpdateTakesTheScreenFromInstallingOn) {
  Json state = awake();
  state["ota"] = {{"phase", "downloading"}, {"version", "1.0.1"}, {"progress", 0.42}};
  start(state);
  frame();
  EXPECT_EQ(host_.screen(), "power") << "nothing plays, so the download shows";
  EXPECT_EQ(app_->shown().state["title"], "Downloading Update");
  EXPECT_TRUE(notices_.screen().empty());
  state["ota"] = {{"phase", "installing"}, {"version", "1.0.1"}};
  fake_->set_state(state);
  frame();
  EXPECT_EQ(app_->shown().state["title"], "Installing Update");
  EXPECT_EQ(app_->shown().state["words"],
            "Version 1.0.1. Installing. This takes a few minutes. Leave the power connected.");
  state["ota"] = {{"phase", "succeeded"}, {"version", "1.0.1"}};
  fake_->set_state(state);
  frame();
  EXPECT_EQ(app_->over(), App::Over::none) << "a finished update shows nothing";
}

TEST_F(AppTest, TheManualWayEndsInContent) {
  Json state = fixture("state-unclaimed.json");
  state.erase("ble");
  state["network_ssid"] = "Harbour";
  start(state);
  frame();
  ASSERT_EQ(host_.screen(), "setup.chooser");
  select("Set Up Manually");
  ASSERT_EQ(host_.screen(), "setup.region");
  EXPECT_EQ(host_.focused(), "United Kingdom");
  press(Key::select);
  ASSERT_EQ(host_.screen(), "setup.language");
  press(Key::select);
  ASSERT_EQ(host_.screen(), "setup.pair");
  select("Continue");
  ASSERT_EQ(host_.screen(), "setup.wifi");
  select("Continue");
  ASSERT_EQ(host_.screen(), "setup.name");
  EXPECT_EQ(host_.focused(), "key:done");
  press(Key::select);
  ASSERT_EQ(host_.screen(), "setup.add");
  select("Add Later");
  ASSERT_EQ(host_.screen(), "setup.welcome");
  select("Get Started");
  EXPECT_EQ(app_->mode(), App::Mode::content);
}

TEST_F(AppTest, ProtectedSleepRequiresApprovalAndBackRestoresFocus) {
  Json state = awake();
  state["management"] = {{"required", true}, {"unlocked", false}, {"pin_configured", false}};
  start(state);
  frame();
  press(Key::home);
  select("Settings");
  press(Key::right);
  press(Key::right);
  press(Key::down);
  ASSERT_EQ(host_.focused(), "System");
  press(Key::select);
  select("Power options");
  select("Sleep display");
  EXPECT_EQ(host_.screen(), "management");
  EXPECT_TRUE(fake_->state()["display_on"]);
  press(Key::back);
  EXPECT_EQ(host_.screen(), "settings.page");
  EXPECT_EQ(host_.focused(), "Sleep display");
  press(Key::select);
  state["management"]["unlocked"] = true;
  fake_->set_state(state);
  frame();
  EXPECT_FALSE(fake_->state()["display_on"]) << "approved action is resumed once";
  frame();
  EXPECT_EQ(host_.screen(), "sleep");
}

TEST_F(AppTest, PublicSettingsRemainUsableWhileManagementIsLocked) {
  Json state = awake();
  state["management"] = {{"required", true}, {"unlocked", false}};
  start(state);
  frame();
  press(Key::home);
  select("Settings");
  select("General");
  select("About");
  EXPECT_EQ(app_->shown().state["title"], "About");
  press(Key::back);
  press(Key::back);
  press(Key::right);
  press(Key::right);
  press(Key::down);
  ASSERT_EQ(host_.focused(), "System");
  press(Key::select);
  select("Power options");
  select("Restart display");
  select("Confirm restart");
  EXPECT_EQ(host_.screen(), "management");
  EXPECT_EQ(fake_->state()["power"], "");
  state["management"]["unlocked"] = true;
  fake_->set_state(state);
  frame();
  EXPECT_EQ(fake_->state()["power"], "reboot");
}

}  // namespace
}  // namespace nexiq
