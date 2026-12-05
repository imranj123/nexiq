#include "app/update.h"

#include <gtest/gtest.h>

namespace nexiq {
namespace {

OtaStatus ota(std::string phase, std::string version = "", std::optional<double> progress = {}) {
  OtaStatus o;
  o.phase = std::move(phase);
  o.version = std::move(version);
  o.progress = progress;
  return o;
}

TEST(Update, TakesTheScreenOnlyWhenItMust) {
  EXPECT_FALSE(update_takes_over(std::nullopt, false));
  EXPECT_FALSE(update_takes_over(ota("idle"), false));
  EXPECT_FALSE(update_takes_over(ota("offered"), true)) << "content keeps playing until the install";
  EXPECT_FALSE(update_takes_over(ota("downloading"), true));
  EXPECT_TRUE(update_takes_over(ota("offered"), false));
  OtaStatus mandatory = ota("offered");
  mandatory.mandatory = true;
  EXPECT_FALSE(update_takes_over(mandatory, true));
  EXPECT_FALSE(update_takes_over(ota("deferred"), false));
  EXPECT_TRUE(update_takes_over(ota("installing"), true));
  for (const char* done : {"succeeded", "failed", "rolled_back", "cancelled"}) {
    EXPECT_FALSE(update_takes_over(ota(done), false)) << done;
  }
}

TEST(Update, ContentSaysADownloadIsComing) {
  EXPECT_EQ(download_label(ota("downloading", "1.0.1", 0.42)), "Downloading update · 42%");
  EXPECT_EQ(download_label(ota("downloading")), "Downloading update");
  EXPECT_EQ(download_label(ota("verifying")), "Checking update");
  EXPECT_EQ(download_label(ota("installing")), std::nullopt);
}

TEST(Update, EveryStepMovesAndSaysToLeaveThePowerOn) {
  for (const char* phase : {"verifying", "installing", "reboot_pending", "confirming"}) {
    const Page p = update_page(ota(phase, "0.0.5"));
    EXPECT_EQ(p.screen, "power");
    EXPECT_TRUE(p.state["moving"]) << phase;
    EXPECT_FALSE(p.state.contains("progress")) << phase << ": no progress reported, so the ring turns";
    EXPECT_TRUE(p.state["words"].get<std::string>().ends_with("Leave the power connected.")) << phase;
  }
  EXPECT_EQ(update_page(ota("downloading", "0.0.5", 0.4)).state["progress"], 0.4);
  EXPECT_EQ(update_page(ota("verifying", "0.0.5", 0.4)).state.contains("progress"), false);
  EXPECT_FALSE(update_page(ota("offered", "0.0.5")).state["moving"]);
}

TEST(Update, TheLastStepSaysWhatItDoesAndHowLong) {
  const Page p = update_page(ota("confirming", "0.0.5"));
  EXPECT_EQ(p.state["title"], "Finishing Update");
  const std::string words = p.state["words"];
  EXPECT_NE(words.find("Version 0.0.5 is running"), std::string::npos);
  EXPECT_NE(words.find("about a minute"), std::string::npos);
  EXPECT_EQ(words.find("Confirming the update started correctly"), std::string::npos);
}

TEST(Update, InternalErrorsUseOperatorCopy) {
  OtaStatus o = ota("downloading", "1.0.1");
  o.error = "The download stopped. It will try again.";
  EXPECT_EQ(update_page(o).state["words"], "The update could not finish. Try again later.");
}

TEST(Power, RestartingSaysItComesBack) {
  const Page p = power_page("reboot");
  EXPECT_EQ(p.state["title"], "Restarting");
  EXPECT_EQ(p.state["words"],
            "This takes about a minute. It comes back on its own. Leave the power connected.");
  EXPECT_EQ(power_page("shutdown").state["title"], "Shutting Down");
}

}  // namespace
}  // namespace nexiq
