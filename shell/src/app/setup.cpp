#include "app/setup.h"

#include <algorithm>
#include <array>
#include <ctime>
#include <utility>

namespace nexiq {
namespace {

using Clock = Setup::Clock;

constexpr std::array<std::pair<const char*, const char*>, 14> regions{{
    {"GB", "United Kingdom"},
    {"US", "United States"},
    {"CA", "Canada"},
    {"AU", "Australia"},
    {"DE", "Germany"},
    {"FR", "France"},
    {"ES", "Spain"},
    {"IT", "Italy"},
    {"NL", "Netherlands"},
    {"IE", "Ireland"},
    {"IN", "India"},
    {"AE", "United Arab Emirates"},
    {"SG", "Singapore"},
    {"JP", "Japan"},
}};

constexpr std::array<std::pair<const char*, const char*>, 9> languages{{
    {"en-GB", "English (United Kingdom)"},
    {"en-US", "English (United States)"},
    {"en-AU", "English (Australia)"},
    {"de-DE", "Deutsch"},
    {"fr-FR", "Français"},
    {"es-ES", "Español"},
    {"it-IT", "Italiano"},
    {"nl-NL", "Nederlands"},
    {"ja-JP", "日本語"},
}};

constexpr const char* no_internet = "No internet";
constexpr const char* cloud_unreachable = "Can't reach NEXIQ";
constexpr const char* box_unreachable = "Can't reach this Nexiq Box";

template <size_t N>
Json choices(const std::array<std::pair<const char*, const char*>, N>& list, const std::string& picked) {
  Json items = Json::array();
  std::string label;
  for (const auto& [code, name] : list) {
    items.push_back({{"code", code}, {"label", name}});
    if (picked == code) label = name;
  }
  return {{"items", items}, {"picked", label}, {"initial_focus", label.empty() ? list[0].second : label}};
}

template <size_t N>
std::string code_for(const std::array<std::pair<const char*, const char*>, N>& list,
                     const std::string& label) {
  for (const auto& [code, name] : list) {
    if (label == name) return code;
  }
  return {};
}

std::string claim_rejected(const std::string& reason) {
  if (reason == "expired") return "That setup expired. Add this display again from the NEXIQ app.";
  if (reason == "used") return "That setup was already used. Add this display again from the NEXIQ app.";
  if (reason == "wrong_org") return "This display belongs to another organization.";
  if (reason == "plan_limit") {
    return "Your NEXIQ plan has no room for another display. Upgrade it, then add this display again.";
  }
  return "The NEXIQ app could not add this display. Try again, or use the code.";
}

}  // namespace

Setup::Setup(DaemonActions& daemon) : daemon_(daemon) {}

std::vector<Setup::Step> Setup::steps(Path path) {
  switch (path) {
    case Path::unset:
      return {Step::chooser};
    case Path::ble:
      return {Step::nearby};
    case Path::device:
      return {Step::chooser, Step::pair, Step::wifi, Step::update, Step::name, Step::add, Step::welcome};
    case Path::manual:
      return {Step::chooser, Step::region, Step::language, Step::pair,   Step::wifi,
              Step::update,  Step::name,   Step::add,      Step::welcome};
  }
  return {Step::chooser};
}

size_t Setup::step_index(const std::vector<Step>& steps, size_t from, int direction, bool offer) {
  long dest = static_cast<long>(from) + direction;
  const long count = static_cast<long>(steps.size());
  if (dest >= 0 && dest < count && steps[static_cast<size_t>(dest)] == Step::update && !offer)
    dest += direction;
  return static_cast<size_t>(std::clamp(dest, 0L, count - 1));
}

void Setup::update(const DeviceState& state, bool connected, Clock::time_point now) {
  now_ = now;
  state_ = state;
  connected_ = connected;
  finished_ = state.setup_complete;
  if (!started_) {
    started_ = true;
    if (!state.region.empty()) region_ = state.region;
    if (!state.language.empty()) language_ = state.language;
    name_ = state.name.empty() ? "NEXIQ Display" : state.name;
    shifted_ = false;
  }
  // Bluetooth may come up after setup opened.
  if (path_ == Path::unset && !other_way_ && state.ble) {
    path_ = Path::ble;
    index_ = 0;
  }
  if (connected && path_ == Path::ble && !state.ble && !state.claimed) path_ = Path::unset;
  // The phone did everything: once claimed, setup ends a moment later.
  const bool enrollment_step = path_ == Path::ble || step() == Step::add;
  if (enrollment_step && state.claimed && !finishing_) {
    finishing_ = true;
    finish_at_ = now + std::chrono::seconds(5);
  }
  if (finishing_ && !finished_ && !finish_failed_ && now >= finish_at_ && enrollment_step && state.claimed)
    finish();
  if (!state.claimed) finishing_ = false;
  const bool wifi = !state.network_ssid.empty();
  link_ = grace_.shown(!connected            ? std::optional<std::string>(box_unreachable)
                       : !wifi               ? std::optional<std::string>(no_internet)
                       : !state.cloud_online ? std::optional<std::string>(cloud_unreachable)
                                             : std::nullopt,
                       now);
}

void Setup::finish() {
  if (finish_requested_) return;
  finish_requested_ = true;
  finish_failed_ = false;
  daemon_.save_setup({{"done", true}});
}

void Setup::actions(const std::vector<ActionResult>& results) {
  for (const auto& result : results) {
    if (finish_requested_ && result.setup_completion && !result.accepted) {
      finish_requested_ = false;
      finish_failed_ = true;
    }
  }
}

void Setup::go(int direction) {
  const bool offer =
      state_.ota && state_.ota->phase == "offered" && (!state_.management || !state_.management->required);
  index_ = step_index(steps(path_), index_, direction, offer);
}

void Setup::choose(Path path) {
  if (path == Path::device && !state_.setup) {
    network_started_ = now_;
    daemon_.network_setup();
  }
  path_ = path;
  const auto all = steps(path);
  const Step target = path == Path::device ? Step::pair : Step::region;
  index_ = static_cast<size_t>(std::ranges::find(all, target) - all.begin());
}

void Setup::back() {
  if (path_ == Path::unset && state_.ble) {
    other_way_ = false;
    path_ = Path::ble;
    index_ = 0;
    return;
  }
  if (index_ == 0) return;
  go(-1);
  if (step() == Step::chooser) path_ = Path::unset, index_ = 0;
}

bool Setup::type(const std::string& key) {
  // Capitals start an empty name; after that Shift is for one letter.
  if (key == "key:delete") {
    if (!name_.empty()) name_.pop_back();
    if (name_.empty()) shifted_ = true;
  } else if (key == "key:space") {
    if (!name_.empty() && name_.back() != ' ') name_ += ' ';
  } else if (key == "key:shift") {
    shifted_ = !shifted_;
  } else if (key == "key:123") {
    digits_ = !digits_;
  } else if (key == "key:done") {
    while (!name_.empty() && name_.back() == ' ') name_.pop_back();
    if (name_.empty()) return true;
    daemon_.save_setup({{"name", name_}});
    go(1);
  } else if (key.size() == 5 && key.starts_with("key:")) {
    char c = key[4];
    if (shifted_ && c >= 'a' && c <= 'z') c = static_cast<char>(c - 'a' + 'A');
    if (name_.size() < 120) name_ += c;
    shifted_ = false;
  } else {
    return false;
  }
  return true;
}

bool Setup::press(Key key, const std::string& focused, Clock::time_point now) {
  (void)now;
  if (finished_) return false;
  if (finish_requested_) return true;
  if (finish_failed_) {
    if (key == Key::select && focused == "Get Started") finish();
    return true;
  }
  if (changelog_) {
    changelog_ = false;
    if (key == Key::select && focused == "Download") {
      daemon_.ota(true);
      go(1);
    }
    return true;
  }
  if (key == Key::home) {
    const std::string phase = state_.ble ? state_.ble->phase : "";
    if (finishing_ ||
        (path_ == Path::ble && (phase == "connected" || phase == "confirm" || phase == "authorized")))
      return true;
    other_way_ = true;
    path_ = Path::unset;
    index_ = 0;
    return true;
  }
  if (key == Key::back) {
    back();
    return true;
  }
  if (key != Key::select) return false;

  switch (step()) {
    case Step::nearby:
      if (focused == "Set Up Another Way" && state_.ble &&
          (state_.ble->phase == "advertising" || state_.ble->phase == "locked")) {
        other_way_ = true;
        path_ = Path::unset;
        index_ = 0;
      }
      return true;
    case Step::chooser:
      if (focused == "Set Up with Device") choose(Path::device);
      if (focused == "Set Up Manually") choose(Path::manual);
      return true;
    case Step::region:
      if (const auto code = code_for(regions, focused); !code.empty()) {
        region_ = code;
        daemon_.save_setup({{"region", code}});
        go(1);
      }
      return true;
    case Step::language:
      if (const auto code = code_for(languages, focused); !code.empty()) {
        language_ = code;
        daemon_.save_setup({{"language", code}});
        go(1);
      }
      return true;
    case Step::pair:
    case Step::wifi:
    case Step::add:
      if (focused == "Retry network" && step() == Step::pair) {
        daemon_.network_setup();
        network_started_ = now;
      }
      if (focused == "Back to network" && step() == Step::add) {
        const auto all = steps(path_);
        index_ = static_cast<size_t>(std::ranges::find(all, Step::wifi) - all.begin());
      }
      if (focused == "Continue" || focused == "Add Later") go(1);
      return true;
    case Step::update:
      if (focused == "View changelog") {
        changelog_ = true;
      } else if (focused == "Download" || focused == "Later") {
        daemon_.ota(focused == "Download");
        go(1);
      }
      return true;
    case Step::name:
      if (focused.starts_with("suggest:")) {
        name_ = focused.substr(8);
        shifted_ = false;
        return true;
      }
      return type(focused);
    case Step::welcome:
      if (focused == "Get Started") finish();
      return true;
  }
  return false;
}

Json Setup::progress() const {
  Json s{{"device_id", state_.device_id}};
  if (state_.about) s["model"] = state_.about->model;
  return s;
}

Page Setup::nearby() const {
  std::string phase = state_.ble ? state_.ble->phase : "advertising";
  std::optional<int> seconds;
  if (state_.ble && !state_.ble->until.empty()) {
    std::tm utc{};
    if (strptime(state_.ble->until.c_str(), "%Y-%m-%dT%H:%M:%S", &utc))
      seconds = static_cast<int>(std::max<std::time_t>(0, timegm(&utc) - std::time(nullptr)));
  }
  if (phase == "locked" && seconds == 0) phase = "advertising";
  const std::string id = state_.device_id;
  std::string upper = id.substr(id.size() < 4 ? 0 : id.size() - 4);
  std::ranges::transform(upper, upper.begin(),
                         [](unsigned char c) { return static_cast<char>(std::toupper(c)); });
  const int step = state_.claimed ? 4 : phase == "confirm" ? 1 : phase == "authorized" ? 2 : 0;
  const auto page = phase == "advertising" || phase == "connected" ? "pairing" : phase;
  Json s{{"phase", phase},
         {"page", page + ":" + std::to_string(step)},
         {"name", id.empty() ? "NEXIQ" : "NEXIQ-" + upper},
         {"claimed", state_.claimed},
         {"steps", 4},
         {"step", step},
         {"ssid", state_.network_ssid}};
  s.update(progress());
  if (seconds) s["seconds"] = *seconds;
  if (state_.claimed) {
    s["title"] = (state_.name.empty() ? "This display" : state_.name) + " is ready";
    s["body"] = state_.org.empty() ? "Your assigned program starts next."
                                   : "Added to " + state_.org + ". Your assigned program starts next.";
    s["seconds"] = std::max<int64_t>(0, std::chrono::ceil<std::chrono::seconds>(finish_at_ - now_).count());
  } else if (phase == "connected") {
    s["title"] = "Connecting to your phone";
    s["body"] = "Keep the NEXIQ app open and stay near this display.";
    s["badge"] = "Pair phone";
  } else if (phase == "confirm") {
    s["title"] = "Check the code";
    s["body"] = "Confirm in the app when both codes match.";
    s["code"] = state_.ble->code;
    s["badge"] = "Verify code";
  } else if (phase == "authorized") {
    s["title"] = "Finish on your phone";
    s["body"] = "Connect this display to Wi-Fi and add it to your organization in the app.";
    s["badge"] = "Phone setup";
  } else if (phase == "locked") {
    s["title"] = "Pairing is paused";
    s["body"] = "Too many codes didn’t match. Wait, or use another setup method.";
    s["badge"] = "Pair phone";
  } else {
    s["title"] = "Set up with your phone";
    s["body"] = "Open the NEXIQ app and choose Set up a screen. This display is ready to pair.";
    s["badge"] = "Pair phone";
  }
  return {"setup.nearby", s};
}

Page Setup::page() const {
  if (finish_requested_ || finish_failed_)
    return {"setup.welcome",
            {{"name", state_.claimed ? state_.name : name_},
             {"page", finish_failed_ ? "retry" : "saving"},
             {"saving", finish_requested_},
             {"retry", finish_failed_}}};
  if (step() == Step::add && finishing_ && state_.claimed) return nearby();
  const bool wifi = !state_.network_ssid.empty();
  switch (step()) {
    case Step::nearby:
      return nearby();
    case Step::chooser:
      return {"setup.chooser", progress()};
    case Step::region: {
      Json s = choices(regions, region_);
      s.update(progress());
      return {"setup.region", s};
    }
    case Step::language: {
      Json s = choices(languages, language_);
      s.update(progress());
      return {"setup.language", s};
    }
    case Step::pair: {
      Json s = progress();
      if (state_.setup) {
        s.update({{"ssid", state_.setup->ssid},
                  {"psk", state_.setup->psk},
                  {"pin", state_.setup->pin},
                  {"url", state_.setup->url}});
      } else {
        s["online"] = wifi || state_.cloud_online;
        s["retry"] = now_ - network_started_ >= std::chrono::seconds(12);
      }
      return {"setup.pair", s};
    }
    case Step::wifi: {
      Json s = progress();
      s.update({{"connected", wifi}, {"ssid", state_.network_ssid}});
      return {"setup.wifi", s};
    }
    case Step::update: {
      Json s = progress();
      if (state_.ota) {
        s["version"] = state_.ota->version;
        s["notes"] = state_.ota->changelog;
      }
      s["changelog_open"] = changelog_;
      if (changelog_) s["page"] = "details";
      return {"setup.update", s};
    }
    case Step::name: {
      Json s = progress();
      s.update({{"name", name_}, {"shifted", shifted_}, {"digits", digits_}, {"initial_focus", "key:done"}});
      return {"setup.name", s};
    }
    case Step::add: {
      Json s = progress();
      s["claimed"] = state_.claimed;
      if (state_.claimed) {
        s["title"] = "Added to NEXIQ";
        s["body"] = state_.org.empty() ? "This display is linked to your account."
                                       : "This display is linked to " + state_.org + ".";
      } else {
        s["title"] = "Add This Display";
        if (!state_.claim_rejected.empty()) {
          s["body"] = claim_rejected(state_.claim_rejected);
        } else if (!link_) {
          s["body"] = "Connect this display to a network to get a code.";
        } else {
          s["body"] = *link_ + ". The code appears once this display is online, or skip for now.";
        }
        if (state_.pairing && state_.cloud_online) {
          s.update({{"code", state_.pairing->code},
                    {"claim_url", state_.pairing->claim_url},
                    {"expires_at", state_.pairing->expires_at}});
          std::tm expiry{};
          if (strptime(state_.pairing->expires_at.c_str(), "%Y-%m-%dT%H:%M:%S", &expiry)) {
            const auto left = timegm(&expiry) - std::time(nullptr);
            if (left > 0) s["expiry_label"] = "Expires in " + std::to_string((left + 59) / 60) + " min";
          }
        }
      }
      return {"setup.add", s};
    }
    case Step::welcome:
      return {"setup.welcome", {{"name", name_}}};
  }
  return {"setup.chooser", Json::object()};
}

}  // namespace nexiq
