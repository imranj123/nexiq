#include "app/update.h"

#include <cmath>

namespace nexiq {
namespace {

bool finished(const std::string& phase) {
  return phase == "succeeded" || phase == "failed" || phase == "rolled_back" || phase == "cancelled";
}

std::string title_of(const std::string& phase) {
  if (phase == "offered") return "Update Available";
  if (phase == "downloading") return "Downloading Update";
  if (phase == "verifying") return "Checking Update";
  if (phase == "installing") return "Installing Update";
  if (phase == "reboot_pending") return "Restarting";
  if (phase == "confirming") return "Finishing Update";
  return "Update";
}

std::string words_of(const OtaStatus& ota) {
  if (ota.phase == "rolled_back") return "The display is running its previous version.";
  if (!ota.error.empty() || ota.phase == "failed") return "The update could not finish. Try again later.";
  const std::string version = ota.version.empty() ? "" : "Version " + ota.version + ". ";
  const std::string& p = ota.phase;
  if (p == "offered") return version + "The update will install when this screen is idle.";
  if (p == "downloading") return version + "Downloading the update.";
  if (p == "verifying") return version + "Making sure the download is complete and genuine.";
  if (p == "installing") return version + "Installing. This takes a few minutes.";
  if (p == "reboot_pending") {
    return (ota.version.empty() ? "The update is installed." : "Version " + ota.version + " is installed.") +
           " Restarting to start using it.";
  }
  if (p == "confirming") {
    return (ota.version.empty() ? "The new version is running." : "Version " + ota.version + " is running.") +
           " Checking that everything works: about a minute. You don't need to do anything.";
  }
  return ota.version.empty() ? "" : "Version " + ota.version + ".";
}

}  // namespace

bool update_takes_over(const std::optional<OtaStatus>& ota, bool content_playing) {
  if (!ota || ota->phase.empty() || ota->phase == "idle") return false;
  if (finished(ota->phase) || ota->phase == "deferred") return false;
  if (ota->phase == "installing" || ota->phase == "reboot_pending" || ota->phase == "confirming") return true;
  return !content_playing;
}

std::optional<std::string> download_label(const std::optional<OtaStatus>& ota) {
  if (!ota) return std::nullopt;
  if (ota->phase == "verifying") return "Checking update";
  if (ota->phase != "downloading") return std::nullopt;
  if (!ota->progress) return "Downloading update";
  return "Downloading update · " + std::to_string(static_cast<int>(std::lround(*ota->progress * 100))) + "%";
}

Page update_page(const OtaStatus& ota) {
  const std::string& p = ota.phase;
  std::string words = words_of(ota);
  // From checking the download on, cutting the power is what could hurt.
  if (p == "verifying" || p == "installing" || p == "reboot_pending" || p == "confirming") {
    words += " Leave the power connected.";
  }
  Json s{{"title", title_of(p)},
         {"words", words},
         {"moving", p != "offered"},
         {"badge", p == "confirming"     ? "HEALTH CHECK"
                   : ota.version.empty() ? "SOFTWARE UPDATE"
                                         : "NEXIQ OS " + ota.version}};
  // Only downloading and installing say how far they are.
  if (ota.progress && (p == "downloading" || p == "installing")) s["progress"] = *ota.progress;
  return {"power", s};
}

Page power_page(const std::string& action) {
  if (action == "factory-reset")
    return {"power",
            {{"title", "Starting factory reset"},
             {"words", "Confirm on the display after it restarts."},
             {"moving", true},
             {"badge", "FACTORY RESET"}}};
  if (action == "recovery")
    return {"power",
            {{"title", "Starting recovery"},
             {"words", "Keep this display connected to power."},
             {"moving", true},
             {"badge", "RECOVERY"}}};
  const bool off = action == "shutdown";
  return {
      "power",
      {{"title", off ? "Shutting Down" : "Restarting"},
       {"words", off ? "Saving everything and turning off. Wait until the screen goes dark before unplugging."
                     : "This takes about a minute. It comes back on its own. Leave the power connected."},
       {"moving", true},
       {"badge", off ? "SHUTDOWN" : "RESTART"}}};
}

}  // namespace nexiq
