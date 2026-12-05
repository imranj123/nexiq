#include "daemon/fake.h"

namespace nexiq {

FakeDaemon::FakeDaemon(Json state) : state_(std::move(state)) {}

DaemonNews FakeDaemon::take() {
  DaemonNews news;
  news.connected = true;
  news.management_ready = state_.contains("management") && state_["management"].value("unlocked", false);
  if (changed_) news.state = state_.get<DeviceState>();
  changed_ = false;
  return news;
}

void FakeDaemon::save_setup(const Json& settings) {
  for (const char* key : {"region", "language", "name"}) {
    if (settings.contains(key)) state_[key] = settings[key];
  }
  for (const char* key : {"show_home", "show_top_shelf"}) {
    if (settings.contains(key)) state_["home"][key] = settings[key];
  }
  if (settings.value("done", false)) state_["setup_complete"] = true;
  changed_ = true;
}

void FakeDaemon::power(const std::string& action) {
  state_["power"] = action;
  changed_ = true;
}

void FakeDaemon::network_setup() {
  state_["setup"] = {
      {"ssid", "NEXIQ-7F3A"},
      {"psk", "harbour-lamp-4471"},
      {"pin", "482915"},
      {"url", "nexiq://setup?device=dev_7f3a&pin=482915&psk=harbour-lamp-4471&ssid=NEXIQ-7F3A"}};
  changed_ = true;
}

void FakeDaemon::display(bool on) {
  state_["display_on"] = on;
  changed_ = true;
}

void FakeDaemon::ota(bool download) {
  if (!state_.contains("ota")) return;
  state_["ota"]["phase"] = download ? "downloading" : "deferred";
  changed_ = true;
}

void FakeDaemon::management_challenge() {
  state_["management"]["challenge"] = {{"nonce", "preview-nonce"}};
  changed_ = true;
}
void FakeDaemon::management_lock() {
  state_["management"]["unlocked"] = false;
  state_["management"].erase("challenge");
  changed_ = true;
}

}  // namespace nexiq
