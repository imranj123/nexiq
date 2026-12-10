#pragma once

#include <chrono>
#include <optional>
#include <string>

namespace nexiq {

// Holds a link message ("No internet") back until the box has been offline
// for the grace: every start spends a few seconds before Wi-Fi and the cloud
// are up, and a Wi-Fi blip passes, neither worth a message on the TV. The
// clock keeps running while the message changes; coming online resets it.
class LinkGrace {
 public:
  using Clock = std::chrono::steady_clock;
  explicit LinkGrace(Clock::duration grace = std::chrono::seconds(30)) : grace_(grace) {}

  std::optional<std::string> shown(std::optional<std::string> message, Clock::time_point now) {
    if (!message) {
      since_.reset();
      return std::nullopt;
    }
    if (!since_) since_ = now;
    return now - *since_ >= grace_ ? message : std::nullopt;
  }

 private:
  Clock::duration grace_;
  std::optional<Clock::time_point> since_;
};

}  // namespace nexiq
