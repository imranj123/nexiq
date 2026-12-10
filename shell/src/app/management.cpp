#include "app/management.h"

#include <cstdio>
#include <ctime>

namespace nexiq {

Management::Management(DaemonActions& daemon, Purpose purpose) : daemon_(daemon), purpose_(purpose) {
  if (purpose == Purpose::unlock) daemon_.management_challenge();
}

void Management::update(const DeviceState& state, const std::vector<ActionResult>& results) {
  state_ = state.management.value_or(ManagementState{});
  device_ = state.device_id;
  if (state_.retry_after_s > 0) {
    using_pin_ = false;
    pin_.clear();
  } else {
    cooldown_seen_ = false;
  }
  for (const auto& result : results) {
    const std::string path = purpose_ == Purpose::unlock ? "/v1/management/unlock-pin" : "/v1/management/pin";
    if (result.path != path && result.path != "/v1/management/challenge") continue;
    if (result.path == path) pending_ = false;
    if (result.accepted && result.path == "/v1/management/pin") {
      saved_ = true;
      message_ = "Service PIN saved.";
    } else if (!result.accepted) {
      message_ = result.message.empty() ? "Couldn't complete this request. Try again." : result.message;
    }
  }
}

Page Management::page() const {
  Json s{{"page", purpose_ == Purpose::unlock ? "unlock" : "set-pin"},
         {"device_id", device_},
         {"title", purpose_ == Purpose::unlock ? "Unlock management" : "Set service PIN"},
         {"digits", pin_.size()},
         {"pending", pending_},
         {"saved", saved_},
         {"message", message_}};
  if (purpose_ == Purpose::unlock) {
    s["hint"] = "Ask an organization owner or admin to approve this screen in the NEXIQ app.";
    std::tm expiry{};
    std::optional<std::time_t> remaining;
    if (strptime(state_.challenge_expires_at.c_str(), "%Y-%m-%dT%H:%M:%S", &expiry))
      remaining = timegm(&expiry) - std::time(nullptr);
    if (!state_.challenge_nonce.empty() && !device_.empty() && (!remaining || *remaining > 0)) {
      s["qr"] = "nexiq://manage?device=" + device_ + "&nonce=" + state_.challenge_nonce;
      if (remaining) {
        char label[24];
        std::snprintf(label, sizeof(label), "%lld:%02lld", static_cast<long long>(*remaining / 60),
                      static_cast<long long>(*remaining % 60));
        s["expires"] = label;
      }
    } else if (remaining && *remaining <= 0 && message_.empty()) {
      s["message"] = "Request expired. Choose New code to try again.";
    }
    s["allow_pin"] = state_.pin_configured && state_.retry_after_s == 0;
    if (using_pin_ && s["allow_pin"].get<bool>()) {
      s["page"] = "enter-pin";
      s["title"] = "Enter service PIN";
      s["hint"] = "Use the remote to enter the eight-digit PIN for this display.";
      s["initial_focus"] = "pin:1";
    } else if (state_.retry_after_s > 0 && !cooldown_seen_) {
      s["page"] = "cooldown";
      s["title"] = "Try again later";
      s["message"] = "Too many attempts. Try again in " + std::to_string((state_.retry_after_s + 59) / 60) +
                     " minutes, or approve from the app.";
      s["initial_focus"] = "Back";
    } else {
      s["initial_focus"] = "Cancel";
    }
  } else {
    s["hint"] = confirming_ ? "Enter the eight digits again to confirm."
                            : "Choose eight digits for offline service access. Keep this PIN private.";
    s["allow_pin"] = !saved_;
    s["initial_focus"] = saved_ ? "Done" : "pin:1";
  }
  return {"management", std::move(s)};
}

Management::Done Management::press(Key key, const std::string& focused) {
  if (key == Key::select && focused == "Back" && state_.retry_after_s > 0) {
    cooldown_seen_ = true;
    return Done::stay;
  }
  if (key == Key::back && using_pin_ && !pending_) {
    pin_.clear();
    using_pin_ = false;
    return Done::stay;
  }
  if (key == Key::back || key == Key::home ||
      (key == Key::select && (focused == "Cancel" || focused == "Done"))) {
    pin_.clear();
    confirmation_.clear();
    if (purpose_ == Purpose::unlock) daemon_.management_lock();
    return Done::cancel;
  }
  if (key != Key::select || pending_ || saved_) return Done::stay;
  if (focused == "Use service PIN" && purpose_ == Purpose::unlock && state_.pin_configured &&
      state_.retry_after_s == 0) {
    using_pin_ = true;
    return Done::stay;
  }
  if (focused == "New Code" && purpose_ == Purpose::unlock) {
    pin_.clear();
    message_.clear();
    daemon_.management_challenge();
    return Done::stay;
  }
  if (purpose_ == Purpose::unlock && (!state_.pin_configured || state_.retry_after_s > 0)) return Done::stay;
  if (focused == "Delete") {
    if (!pin_.empty()) pin_.pop_back();
  } else if (focused.size() == 5 && focused.starts_with("pin:") && focused[4] >= '0' && focused[4] <= '9') {
    if (pin_.size() < 8) pin_ += focused[4];
    message_.clear();
  } else if (focused == "Continue" && pin_.size() == 8) {
    if (purpose_ == Purpose::unlock) {
      daemon_.management_unlock(pin_);
      pending_ = true;
    } else if (!confirming_) {
      confirmation_ = pin_;
      confirming_ = true;
    } else if (pin_ != confirmation_) {
      confirmation_.clear();
      confirming_ = false;
      message_ = "Those PINs didn't match. Choose your PIN again.";
    } else {
      daemon_.management_set_pin(pin_);
      pending_ = true;
      confirmation_.clear();
      confirming_ = false;
    }
    pin_.clear();
  }
  return Done::stay;
}

}  // namespace nexiq
